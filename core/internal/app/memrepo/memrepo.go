// Package memrepo is an in-memory app.Repo: the reference backend for tests and
// throwaway dev runs. State is lost on restart. It enforces the same uniqueness
// and not-found contract as the file backend, just without disk.
//
// Boundary: imports app + stdlib only.
package memrepo

import (
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"troubastack/core/internal/app"
)

// Repo is the in-memory store. All access is mutex-guarded so it is safe for
// concurrent HTTP handlers.
type Repo struct {
	mu sync.RWMutex

	users          map[string]app.User              // id -> user
	sessions       map[string]app.Session           // token hash -> session (T160)
	passwordResets map[string]app.PasswordReset     // token hash -> reset grant
	chartSources   map[string]string                // file id -> chart source text
	chartLines     map[string]app.ChartLineIdentity // file id -> its source's line ids (T194)
	bands          map[string]app.Band              // id -> band
	members        map[string]app.Membership        // bandID|userID -> membership
	invites        map[string]app.Invite            // id -> invite
	inviteLinks    map[string]app.InviteLink        // id -> invite link
	songs          map[string]app.Song              // id -> song
	files          map[string]app.SongFile          // id -> song file
	selections     map[string]app.FileSelection     // userID|songID -> personal selection
	songCues       map[string]app.SongCues          // userID|songID -> personal cues (T50)
	setlists       map[string]app.Setlist           // id -> setlist
	setlistItems   map[string]app.SetlistItem       // id -> setlist item
	rehearsalNotes map[string]app.RehearsalNote     // ownerID|songID|page -> note (T170)
}

// New returns an empty in-memory Repo.
func New() *Repo {
	return &Repo{
		users:          map[string]app.User{},
		sessions:       map[string]app.Session{},
		passwordResets: map[string]app.PasswordReset{},
		chartSources:   map[string]string{},
		chartLines:     map[string]app.ChartLineIdentity{},
		bands:          map[string]app.Band{},
		members:        map[string]app.Membership{},
		invites:        map[string]app.Invite{},
		inviteLinks:    map[string]app.InviteLink{},
		songs:          map[string]app.Song{},
		files:          map[string]app.SongFile{},
		selections:     map[string]app.FileSelection{},
		songCues:       map[string]app.SongCues{},
		setlists:       map[string]app.Setlist{},
		setlistItems:   map[string]app.SetlistItem{},
		rehearsalNotes: map[string]app.RehearsalNote{},
	}
}

var _ app.Repo = (*Repo)(nil)

func memberKey(bandID, userID string) string { return bandID + "|" + userID }

func selectionKey(userID, songID string) string { return userID + "|" + songID }

// ---- users ----

func (r *Repo) CreateUser(u app.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.users {
		if strings.EqualFold(e.Username, u.Username) {
			return app.ErrConflict
		}
		if u.Email != "" && strings.EqualFold(e.Email, u.Email) {
			return app.ErrConflict
		}
	}
	r.users[u.ID] = u
	return nil
}

func (r *Repo) GetUser(id string) (app.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.users[id]
	if !ok {
		return app.User{}, app.ErrNotFound
	}
	return u, nil
}

func (r *Repo) GetUserByUsername(username string) (app.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return app.User{}, app.ErrNotFound
}

func (r *Repo) ListUsers() ([]app.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Collect(maps.Values(r.users)), nil
}

func (r *Repo) GetUserByEmail(email string) (app.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if email == "" {
		return app.User{}, app.ErrNotFound
	}
	for _, u := range r.users {
		if u.Email != "" && strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return app.User{}, app.ErrNotFound
}

func (r *Repo) UpdateUser(u app.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[u.ID]; !ok {
		return app.ErrNotFound
	}
	// Enforce uniqueness against OTHER users.
	for id, e := range r.users {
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
	r.users[u.ID] = u
	return nil
}

// ---- sessions ----

func (r *Repo) CreateSession(s app.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[s.Token] = s
	return nil
}

func (r *Repo) GetSession(token string) (app.Session, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sessions[token]
	if !ok {
		return app.Session{}, app.ErrNotFound
	}
	return s, nil
}

func (r *Repo) DeleteSession(token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.sessions[token]; !ok {
		return app.ErrNotFound
	}
	delete(r.sessions, token)
	return nil
}

func (r *Repo) SessionsForUser(userID string) ([]app.Session, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Session
	for token, s := range r.sessions {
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
	if _, ok := r.sessions[s.Token]; !ok {
		return app.ErrNotFound
	}
	r.sessions[s.Token] = s
	return nil
}

func (r *Repo) DeleteSessionsForUser(userID, keepToken string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for token, s := range r.sessions {
		if s.UserID == userID && token != keepToken {
			delete(r.sessions, token)
		}
	}
	return nil
}

// ---- password resets ----

func (r *Repo) CreatePasswordReset(pr app.PasswordReset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.passwordResets[pr.TokenHash] = pr
	return nil
}

func (r *Repo) GetPasswordReset(tokenHash string) (app.PasswordReset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	pr, ok := r.passwordResets[tokenHash]
	if !ok {
		return app.PasswordReset{}, app.ErrNotFound
	}
	return pr, nil
}

func (r *Repo) DeletePasswordReset(tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.passwordResets[tokenHash]; !ok {
		return app.ErrNotFound
	}
	delete(r.passwordResets, tokenHash)
	return nil
}

// ---- chart sources ----

func (r *Repo) SetChartSource(fileID, source string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chartSources[fileID] = source
	return nil
}

func (r *Repo) GetChartSource(fileID string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src, ok := r.chartSources[fileID]
	if !ok {
		return "", app.ErrNotFound
	}
	return src, nil
}

func (r *Repo) DeleteChartSource(fileID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.chartSources, fileID) // idempotent — not-found is not an error
	return nil
}

// ---- chart line identity (T194) ----

func (r *Repo) SetChartLineIdentity(fileID string, li app.ChartLineIdentity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chartLines[fileID] = li
	return nil
}

func (r *Repo) GetChartLineIdentity(fileID string) (app.ChartLineIdentity, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	li, ok := r.chartLines[fileID]
	if !ok {
		return app.ChartLineIdentity{}, app.ErrNotFound
	}
	return li, nil
}

func (r *Repo) DeleteChartLineIdentity(fileID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.chartLines, fileID) // idempotent
	return nil
}

// ---- bands & memberships ----

func (r *Repo) CreateBand(b app.Band) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bands[b.ID] = b
	return nil
}

func (r *Repo) GetBand(id string) (app.Band, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	b, ok := r.bands[id]
	if !ok {
		return app.Band{}, app.ErrNotFound
	}
	return b, nil
}

func (r *Repo) UpdateBand(b app.Band) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.bands[b.ID]; !ok {
		return app.ErrNotFound
	}
	r.bands[b.ID] = b
	return nil
}

func (r *Repo) DeleteBand(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.bands[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.bands, id)
	return nil
}

func (r *Repo) BandsForUser(userID string) ([]app.Band, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Band
	for _, m := range r.members {
		if m.UserID == userID {
			if b, ok := r.bands[m.BandID]; ok {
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
	if _, ok := r.members[k]; ok {
		return app.ErrConflict
	}
	r.members[k] = m
	return nil
}

func (r *Repo) GetMembership(bandID, userID string) (app.Membership, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.members[memberKey(bandID, userID)]
	if !ok {
		return app.Membership{}, app.ErrNotFound
	}
	return m, nil
}

func (r *Repo) UpdateMembership(m app.Membership) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := memberKey(m.BandID, m.UserID)
	if _, ok := r.members[k]; !ok {
		return app.ErrNotFound
	}
	r.members[k] = m
	return nil
}

func (r *Repo) DeleteMembership(bandID, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := memberKey(bandID, userID)
	if _, ok := r.members[k]; !ok {
		return app.ErrNotFound
	}
	delete(r.members, k)
	return nil
}

func (r *Repo) MembersOfBand(bandID string) ([]app.Membership, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Membership
	for _, m := range r.members {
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
	r.invites[i.ID] = i
	return nil
}

func (r *Repo) GetInvite(id string) (app.Invite, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i, ok := r.invites[id]
	if !ok {
		return app.Invite{}, app.ErrNotFound
	}
	return i, nil
}

func (r *Repo) UpdateInvite(i app.Invite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.invites[i.ID]; !ok {
		return app.ErrNotFound
	}
	r.invites[i.ID] = i
	return nil
}

func (r *Repo) DeleteInvite(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.invites[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.invites, id)
	return nil
}

func (r *Repo) InvitesForBand(bandID string) ([]app.Invite, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Invite
	for _, i := range r.invites {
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
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Invite
	for _, i := range r.invites {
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
	r.inviteLinks[l.ID] = l
	return nil
}

func (r *Repo) GetInviteLink(id string) (app.InviteLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	l, ok := r.inviteLinks[id]
	if !ok {
		return app.InviteLink{}, app.ErrNotFound
	}
	return l, nil
}

func (r *Repo) GetInviteLinkByToken(token string) (app.InviteLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if token == "" {
		return app.InviteLink{}, app.ErrNotFound
	}
	for _, l := range r.inviteLinks {
		if l.Token == token {
			return l, nil
		}
	}
	return app.InviteLink{}, app.ErrNotFound
}

func (r *Repo) UpdateInviteLink(l app.InviteLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.inviteLinks[l.ID]; !ok {
		return app.ErrNotFound
	}
	r.inviteLinks[l.ID] = l
	return nil
}

func (r *Repo) InviteLinksForBand(bandID string) ([]app.InviteLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.InviteLink
	for _, l := range r.inviteLinks {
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
	r.songs[s.ID] = s
	return nil
}

func (r *Repo) GetSong(id string) (app.Song, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.songs[id]
	if !ok {
		return app.Song{}, app.ErrNotFound
	}
	return s, nil
}

func (r *Repo) UpdateSong(s app.Song) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.songs[s.ID]; !ok {
		return app.ErrNotFound
	}
	r.songs[s.ID] = s
	return nil
}

func (r *Repo) DeleteSong(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.songs[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.songs, id)
	return nil
}

func (r *Repo) SongsOfBand(bandID string) ([]app.Song, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Song
	for _, s := range r.songs {
		if s.BandID == bandID {
			out = append(out, s)
		}
	}
	app.SortSongs(out)
	return out, nil
}

// RenameTag / DeleteTag: the T182 ⟨D5⟩ band-wide tag edits. In-memory there is no flush, so atomicity is
// just the single write lock — every affected song changes together or (on a zero match) none does. They
// share app.RenameInTags / app.DeleteFromTags with filerepo so the merge-and-dedup rule is one definition.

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

func (r *Repo) editBandTags(bandID string, edit func([]string) ([]string, bool)) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := 0
	for id, s := range r.songs {
		if s.BandID != bandID {
			continue
		}
		nt, did := edit(s.Tags)
		if !did {
			continue
		}
		s.Tags = nt
		r.songs[id] = s
		changed++
	}
	return changed, nil
}

// ---- song files ----

func (r *Repo) CreateSongFile(f app.SongFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[f.ID] = f
	return nil
}

func (r *Repo) GetSongFile(id string) (app.SongFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	f, ok := r.files[id]
	if !ok {
		return app.SongFile{}, app.ErrNotFound
	}
	return f, nil
}

func (r *Repo) UpdateSongFile(f app.SongFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.files[f.ID]; !ok {
		return app.ErrNotFound
	}
	r.files[f.ID] = f
	return nil
}

func (r *Repo) DeleteSongFile(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.files[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.files, id)
	return nil
}

func (r *Repo) FilesOfSong(songID string) ([]app.SongFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.SongFile
	for _, f := range r.files {
		if f.SongID == songID {
			out = append(out, f)
		}
	}
	app.SortFiles(out)
	return out, nil
}

func (r *Repo) FilesWithBlob(blobHash string) ([]app.SongFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.SongFile
	for _, f := range r.files {
		if f.BlobHash == blobHash {
			out = append(out, f)
		}
	}
	app.SortFiles(out)
	return out, nil
}

func (r *Repo) AllSongFiles() ([]app.SongFile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]app.SongFile, 0, len(r.files))
	for _, f := range r.files {
		out = append(out, f)
	}
	app.SortFiles(out)
	return out, nil
}

// ---- file selections (per-member, per-song) ----

func (r *Repo) GetFileSelection(userID, songID string) (app.FileSelection, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sel, ok := r.selections[selectionKey(userID, songID)]
	if !ok {
		return app.FileSelection{}, app.ErrNotFound
	}
	return sel, nil
}

func (r *Repo) SetFileSelection(sel app.FileSelection) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.selections[selectionKey(sel.UserID, sel.SongID)] = sel
	return nil
}

func (r *Repo) DeleteFileSelection(userID, songID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.selections, selectionKey(userID, songID))
	return nil
}

// ---- song cues (per-member, per-song) ----

func (r *Repo) GetSongCues(userID, songID string) (app.SongCues, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sc, ok := r.songCues[selectionKey(userID, songID)]
	if !ok {
		return app.SongCues{}, app.ErrNotFound
	}
	return sc, nil
}

func (r *Repo) SetSongCues(sc app.SongCues) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.songCues[selectionKey(sc.UserID, sc.SongID)] = sc
	return nil
}

func (r *Repo) DeleteSongCues(userID, songID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.songCues, selectionKey(userID, songID))
	return nil
}

// ---- rehearsal notes (T170) ----

// noteKey is the (owner, song, page) unique key — the third segment is always present so
// it can never collide with selectionKey's two-field shape.
func noteKey(ownerUserID, songID string, pageInSong int) string {
	return ownerUserID + "|" + songID + "|" + strconv.Itoa(pageInSong)
}

func (r *Repo) CreateOrReplaceRehearsalNote(n app.RehearsalNote) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rehearsalNotes[noteKey(n.OwnerUserID, n.SongID, n.PageInSong)] = n
	return nil
}

func (r *Repo) GetRehearsalNote(ownerUserID, songID string, pageInSong int) (app.RehearsalNote, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n, ok := r.rehearsalNotes[noteKey(ownerUserID, songID, pageInSong)]
	if !ok {
		return app.RehearsalNote{}, app.ErrNotFound
	}
	return n, nil
}

func (r *Repo) ListRehearsalNotes(ownerUserID, songID string) ([]app.RehearsalNote, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.RehearsalNote
	for _, n := range r.rehearsalNotes {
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
	delete(r.rehearsalNotes, noteKey(ownerUserID, songID, pageInSong))
	return nil
}

func (r *Repo) CountRehearsalNotesByBand(ownerUserID, bandID string) (map[string]int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := map[string]int{}
	for _, n := range r.rehearsalNotes {
		if n.OwnerUserID == ownerUserID && n.BandID == bandID {
			out[n.SongID]++
		}
	}
	return out, nil
}

func (r *Repo) CountRehearsalNotesByBlob(blobHash string) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := 0
	for _, note := range r.rehearsalNotes {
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
	r.setlists[sl.ID] = sl
	return nil
}

func (r *Repo) GetSetlist(id string) (app.Setlist, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sl, ok := r.setlists[id]
	if !ok {
		return app.Setlist{}, app.ErrNotFound
	}
	return sl, nil
}

func (r *Repo) UpdateSetlist(sl app.Setlist) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.setlists[sl.ID]; !ok {
		return app.ErrNotFound
	}
	r.setlists[sl.ID] = sl
	return nil
}

func (r *Repo) DeleteSetlist(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.setlists[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.setlists, id)
	return nil
}

func (r *Repo) SetlistsOfBand(bandID string) ([]app.Setlist, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.Setlist
	for _, sl := range r.setlists {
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
	r.setlistItems[it.ID] = it
	return nil
}

func (r *Repo) GetSetlistItem(id string) (app.SetlistItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	it, ok := r.setlistItems[id]
	if !ok {
		return app.SetlistItem{}, app.ErrNotFound
	}
	return it, nil
}

func (r *Repo) UpdateSetlistItem(it app.SetlistItem) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.setlistItems[it.ID]; !ok {
		return app.ErrNotFound
	}
	r.setlistItems[it.ID] = it
	return nil
}

func (r *Repo) DeleteSetlistItem(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.setlistItems[id]; !ok {
		return app.ErrNotFound
	}
	delete(r.setlistItems, id)
	return nil
}

func (r *Repo) ItemsOfSetlist(setlistID string) ([]app.SetlistItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []app.SetlistItem
	for _, it := range r.setlistItems {
		if it.SetlistID == setlistID {
			out = append(out, it)
		}
	}
	app.SortSetlistItems(out)
	return out, nil
}
