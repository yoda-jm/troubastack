// Package filerepo is a JSON-file-backed app.Repo: zero-infra persistence for
// local dev. The entire relational dataset is held in memory and flushed to a
// single JSON file under the data dir on every mutating call (atomic rename).
// This is intentionally simple — it is NOT the annotation store; the dataset is
// small (users/bands/songs metadata), so whole-file rewrites are fine.
//
// Boundary: imports app + stdlib only.
package filerepo

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"troubastack/core/internal/app"
)

// dataset is the on-disk shape. Maps mirror memrepo's keys.
type dataset struct {
	Users          map[string]app.User          `json:"users"`
	Sessions       map[string]app.Session       `json:"sessions"`
	PasswordResets map[string]app.PasswordReset `json:"passwordResets"`
	ChartSources   map[string]string            `json:"chartSources"`
	// ChartLines (T194): each generated chart's line ids, beside its source. Absent in an older app.json
	// (emptyDataset seeds it); a chart without an entry is backfilled by Service on first use.
	ChartLines     map[string]app.ChartLineIdentity `json:"chartLines"`
	Bands          map[string]app.Band              `json:"bands"`
	Members        map[string]app.Membership        `json:"members"`
	Invites        map[string]app.Invite            `json:"invites"`
	InviteLinks    map[string]app.InviteLink        `json:"inviteLinks"`
	Songs          map[string]app.Song              `json:"songs"`
	Files          map[string]app.SongFile          `json:"files"`
	Selections     map[string]app.FileSelection     `json:"selections"`
	SongCues       map[string]app.SongCues          `json:"songCues"`
	Setlists       map[string]app.Setlist           `json:"setlists"`
	SetlistItems   map[string]app.SetlistItem       `json:"setlistItems"`
	RehearsalNotes map[string]app.RehearsalNote     `json:"rehearsalNotes"`
}

// storedUser is the on-disk user record: app.User's API-visible fields PLUS the
// password hash. app.User tags PasswordHash json:"-" to keep it out of API
// responses — which ALSO kept it out of persistence, so a file-backed restart
// silently dropped every password and all logins then 401'd. We persist it
// explicitly. Embedding app.User means future user fields persist automatically.
type storedUser struct {
	app.User
	Hash string `json:"passwordHash"`
}

func toStored(u app.User) storedUser  { return storedUser{User: u, Hash: u.PasswordHash} }
func (s storedUser) toUser() app.User { u := s.User; u.PasswordHash = s.Hash; return u }

// MarshalJSON / UnmarshalJSON persist Users via storedUser so the password hash
// survives a flush/load round-trip; every other map serializes as-is. Without
// these, app.User.PasswordHash (json:"-") is dropped on write.
func (d dataset) MarshalJSON() ([]byte, error) {
	type plain dataset // a methodless alias → no recursion into MarshalJSON
	users := make(map[string]storedUser, len(d.Users))
	for id, u := range d.Users {
		users[id] = toStored(u)
	}
	return json.Marshal(struct {
		Users map[string]storedUser `json:"users"`
		plain
	}{Users: users, plain: plain(d)})
}

func (d *dataset) UnmarshalJSON(b []byte) error {
	*d = emptyDataset() // all maps non-nil, even for a partial/old file
	type plain dataset
	aux := struct {
		Users map[string]storedUser `json:"users"`
		*plain
	}{plain: (*plain)(d)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	d.Users = make(map[string]app.User, len(aux.Users))
	for id, su := range aux.Users {
		d.Users[id] = su.toUser()
	}
	d.reseedNilMaps()
	return nil
}

// reseedNilMaps puts an empty map back wherever the document carried an explicit null.
//
// The emptyDataset() above covers a field that is ABSENT (an older app.json that predates it);
// it does not cover one present as `null`, which unmarshals over the seed and leaves nil — and
// the first write to a nil map panics, on an upgrade, in production, never in a fresh-dir test.
// This used to be a stanza-per-field list in load(); a list that mirrors a struct rots, and it
// had in fact rotted (five of the fourteen maps were never in it). Walking the struct cannot.
func (d *dataset) reseedNilMaps() {
	v := reflect.ValueOf(d).Elem()
	empty := reflect.ValueOf(emptyDataset())
	for i := 0; i < v.NumField(); i++ {
		if f := v.Field(i); f.Kind() == reflect.Map && f.IsNil() {
			f.Set(empty.Field(i))
		}
	}
}

// Repo persists the dataset to <dir>/app.json on every write.
type Repo struct {
	mu   sync.Mutex
	path string
	d    dataset

	// flushHook, when set, runs inside flush() before anything is written, and a non-nil error from it
	// aborts the write. It is a TEST SEAM for T182's all-or-nothing property — a test injects a flush
	// failure to prove a batch tag edit rolls back in memory AND leaves disk untouched, where a per-song
	// loop would have already persisted an earlier song. It is nil in production. Held under r.mu.
	flushHook func() error
}

// New opens (or initializes) a file-backed Repo at dir/app.json. The dir is
// created if missing; an existing file is loaded.
func New(dir string) (*Repo, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("filerepo: mkdir: %w", err)
	}
	// T107: app.json holds every bcrypt hash and session token. Tighten the dir in place — MkdirAll
	// leaves an existing dir's mode alone, so an install created before this change would stay 0o755
	// and leak to any local account. 0o700 on the dir also shields anything inside it.
	if err := os.Chmod(dir, 0o700); err != nil {
		// T107: names the path + fix so an operator who hits EPERM (e.g. a bind-mount onto a dir the
		// server's user doesn't own) can act — chown/chmod the data dir to the server's user.
		return nil, fmt.Errorf("filerepo: cannot secure data dir %q to 0700 (%w); if it is a bind-mount, chown/chmod it to the server's user", dir, err)
	}
	r := &Repo{
		path: filepath.Join(dir, "app.json"),
		d:    emptyDataset(),
	}
	if err := r.load(); err != nil {
		return nil, err
	}
	// Tighten a pre-existing app.json in place too (a freshly written one is 0o600 via flush).
	if _, err := os.Stat(r.path); err == nil {
		if err := os.Chmod(r.path, 0o600); err != nil {
			return nil, fmt.Errorf("filerepo: cannot secure %q to 0600 (%w); chown it to the server's user", r.path, err)
		}
	}
	return r, nil
}

var _ app.Repo = (*Repo)(nil)

func emptyDataset() dataset {
	return dataset{
		Users:          map[string]app.User{},
		Sessions:       map[string]app.Session{},
		PasswordResets: map[string]app.PasswordReset{},
		ChartSources:   map[string]string{},
		ChartLines:     map[string]app.ChartLineIdentity{},
		Bands:          map[string]app.Band{},
		Members:        map[string]app.Membership{},
		Invites:        map[string]app.Invite{},
		InviteLinks:    map[string]app.InviteLink{},
		Songs:          map[string]app.Song{},
		Files:          map[string]app.SongFile{},
		Selections:     map[string]app.FileSelection{},
		SongCues:       map[string]app.SongCues{},
		Setlists:       map[string]app.Setlist{},
		SetlistItems:   map[string]app.SetlistItem{},
		RehearsalNotes: map[string]app.RehearsalNote{},
	}
}

func (r *Repo) load() error {
	b, err := os.ReadFile(r.path)
	if os.IsNotExist(err) {
		return nil // fresh
	}
	if err != nil {
		return fmt.Errorf("filerepo: read: %w", err)
	}
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, &r.d); err != nil {
		return fmt.Errorf("filerepo: parse: %w", err)
	}
	// Nil maps are handled in UnmarshalJSON (reseedNilMaps) for BOTH shapes a document can take
	// them in — absent and explicitly null — by walking the struct, so nothing to enumerate here.

	// T160: drop session husks — records that authenticate nobody. Before T160 the
	// UserID was json:"-", so every persisted session reloaded as {} (empty UserID)
	// and accumulated forever (DeleteSession runs only on explicit logout). Prune
	// them on load and rewrite so no unusable record lingers.
	pruned := 0
	for key, sess := range r.d.Sessions {
		if sess.UserID == "" {
			delete(r.d.Sessions, key)
			pruned++
		}
	}
	if pruned > 0 {
		if err := r.flush(); err != nil {
			return fmt.Errorf("filerepo: prune session husks: %w", err)
		}
	}
	return nil
}

// flush writes the dataset atomically. Caller must hold r.mu.
func (r *Repo) flush() error {
	if r.flushHook != nil {
		if err := r.flushHook(); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(r.d, "", "  ")
	if err != nil {
		return fmt.Errorf("filerepo: marshal: %w", err)
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil { // T107: hashes + tokens — owner-only
		return fmt.Errorf("filerepo: write tmp: %w", err)
	}
	if err := os.Rename(tmp, r.path); err != nil {
		return fmt.Errorf("filerepo: rename: %w", err)
	}
	return nil
}

func memberKey(bandID, userID string) string { return bandID + "|" + userID }

func selectionKey(userID, songID string) string { return userID + "|" + songID }

// ---- users ----

func (r *Repo) CreateUser(u app.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.d.Users {
		if strings.EqualFold(e.Username, u.Username) {
			return app.ErrConflict
		}
		if u.Email != "" && strings.EqualFold(e.Email, u.Email) {
			return app.ErrConflict
		}
	}
	r.d.Users[u.ID] = u
	return r.flush()
}

func (r *Repo) GetUser(id string) (app.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.d.Users[id]
	if !ok {
		return app.User{}, app.ErrNotFound
	}
	return u, nil
}

func (r *Repo) GetUserByUsername(username string) (app.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.d.Users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return app.User{}, app.ErrNotFound
}

func (r *Repo) ListUsers() ([]app.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Collect(maps.Values(r.d.Users)), nil
}

func (r *Repo) GetUserByEmail(email string) (app.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if email == "" {
		return app.User{}, app.ErrNotFound
	}
	for _, u := range r.d.Users {
		if u.Email != "" && strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return app.User{}, app.ErrNotFound
}

func (r *Repo) UpdateUser(u app.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Users[u.ID]; !ok {
		return app.ErrNotFound
	}
	for id, e := range r.d.Users {
		if id == u.ID {
			continue
		}
		if strings.EqualFold(e.Username, u.Username) {
			return app.ErrConflict
		}
		if u.Email != "" && strings.EqualFold(e.Email, u.Email) {
			return app.ErrConflict
		}
	}
	r.d.Users[u.ID] = u
	return r.flush()
}

// ---- sessions ----

func (r *Repo) CreateSession(s app.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Sessions[s.Token] = s
	return r.flush()
}

func (r *Repo) GetSession(token string) (app.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.d.Sessions[token]
	if !ok {
		return app.Session{}, app.ErrNotFound
	}
	return s, nil
}

func (r *Repo) DeleteSession(token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Sessions[token]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Sessions, token)
	return r.flush()
}

func (r *Repo) SessionsForUser(userID string) ([]app.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Session
	for token, s := range r.d.Sessions {
		if s.UserID == userID {
			s.Token = token
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *Repo) UpdateSession(s app.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Sessions[s.Token]; !ok {
		return app.ErrNotFound
	}
	r.d.Sessions[s.Token] = s
	return r.flush()
}

func (r *Repo) DeleteSessionsForUser(userID, keepToken string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for token, s := range r.d.Sessions {
		if s.UserID == userID && token != keepToken {
			delete(r.d.Sessions, token)
		}
	}
	return r.flush()
}

// ---- password resets ----

func (r *Repo) CreatePasswordReset(pr app.PasswordReset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.PasswordResets[pr.TokenHash] = pr
	return r.flush()
}

func (r *Repo) GetPasswordReset(tokenHash string) (app.PasswordReset, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pr, ok := r.d.PasswordResets[tokenHash]
	if !ok {
		return app.PasswordReset{}, app.ErrNotFound
	}
	return pr, nil
}

func (r *Repo) DeletePasswordReset(tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.PasswordResets[tokenHash]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.PasswordResets, tokenHash)
	return r.flush()
}

// ---- chart sources ----

func (r *Repo) SetChartSource(fileID, source string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.ChartSources[fileID] = source
	return r.flush()
}

func (r *Repo) GetChartSource(fileID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	src, ok := r.d.ChartSources[fileID]
	if !ok {
		return "", app.ErrNotFound
	}
	return src, nil
}

func (r *Repo) DeleteChartSource(fileID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.ChartSources[fileID]; !ok {
		return nil // idempotent
	}
	delete(r.d.ChartSources, fileID)
	return r.flush()
}

// ---- chart line identity (T194) ----

func (r *Repo) SetChartLineIdentity(fileID string, li app.ChartLineIdentity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.ChartLines[fileID] = li
	return r.flush()
}

func (r *Repo) GetChartLineIdentity(fileID string) (app.ChartLineIdentity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	li, ok := r.d.ChartLines[fileID]
	if !ok {
		return app.ChartLineIdentity{}, app.ErrNotFound
	}
	return li, nil
}

func (r *Repo) DeleteChartLineIdentity(fileID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.ChartLines[fileID]; !ok {
		return nil // idempotent
	}
	delete(r.d.ChartLines, fileID)
	return r.flush()
}

// ---- bands & memberships ----

func (r *Repo) CreateBand(b app.Band) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Bands[b.ID] = b
	return r.flush()
}

func (r *Repo) GetBand(id string) (app.Band, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.d.Bands[id]
	if !ok {
		return app.Band{}, app.ErrNotFound
	}
	return b, nil
}

func (r *Repo) UpdateBand(b app.Band) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Bands[b.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.Bands[b.ID] = b
	return r.flush()
}

func (r *Repo) DeleteBand(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Bands[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Bands, id)
	return r.flush()
}

func (r *Repo) BandsForUser(userID string) ([]app.Band, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Band
	for _, m := range r.d.Members {
		if m.UserID == userID {
			if b, ok := r.d.Bands[m.BandID]; ok {
				out = append(out, b)
			}
		}
	}
	app.SortBands(out)
	return out, nil
}

func (r *Repo) AddMembership(m app.Membership) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := memberKey(m.BandID, m.UserID)
	if _, ok := r.d.Members[k]; ok {
		return app.ErrConflict
	}
	r.d.Members[k] = m
	return r.flush()
}

func (r *Repo) GetMembership(bandID, userID string) (app.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.d.Members[memberKey(bandID, userID)]
	if !ok {
		return app.Membership{}, app.ErrNotFound
	}
	return m, nil
}

func (r *Repo) UpdateMembership(m app.Membership) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := memberKey(m.BandID, m.UserID)
	if _, ok := r.d.Members[k]; !ok {
		return app.ErrNotFound
	}
	r.d.Members[k] = m
	return r.flush()
}

func (r *Repo) DeleteMembership(bandID, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := memberKey(bandID, userID)
	if _, ok := r.d.Members[k]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Members, k)
	return r.flush()
}

func (r *Repo) MembersOfBand(bandID string) ([]app.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Membership
	for _, m := range r.d.Members {
		if m.BandID == bandID {
			out = append(out, m)
		}
	}
	app.SortMembers(out)
	return out, nil
}

// ---- invites ----

func (r *Repo) CreateInvite(i app.Invite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Invites[i.ID] = i
	return r.flush()
}

func (r *Repo) GetInvite(id string) (app.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.d.Invites[id]
	if !ok {
		return app.Invite{}, app.ErrNotFound
	}
	return i, nil
}

func (r *Repo) UpdateInvite(i app.Invite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Invites[i.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.Invites[i.ID] = i
	return r.flush()
}

func (r *Repo) DeleteInvite(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Invites[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Invites, id)
	return r.flush()
}

func (r *Repo) InvitesForBand(bandID string) ([]app.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Invite
	for _, i := range r.d.Invites {
		if i.BandID == bandID {
			out = append(out, i)
		}
	}
	app.SortInvites(out) // user-visible band panel — stable order (T22)
	return out, nil
}

// PendingInvitesForIdentifiers returns matches in unspecified order — it feeds an
// internal existence/dedup check at invite time, never a user-facing list, so
// order is irrelevant (T22).
func (r *Repo) PendingInvitesForIdentifiers(pairs []app.IdentifierMatch) ([]app.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Invite
	for _, i := range r.d.Invites {
		if i.Status != app.InvitePending {
			continue
		}
		for _, p := range pairs {
			if i.IdentifierKind == p.Kind && i.Identifier == p.Identifier {
				out = append(out, i)
				break
			}
		}
	}
	return out, nil
}

// ---- invite links ----

func (r *Repo) CreateInviteLink(l app.InviteLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.InviteLinks[l.ID] = l
	return r.flush()
}

func (r *Repo) GetInviteLink(id string) (app.InviteLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.d.InviteLinks[id]
	if !ok {
		return app.InviteLink{}, app.ErrNotFound
	}
	return l, nil
}

func (r *Repo) GetInviteLinkByToken(token string) (app.InviteLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if token == "" {
		return app.InviteLink{}, app.ErrNotFound
	}
	for _, l := range r.d.InviteLinks {
		if l.Token == token {
			return l, nil
		}
	}
	return app.InviteLink{}, app.ErrNotFound
}

func (r *Repo) UpdateInviteLink(l app.InviteLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.InviteLinks[l.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.InviteLinks[l.ID] = l
	return r.flush()
}

func (r *Repo) InviteLinksForBand(bandID string) ([]app.InviteLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.InviteLink
	for _, l := range r.d.InviteLinks {
		if l.BandID == bandID {
			out = append(out, l)
		}
	}
	app.SortInviteLinks(out) // user-visible band panel — stable order (T22)
	return out, nil
}

// ---- songs ----

func (r *Repo) CreateSong(s app.Song) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Songs[s.ID] = s
	return r.flush()
}

func (r *Repo) GetSong(id string) (app.Song, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.d.Songs[id]
	if !ok {
		return app.Song{}, app.ErrNotFound
	}
	return s, nil
}

func (r *Repo) UpdateSong(s app.Song) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Songs[s.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.Songs[s.ID] = s
	return r.flush()
}

func (r *Repo) DeleteSong(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Songs[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Songs, id)
	return r.flush()
}

func (r *Repo) SongsOfBand(bandID string) ([]app.Song, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Song
	for _, s := range r.d.Songs {
		if s.BandID == bandID {
			out = append(out, s)
		}
	}
	app.SortSongs(out)
	return out, nil
}

// RenameTag and DeleteTag are the T182 ⟨D5⟩ band-wide tag edits: one lock, one flush, all or nothing.
// They gather every affected song under the lock, apply the change to r.d.Songs, then flush ONCE. If that
// flush fails they restore the pre-edit tags in memory so the in-memory dataset matches the untouched disk
// (the hazard the spec names: r.d.Songs is mutated before flush()). A per-song loop over UpdateSong would
// flush between songs, so an earlier song would survive a mid-way failure — these do not.

func (r *Repo) RenameTag(bandID, from, to string) (int, error) {
	return r.editBandTags(bandID, func(tags []string) ([]string, bool) {
		return app.RenameInTags(tags, from, to)
	})
}

func (r *Repo) DeleteTag(bandID, tag string) (int, error) {
	return r.editBandTags(bandID, func(tags []string) ([]string, bool) {
		return app.DeleteFromTags(tags, tag)
	})
}

// editBandTags applies edit to every song of the band, atomically. edit returns the new tags and whether
// the song changed. Returns the number of songs changed; 0 writes nothing.
func (r *Repo) editBandTags(bandID string, edit func([]string) ([]string, bool)) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	type backup struct {
		id   string
		tags []string
	}
	var backups []backup
	for id, s := range r.d.Songs {
		if s.BandID != bandID {
			continue
		}
		nt, changed := edit(s.Tags)
		if !changed {
			continue
		}
		backups = append(backups, backup{id, s.Tags})
		s.Tags = nt
		r.d.Songs[id] = s
	}
	if len(backups) == 0 {
		return 0, nil
	}
	if err := r.flush(); err != nil {
		for _, b := range backups {
			s := r.d.Songs[b.id]
			s.Tags = b.tags
			r.d.Songs[b.id] = s
		}
		return 0, err
	}
	return len(backups), nil
}

// ---- song files ----

func (r *Repo) CreateSongFile(f app.SongFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Files[f.ID] = f
	return r.flush()
}

func (r *Repo) GetSongFile(id string) (app.SongFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.d.Files[id]
	if !ok {
		return app.SongFile{}, app.ErrNotFound
	}
	return f, nil
}

func (r *Repo) UpdateSongFile(f app.SongFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Files[f.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.Files[f.ID] = f
	return r.flush()
}

func (r *Repo) DeleteSongFile(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Files[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Files, id)
	return r.flush()
}

func (r *Repo) FilesOfSong(songID string) ([]app.SongFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.SongFile
	for _, f := range r.d.Files {
		if f.SongID == songID {
			out = append(out, f)
		}
	}
	app.SortFiles(out)
	return out, nil
}

func (r *Repo) FilesWithBlob(blobHash string) ([]app.SongFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.SongFile
	for _, f := range r.d.Files {
		if f.BlobHash == blobHash {
			out = append(out, f)
		}
	}
	app.SortFiles(out)
	return out, nil
}

func (r *Repo) AllSongFiles() ([]app.SongFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]app.SongFile, 0, len(r.d.Files))
	for _, f := range r.d.Files {
		out = append(out, f)
	}
	app.SortFiles(out)
	return out, nil
}

// ---- file selections (per-member, per-song) ----

func (r *Repo) GetFileSelection(userID, songID string) (app.FileSelection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sel, ok := r.d.Selections[selectionKey(userID, songID)]
	if !ok {
		return app.FileSelection{}, app.ErrNotFound
	}
	return sel, nil
}

func (r *Repo) SetFileSelection(sel app.FileSelection) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Selections[selectionKey(sel.UserID, sel.SongID)] = sel
	return r.flush()
}

func (r *Repo) DeleteFileSelection(userID, songID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := selectionKey(userID, songID)
	if _, ok := r.d.Selections[k]; !ok {
		return nil // idempotent: clearing an unset selection is a no-op
	}
	delete(r.d.Selections, k)
	return r.flush()
}

// ---- song cues (per-member, per-song) ----

func (r *Repo) GetSongCues(userID, songID string) (app.SongCues, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sc, ok := r.d.SongCues[selectionKey(userID, songID)]
	if !ok {
		return app.SongCues{}, app.ErrNotFound
	}
	return sc, nil
}

func (r *Repo) SetSongCues(sc app.SongCues) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.SongCues[selectionKey(sc.UserID, sc.SongID)] = sc
	return r.flush()
}

func (r *Repo) DeleteSongCues(userID, songID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := selectionKey(userID, songID)
	if _, ok := r.d.SongCues[k]; !ok {
		return nil // idempotent: clearing unset cues is a no-op
	}
	delete(r.d.SongCues, k)
	return r.flush()
}

// ---- rehearsal notes (T170) ----

// noteKey is the (owner, song, page) unique key. It must not collide with selectionKey's
// two-field shape, hence the third segment is always present even for page 0.
func noteKey(ownerUserID, songID string, pageInSong int) string {
	return ownerUserID + "|" + songID + "|" + strconv.Itoa(pageInSong)
}

func (r *Repo) CreateOrReplaceRehearsalNote(n app.RehearsalNote) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.RehearsalNotes[noteKey(n.OwnerUserID, n.SongID, n.PageInSong)] = n
	return r.flush()
}

func (r *Repo) GetRehearsalNote(ownerUserID, songID string, pageInSong int) (app.RehearsalNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.d.RehearsalNotes[noteKey(ownerUserID, songID, pageInSong)]
	if !ok {
		return app.RehearsalNote{}, app.ErrNotFound
	}
	return n, nil
}

func (r *Repo) ListRehearsalNotes(ownerUserID, songID string) ([]app.RehearsalNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.RehearsalNote
	for _, n := range r.d.RehearsalNotes {
		if n.OwnerUserID == ownerUserID && n.SongID == songID {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PageInSong < out[j].PageInSong })
	return out, nil
}

func (r *Repo) DeleteRehearsalNote(ownerUserID, songID string, pageInSong int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := noteKey(ownerUserID, songID, pageInSong)
	if _, ok := r.d.RehearsalNotes[k]; !ok {
		return nil // idempotent
	}
	delete(r.d.RehearsalNotes, k)
	return r.flush()
}

func (r *Repo) CountRehearsalNotesByBand(ownerUserID, bandID string) (map[string]int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]int{}
	for _, n := range r.d.RehearsalNotes {
		if n.OwnerUserID == ownerUserID && n.BandID == bandID {
			out[n.SongID]++
		}
	}
	return out, nil
}

func (r *Repo) CountRehearsalNotesByBlob(blobHash string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, note := range r.d.RehearsalNotes {
		if note.BlobHash == blobHash {
			n++
		}
	}
	return n, nil
}

// ---- setlists ----

func (r *Repo) CreateSetlist(sl app.Setlist) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.Setlists[sl.ID] = sl
	return r.flush()
}

func (r *Repo) GetSetlist(id string) (app.Setlist, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sl, ok := r.d.Setlists[id]
	if !ok {
		return app.Setlist{}, app.ErrNotFound
	}
	return sl, nil
}

func (r *Repo) UpdateSetlist(sl app.Setlist) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Setlists[sl.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.Setlists[sl.ID] = sl
	return r.flush()
}

func (r *Repo) DeleteSetlist(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.Setlists[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.Setlists, id)
	return r.flush()
}

func (r *Repo) SetlistsOfBand(bandID string) ([]app.Setlist, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.Setlist
	for _, sl := range r.d.Setlists {
		if sl.BandID == bandID {
			out = append(out, sl)
		}
	}
	app.SortSetlists(out)
	return out, nil
}

func (r *Repo) CreateSetlistItem(it app.SetlistItem) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.d.SetlistItems[it.ID] = it
	return r.flush()
}

func (r *Repo) GetSetlistItem(id string) (app.SetlistItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.d.SetlistItems[id]
	if !ok {
		return app.SetlistItem{}, app.ErrNotFound
	}
	return it, nil
}

func (r *Repo) UpdateSetlistItem(it app.SetlistItem) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.SetlistItems[it.ID]; !ok {
		return app.ErrNotFound
	}
	r.d.SetlistItems[it.ID] = it
	return r.flush()
}

func (r *Repo) DeleteSetlistItem(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.d.SetlistItems[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.d.SetlistItems, id)
	return r.flush()
}

func (r *Repo) ItemsOfSetlist(setlistID string) ([]app.SetlistItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.SetlistItem
	for _, it := range r.d.SetlistItems {
		if it.SetlistID == setlistID {
			out = append(out, it)
		}
	}
	app.SortSetlistItems(out)
	return out, nil
}
