// Package app is the "normal web" relational domain: users, sessions, bands,
// memberships, invites, and song metadata. It is DELIBERATELY separate from the
// per-song annotation engine/store (internal/{engine,store,domain}) — those hold
// the append-only annotation history; this package holds the relational entities
// that frame it (who, which band, which songs exist).
//
// Membership policy (docs/risks.md R8): anyone may create a band; you add users
// by an EXPLICIT identifier (username | email | uuid); users are NOT discoverable
// (you cannot browse others); an invite is a CONSENT request — the invitee must
// accept before becoming a member.
//
// Boundary (I14):
//   - MAY import: stdlib + golang.org/x/crypto/bcrypt.
//   - MUST NOT import: sync, bake, httpapi, the annotation store, or any client.
//     This package answers "who are you / which band / which songs"; transport
//     (httpapi) and the annotation engine sit above it.
package app

import (
	"errors"
	"time"
)

// Sentinel errors returned by the Repo and the service layer. httpapi maps these
// to status codes.
var (
	ErrNotFound       = errors.New("app: not found")
	ErrConflict       = errors.New("app: conflict")      // unique constraint (username/email)
	ErrForbidden      = errors.New("app: forbidden")     // authenticated but not allowed
	ErrUnauthorized   = errors.New("app: unauthorized")  // no/invalid session
	ErrInvalidInput   = errors.New("app: invalid input") // 400-class
	ErrInviteResolved = errors.New("app: invite already resolved")
	// T170: a binary upload can fail in two ways a 400 does not describe. Kept separate from
	// ErrInvalidInput so the caller learns WHICH rule it broke without parsing the message.
	ErrUnsupportedMedia = errors.New("app: unsupported media type") // 415
	ErrTooLarge         = errors.New("app: payload too large")      // 413
)

// Role is a member's role within a band. The band owner is always admin.
type Role string

const (
	RoleAdmin     Role = "admin"
	RoleConductor Role = "conductor"
	RoleMember    Role = "member"
)

// ValidRole reports whether r is a known role.
func ValidRole(r Role) bool {
	switch r {
	case RoleAdmin, RoleConductor, RoleMember:
		return true
	}
	return false
}

// IdentifierKind is how an invite names its invitee. Users are not discoverable,
// so an invite always carries an EXACT identifier of one of these kinds.
type IdentifierKind string

const (
	KindUsername IdentifierKind = "username"
	KindEmail    IdentifierKind = "email"
	KindUUID     IdentifierKind = "uuid"
)

// ValidIdentifierKind reports whether k is a known identifier kind.
func ValidIdentifierKind(k IdentifierKind) bool {
	switch k {
	case KindUsername, KindEmail, KindUUID:
		return true
	}
	return false
}

// InviteStatus is the lifecycle of an invite.
type InviteStatus string

const (
	InvitePending  InviteStatus = "pending"
	InviteAccepted InviteStatus = "accepted"
	InviteDeclined InviteStatus = "declined"
)

// AvatarKind selects which silhouette avatar a user displays. "" is treated as
// neutral when rendering.
type AvatarKind string

const (
	AvatarMan     AvatarKind = "man"
	AvatarWoman   AvatarKind = "woman"
	AvatarNeutral AvatarKind = "neutral"
)

// ValidAvatarKind reports whether k is an allowed avatar kind ("" allowed).
func ValidAvatarKind(k AvatarKind) bool {
	switch k {
	case "", AvatarMan, AvatarWoman, AvatarNeutral:
		return true
	}
	return false
}

// User is a registered account. PasswordHash is a bcrypt hash; it is NEVER
// serialized to clients (see PublicUser).
type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	DisplayName  string     `json:"displayName"`
	Email        string     `json:"email,omitempty"`
	AvatarKind   AvatarKind `json:"avatarKind,omitempty"`
	PasswordHash string     `json:"-"`
	CreatedAt    time.Time  `json:"createdAt"`
	// VerifiedEmail is the address its owner confirmed (T213). It counts only while it equals Email, so any
	// change of address, by any path, needs a new confirmation. Never exported, never sent to clients.
	VerifiedEmail string `json:"verifiedEmail,omitempty"`
}

// PublicUser is the client-safe projection of a User (no password hash, no email
// of others is leaked beyond what the API intends).
type PublicUser struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email,omitempty"`
	AvatarKind  AvatarKind `json:"avatarKind,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// Public returns the client-safe projection.
func (u User) Public() PublicUser {
	return PublicUser{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		AvatarKind:  u.AvatarKind,
		CreatedAt:   u.CreatedAt,
	}
}

// Session is a bearer token bound to a user, PERSISTED so a server restart no
// longer signs the whole band out (T160). Only the SHA-256 HASH of the token is
// stored — as the repo map key, the same shape PasswordReset uses — so a leaked
// app.json yields no usable tokens. UserID/CreatedAt are serialised; the raw token
// is never written and the Token field is empty on a record loaded from disk.
// (Before T160 every field was json:"-", so each persisted record was an empty
// husk that authenticated nobody after a restart — the bug this fixes.)
type Session struct {
	Token     string    `json:"-"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	// Device and LastSeenAt feed the list of logged-in devices (T214, devices.go). Both are empty on a
	// session opened before it, until that session is used again.
	Device     string    `json:"device,omitempty"`
	LastSeenAt time.Time `json:"lastSeenAt,omitzero"`
}

// PasswordReset is a one-time, admin-issued credential-recovery grant (T21). The
// plaintext token travels out-of-band — a link the admin hands the user in
// person or in the band chat, the same trust model as invite links — and only
// its SHA-256 hash is stored, so a leaked dataset yields no usable tokens.
// Consuming it sets a new password AND invalidates every existing session for
// the user. Single-use (deleted on consume) and expires after PasswordResetTTL.
type PasswordReset struct {
	TokenHash string    `json:"tokenHash"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	// Login marks an operator's login link (T216): it opens a session and sets no password. A token of one
	// kind is unknown to the other.
	Login bool `json:"login,omitempty"`
}

// Band is a group. The owner is always an admin member.
type Band struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OwnerID   string    `json:"ownerId"`
	CreatedAt time.Time `json:"createdAt"`
	// T152: author-declared folder identity, STORED so a folder round-trip (export→import) preserves it —
	// exactly as T139 does for a song's slug. Shortname is the `make band=<shortname>` handle and the key
	// cmd/seed matches on (and the identity T150 builds on). Empty for a band created in-app / a pre-T152
	// import; import stores the folder's declared values verbatim, export emits them back.
	Shortname string `json:"shortname,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Notes     string `json:"notes,omitempty"`

	// Musicians + Parts (T203) are the band-level line-up vocabulary, stored on the band aggregate. Members
	// auto-appear in the roster at read time (not stored until edited); stored entries hold overrides (a
	// stage name, an order) and guests. Additive; round-trip in band.json.
	Musicians []Musician `json:"musicians,omitempty"`
	Parts     []Part     `json:"parts,omitempty"`
	Channels  []Channel  `json:"channels,omitempty"` // T204: custom console-track groups (parts reference by id)

	// T205: when true, the "Made with TroubaStack" mark is NOT printed on exported PDFs (concert print, file
	// print, running order, sound sheet). Zero value = false = shown, so every existing band keeps the default
	// with no migration. Admin-edited; carried in band.json. Never affects generated charts (chartpdf).
	HidePdfMark bool `json:"hidePdfMark,omitempty"`
}

// Membership ties a user to a band with a role.
type Membership struct {
	BandID    string    `json:"bandId"`
	UserID    string    `json:"userId"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// Invite is a consent request to join a band, addressed to an exact identifier.
// The invitee is not necessarily a known user at invite time (not discoverable),
// so the invite stores the raw identifier + kind and is matched to a user only
// when that user lists/accepts it.
type Invite struct {
	ID             string         `json:"id"`
	BandID         string         `json:"bandId"`
	Identifier     string         `json:"identifier"`
	IdentifierKind IdentifierKind `json:"kind"`
	InvitedBy      string         `json:"invitedBy"`
	Status         InviteStatus   `json:"status"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// InviteLink is a tokenized, shareable join link for a band. Unlike an Invite
// (addressed to a specific identifier), an InviteLink is an open door: anyone who
// holds the unguessable Token may join the band as Role. Clicking accept IS the
// consent. Links can carry an expiry, a max-use cap, and may be revoked.
type InviteLink struct {
	ID        string     `json:"id"`
	BandID    string     `json:"bandId"`
	Token     string     `json:"token"`
	Role      Role       `json:"role"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	MaxUses   int        `json:"maxUses"` // 0 = unlimited
	Uses      int        `json:"uses"`
	CreatedBy string     `json:"createdBy"`
	CreatedAt time.Time  `json:"createdAt"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
}

// Song is band-scoped metadata only. The annotation history lives in the separate
// engine/store keyed by this SongID; here we just record that the song exists.
//
// Slug is a STORED identifier, unique within the band — NOT derived from Title (T139).
// It is what export/folder form carries (annotations/<slug>.json, setlists[].items[].song),
// so it must survive a title edit unchanged; a title is a display field, a slug is an identity.
// Import stores the folder's declared slug verbatim; create derives one once (app.Slugify);
// export emits the stored slug, deriving lazily only for songs that predate this field ("").
type Song struct {
	ID        string    `json:"id"`
	BandID    string    `json:"bandId"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug,omitempty"`
	Artist    string    `json:"artist,omitempty"`
	Key       string    `json:"key,omitempty"`
	Tempo     int       `json:"tempo,omitempty"` // BPM; 0 = unset
	Meter     string    `json:"meter,omitempty"` // canonical "N/D" (T86); "" = unset = 4/4
	Tags      []string  `json:"tags,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`

	// Lineup (T203) is who plays/sings what in THIS song — explicit, no inheritance: a musician absent from
	// the list does not play the song. SoundNote is what the engineer needs for it. Both additive/omitempty.
	Lineup    []LineupEntry `json:"lineup,omitempty"`
	SoundNote string        `json:"soundNote,omitempty"`
}

// --- T203: line-ups — who plays/sings what, per song ---

// Part kinds + input kinds (the band vocabulary's enums).
const (
	PartVoice      = "voice"
	PartInstrument = "instrument"
	PartOther      = "other"

	InputMic  = "mic"
	InputDI   = "di"
	InputLine = "line"
	InputNone = "none" // unamplified / acoustic: in the grid + sheet, no channel key, no patch line
)

// Musician is a band-level person who can appear in a song's line-up. An account musician is linked by UserID
// (its id is uuidV5(bandID,"musician:"+userId), lazily materialized + idempotent); a guest has UserID "" and a
// random stored id. Name is a guest's name, or a stage-name OVERRIDE for an account (empty ⇒ the account's
// live display name, resolved at read). Order is the stage order (0 ⇒ by first appearance).
type Musician struct {
	ID     string `json:"id"`
	UserID string `json:"userId,omitempty"`
	Name   string `json:"name,omitempty"`
	Order  int    `json:"order,omitempty"`
	// Instruments is the musician's personal-instrument vocabulary — the part ids they play in THIS band
	// ("A plays guitar"), independent of any one song. The editor shows a column for each (union with the
	// instruments actually used), so a column never vanishes when its last usage is toggled off (T203 stage 2,
	// Fable ruling 1). Carried by .tband. Voice/shared parts are NOT listed here (they route differently).
	Instruments []string `json:"instruments,omitempty"`
	// Hidden (T210) removes this musician from the band's line-up projection EVERYWHERE, for every member, as
	// if they did not exist: the Line-ups grid, the by-part view, and every concert's sound sheet, CSV, PDF and
	// auto-number. Nothing is deleted — the song line-ups keep their entries, so clearing the flag restores
	// everything. Band scope (an admin toggles it; the one-click ↺ bar brings them back). The sheet projection
	// drops them and their line-up entries at the source (filterHidden), so every downstream output follows.
	Hidden bool `json:"hidden,omitempty"`
}

// Part is a band-level vocabulary entry. Kind routes the sound-sheet grid (voice parts share one channel per
// person; instrument parts get their own). Short is the sheet abbreviation (derived from Name when empty).
// Input feeds the patch list (none ⇒ unamplified). Shared ⇒ one physical source passed between players (its
// own grid column). Order places a shared column. Line-ups reference a part by ID (M1), so a rename is
// metadata-only and merge is the only band-wide rewrite.
type Part struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Short  string `json:"short,omitempty"`
	Input  string `json:"input,omitempty"`
	Shared bool   `json:"shared,omitempty"`
	Order  int    `json:"order,omitempty"`
	// ChannelID (T204) groups this part onto a custom console track (a Channel). Absent = the part's DEFAULT
	// channel: "voice" for a voice part, its own "p:<id>" track for a personal instrument. A shared part keeps
	// its own column regardless (shared wins). Carried by .tband.
	ChannelID string `json:"channelId,omitempty"`
}

// Channel (T204) is a band-level console TRACK: several parts a musician carries on one input (e.g. an acoustic
// guitar and an autoharp on one DI), cycled in the grid. First-class so a rename never re-keys the patch — the
// key is the id (g:<id>), the Name is only a label. Additive; round-trips in band.json.
type Channel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Order int    `json:"order,omitempty"`
}

// LineupEntry is one musician's role in a song: the parts they play (by Part.ID), whether the song works
// without them (Optional), and a free note.
type LineupEntry struct {
	MusicianID string   `json:"musicianId"`
	PartIDs    []string `json:"partIds"`
	Optional   bool     `json:"optional,omitempty"`
	Note       string   `json:"note,omitempty"`
}

// ChannelPatch (T203, RESERVED in stage 1) is one console channel for a concert — the channel key
// (voice:<musicianId> | inst:<musicianId>:<partId> | shared:<partId>), the console input number, and an
// optional label. Per-setlist, because the console changes with the venue. Additive; the editor comes later.
type ChannelPatch struct {
	Channel string `json:"channel"`
	Input   int    `json:"input,omitempty"`
	Name    string `json:"name,omitempty"`
}

// SongFile is metadata for a binary file (sheet music PDF / image) attached to a
// song. The bytes themselves live in a content-addressed blob.Store keyed by
// BlobHash; this record is the relational pointer to them. BandID is denormalized
// from the song so download authorization (members-only) needs no song lookup.
type SongFile struct {
	ID           string    `json:"id"`
	SongID       string    `json:"songId"`
	BandID       string    `json:"bandId"`
	Filename     string    `json:"filename"`
	ContentType  string    `json:"contentType"`
	Size         int64     `json:"size"`
	BlobHash     string    `json:"blobHash"`
	DisplayOrder int       `json:"displayOrder"`
	UploadedBy   string    `json:"uploadedBy"`
	CreatedAt    time.Time `json:"createdAt"`

	// Generated marks a file the server renders from a text source (T19 text
	// charts) rather than an upload — the UI offers "edit source" instead of
	// "replace file". Revision bumps each time the source is re-rendered into this
	// same file id (the chart source itself lives in the repo, keyed by file id).
	Generated bool `json:"generated,omitempty"`
	Revision  int  `json:"revision,omitempty"`

	// Crop (T198) is the optional, NON-DESTRUCTIVE per-page bake area for an UPLOADED PDF (never a
	// Generated chart, P4). Absent ⇒ the whole page bakes, exactly as before. The PDF bytes are never
	// modified (P1); a crop is pure metadata that enters the bake — the raster cache key and the cropped,
	// higher-DPI render — and is a VIEW transform on annotations, which keep their full-page coordinates (P3).
	Crop *Crop `json:"crop,omitempty"`
}

// Crop is T198's per-page bake area for an uploaded PDF. Rects live in the SOURCE page frame, normalized
// [0,1] with origin top-left — the SAME frame as annotations, so one transform serves both at bake time.
type Crop struct {
	// Auto turns on autodetect for this file: pages with no rect get one computed at bake time and persisted
	// with Source "auto" (so the result is stable and visible). A manual rect is never overwritten.
	Auto bool `json:"auto,omitempty"`
	// LockAR is T198 policy A (default true): a rect is locked to the source page's aspect ratio, so a crop is
	// a pure zoom and the tablet page shape never changes. Policy B (free rect) is a later toggle, not a
	// rewrite — this field is carried now so B needs no migration. Not omitempty: false must round-trip.
	LockAR bool `json:"lockAR"`
	// Pages maps a stringified 0-based page index ("0","1",…) to its bake area. A page with no entry bakes
	// uncropped.
	Pages map[string]CropRect `json:"pages,omitempty"`
}

// CropRect is one page's bake area in the source page frame, normalized [0,1], origin top-left. X,Y,W,H
// describe the window's UNROTATED box; Angle (T199) rotates that box about its own centre so a crooked scan
// bakes straight. The bake straightens the content and cuts the upright window.
type CropRect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
	// Angle (T199) is the per-page deskew in degrees, + = counter-clockwise correction; 0 or absent ⇒ no
	// rotation, which bakes byte-identically to T198 for that page (P1). Rounded to 0.05° on save and import
	// so tiny float noise can't mint a new raster hash; |angle| ≤ 10 (small-skew only — a quarter-turn is the
	// musician's job, out of scope).
	Angle  float64 `json:"angle,omitempty"`
	Source string  `json:"source"` // "manual" (user-drawn, never auto-overwritten) | "auto" (detected)
}

// FileSelection is a member's PERSONAL, ordered choice of which of a song's pool
// files to display, in their chosen order. It is keyed by (UserID, SongID) and is
// private to that user — it never affects what another member sees. FileIDs is a
// subset of the song's shared file pool; entries whose file has since left the pool
// are skipped on read (deleted files drop out gracefully).
type FileSelection struct {
	UserID  string   `json:"userId"`
	SongID  string   `json:"songId"`
	FileIDs []string `json:"fileIds"`
}

// SongCue is one PERSONAL cue on a song — a stable icon id plus an optional tint
// — telling the member what to prepare ("mic + red guitar-electric" = this song
// they sing and play the red electric). Icon is a stable string id from the
// curated set (docs/tasks/T50); an unknown id renders as the `note` fallback
// client-side rather than erroring, so new icons can ship server/studio-side
// before every app knows them. Color is "" (neutral) or an "#rrggbb" hex tint.
type SongCue struct {
	Icon  string `json:"icon"`
	Color string `json:"color,omitempty"`
}

// SongCues is a member's PERSONAL, ordered list of cues for a song, keyed by
// (UserID, SongID) and private to that user (T50). It rides the member's own
// per-member bake; it never affects what another member sees. Order is preserved
// as stored (the member's chosen display order).
type SongCues struct {
	UserID string    `json:"userId"`
	SongID string    `json:"songId"`
	Cues   []SongCue `json:"cues"`
}

// RehearsalNote is a bitmap a musician drew on Stage over one page of one song, sent to
// Studio to be looked at while they recopy it by hand into real annotations (T170, A70
// Part B). It is a REFERENCE IMAGE and deliberately nothing more: not a domain.Object, not
// a layer, not an ObjectType, invisible to the bake and to every other member. The friction
// is the feature — a note cannot follow a lyric change and cannot be shared, which is the
// argument for recopying it while it still means something.
//
// Unique per (OwnerUserID, SongID, PageInSong). The key is the page INDEX, not RasterHash,
// on purpose: the musician thinks "page 2 of this song", so two sends after a reflow must
// collide and ask rather than quietly accumulate two notes for one page.
type RehearsalNote struct {
	ID          string `json:"id"`
	BandID      string `json:"bandId"`
	SongID      string `json:"songId"`
	OwnerUserID string `json:"ownerUserId"` // the sender; the ONLY reader (§3.3)
	PageInSong  int    `json:"pageInSong"`  // 0-based, in the bake it was drawn on
	RasterHash  string `json:"rasterHash"`  // that page's raster hash in that bake
	ConcertID   string `json:"concertId"`
	ConcertRev  uint64 `json:"concertRev"`
	TakenAs     string `json:"takenAs"` // the Stage identity (roster member id) — label only
	BlobHash    string `json:"blobHash"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	// CapturedAt is when the note was DRAWN. It is the zero time whenever the tablet could not
	// say: A70's NoteEntry.updatedAt is SystemClock.elapsedRealtime(), a boot-relative counter,
	// so there is no wall clock to send until the mobile slice supplies one. Readers must show
	// UploadedAt (and say so) rather than render a zero or a boot counter as a date.
	CapturedAt time.Time `json:"capturedAt,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
}

// Setlist is a band-scoped, ordered program of songs for an event. Items hold the
// ordering and per-performance overrides; the songs themselves live independently.
type Setlist struct {
	ID        string    `json:"id"`
	BandID    string    `json:"bandId"`
	Name      string    `json:"name"`
	EventDate string    `json:"eventDate,omitempty"` // optional ISO yyyy-mm-dd
	Venue     string    `json:"venue,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"createdAt"`

	// LiveUntil is the rehearsal "live mode" deadline (P201, I11): while it is set
	// AND in the future, annotation commits to this setlist's songs auto-bake it
	// (stage 1b). It is a self-expiring flag — an admin turns it on for a bounded
	// window (LiveModeWindow) so a forgotten live mode can never survive to the gig;
	// liveness is computed at read time (SetlistLive), so no background sweeper is
	// needed. Zero = off. Persists like any Setlist field.
	LiveUntil time.Time `json:"liveUntil,omitempty"`

	// LiveBy is the id of the admin who enabled live mode — the actor the autobaker
	// (stage 1b) bakes AS, so an auto-bake is attributed to whoever started rehearsal
	// (and is a valid member/admin for the bake's authorization). Cleared with LiveUntil.
	LiveBy string `json:"-"`

	// Archived (T200) moves a past concert out of the tablet offer (A91) and into
	// Studio's collapsed "Archives" section — reversible, nothing deleted: the setlist,
	// its bakes and its notes all stay, and it can still be opened, edited, exported and
	// baked in Studio. Archiving also turns live mode OFF. Additive + omitempty, so
	// existing data reads as not archived; the manifest KEEPS archived concerts (flagged)
	// so a tablet can tell "archived" from "gone". ArchivedAt is a local audit stamp (not
	// carried in a .tband — only the flag is).
	Archived   bool      `json:"archived,omitempty"`
	ArchivedAt time.Time `json:"archivedAt,omitempty"`

	// Patch (T203, RESERVED in stage 1) is this concert's console channel list — per-setlist because the
	// console changes with the venue. Additive; the patch editor + sound sheet come in a later stage.
	Patch []ChannelPatch `json:"patch,omitempty"`

	// AbsentMusicianIDs (T210) are the musicians not at THIS concert ("Not at this concert"): the concert-scope
	// counterpart to Musician.Hidden. They drop from this setlist's sound sheet, CSV, PDF and auto-number only,
	// for every member — nothing is deleted, so clearing the list restores them. Admin-only to change, and NOT
	// copied when a concert is duplicated or a patch is copied (a new date is a new attendance). An id that is no
	// longer a musician is ignored by the projection and dropped on the next write.
	AbsentMusicianIDs []string `json:"absentMusicians,omitempty"`
}

// LiveModeWindow is how long a setlist stays in rehearsal live mode after an admin
// enables it (P201/I11 — bounded so a forgotten live mode auto-expires before the gig).
const LiveModeWindow = 3 * time.Hour

// SetlistLive reports whether a setlist is in live mode AS OF now — set and not yet
// expired. The single source of truth for both the API response and the autobaker.
func SetlistLive(sl Setlist, now time.Time) bool {
	return !sl.LiveUntil.IsZero() && now.Before(sl.LiveUntil)
}

// SetlistItem places a song at a position within a setlist, with optional per-item
// overrides (a different key/tempo for this performance) and notes.
type SetlistItem struct {
	ID            string `json:"id"`
	SetlistID     string `json:"setlistId"`
	SongID        string `json:"songId"`
	Position      int    `json:"position"`
	KeyOverride   string `json:"keyOverride,omitempty"`
	TempoOverride int    `json:"tempoOverride,omitempty"`
	Notes         string `json:"notes,omitempty"`

	// OnCall marks a "bench" item (T23): baked into the concert and jumpable on
	// Stage, but outside the running order — it sorts after the main order and is
	// excluded from the main numbering. A mirror-layer field like Notes: there is no
	// proto setlist-item message (SetlistPin ≠ SetlistItem, a deliberate I1
	// divergence deferred to P203); it reaches the wire only via the bundle's
	// BakedSong.on_call. Absent = false = a normal main-order item.
	OnCall bool `json:"onCall,omitempty"`

	// TransposeChords (T60 surface 2): when true AND this item carries a parseable
	// KeyOverride AND the song has a parseable key and a generated text chart, the
	// baker burns the chart transposed from the song key to the override key — band-
	// wide, everyone sees it (VLL: "at bake time we save the transposed one"). Like
	// OnCall, a mirror-layer field with no proto setlist-item message; it reaches the
	// wire only as transposed BakedSong chart pages. Absent = false = bake as stored.
	TransposeChords bool `json:"transposeChords,omitempty"`

	// Kind (T153) is what this entry IS: a song, or an intermission (a break in the
	// running order). ABSENT ⇒ SONG — every entry written before T153 is a song, and
	// that default is what makes the field additive (the T143 band_id lesson). Read it
	// through IsIntermission, never by comparing strings at the call site.
	//
	// An intermission has NO SongID. That is the whole risk of this feature: an empty
	// string is a valid string, so a reader that never questioned SongID gets a
	// plausible wrong answer instead of an error (T140's shape). Every consumer was
	// enumerated before this field was added — see the T153 gate note.
	Kind string `json:"kind,omitempty"`

	// Label (T153) is the words shown on an intermission's page and in the running
	// order — CONTENT, chosen by the band, not a hardcoded string. Empty is allowed;
	// the presenter supplies its own default rather than the domain inventing one.
	// Meaningless on a song entry.
	Label string `json:"label,omitempty"`
}

// T153 — the values of SetlistItem.Kind. The zero value ("") is a SONG, deliberately:
// it is what every pre-T153 entry carries, so the field is additive.
const (
	SetlistKindSong         = "song"
	SetlistKindIntermission = "intermission"
)

// IsIntermission reports whether this entry is a break rather than a song. The ONE
// place the kind is interpreted — call sites must not compare the string themselves,
// so that "absent means song" is stated once and cannot drift.
func (i SetlistItem) IsIntermission() bool { return i.Kind == SetlistKindIntermission }

// Repo is the swappable persistence contract for the relational domain. It mirrors
// the annotation store's "interface + multiple backends" pattern but is a plain
// CRUD store — no history, no LWW. Implementations must be safe for concurrent use.
type Repo interface {
	// Users.
	CreateUser(u User) error
	GetUser(id string) (User, error)
	GetUserByUsername(username string) (User, error)
	GetUserByEmail(email string) (User, error)
	// ListUsers returns every account, in no order.
	ListUsers() ([]User, error)
	UpdateUser(u User) error

	// Sessions.
	CreateSession(s Session) error
	GetSession(token string) (Session, error)
	DeleteSession(token string) error
	// SessionsForUser lists userID's sessions, in no order, each with its Token (the hash) filled in.
	SessionsForUser(userID string) ([]Session, error)
	// UpdateSession replaces a session that still exists. ErrNotFound otherwise: it must never bring back
	// one that was just disconnected.
	UpdateSession(s Session) error
	// DeleteSessionsForUser invalidates every session belonging to userID (used
	// when a password reset is consumed). Deleting zero sessions is not an error.
	DeleteSessionsForUser(userID, keepToken string) error

	// Password resets (T21) — keyed by the token's SHA-256 hash, never the token.
	CreatePasswordReset(pr PasswordReset) error
	GetPasswordReset(tokenHash string) (PasswordReset, error)
	DeletePasswordReset(tokenHash string) error

	// Chart sources (T19) — the editable text a generated chart file was rendered
	// from, keyed by that file's id. GetChartSource returns ErrNotFound when none.
	SetChartSource(fileID, source string) error
	GetChartSource(fileID string) (string, error)
	DeleteChartSource(fileID string) error

	// Chart line identity (T194) — the stable line ids of a generated chart's source, keyed by the same
	// file id, stored beside the source. GetChartLineIdentity returns ErrNotFound when none (a chart that
	// predates T194: Service backfills it on first use). Only Service writes it, and it keeps the two in
	// step; a record whose SourceHash does not match the source is re-derived, never trusted.
	SetChartLineIdentity(fileID string, li ChartLineIdentity) error
	GetChartLineIdentity(fileID string) (ChartLineIdentity, error)
	DeleteChartLineIdentity(fileID string) error

	// Bands + memberships.
	CreateBand(b Band) error
	GetBand(id string) (Band, error)
	UpdateBand(b Band) error
	DeleteBand(id string) error
	BandsForUser(userID string) ([]Band, error)
	AddMembership(m Membership) error
	GetMembership(bandID, userID string) (Membership, error)
	UpdateMembership(m Membership) error
	DeleteMembership(bandID, userID string) error
	MembersOfBand(bandID string) ([]Membership, error)

	// Invites.
	CreateInvite(i Invite) error
	GetInvite(id string) (Invite, error)
	UpdateInvite(i Invite) error
	DeleteInvite(id string) error
	InvitesForBand(bandID string) ([]Invite, error)
	// PendingInvitesForIdentifiers returns pending invites whose (kind,identifier)
	// matches any of the supplied pairs (the invitee's own username/email/uuid).
	PendingInvitesForIdentifiers(pairs []IdentifierMatch) ([]Invite, error)

	// Invite links (tokenized join links).
	CreateInviteLink(l InviteLink) error
	GetInviteLink(id string) (InviteLink, error)
	GetInviteLinkByToken(token string) (InviteLink, error)
	UpdateInviteLink(l InviteLink) error
	InviteLinksForBand(bandID string) ([]InviteLink, error)

	// Songs.
	CreateSong(s Song) error
	GetSong(id string) (Song, error)
	UpdateSong(s Song) error
	DeleteSong(id string) error
	SongsOfBand(bandID string) ([]Song, error)

	// RenameTag / DeleteTag apply a band-wide tag edit to every affected song under ONE lock and ONE
	// flush (T182 ⟨D5⟩): all or nothing, never a per-song loop. The affected songs are computed from the
	// store here, not from any client-supplied list. RenameTag replaces the exact spelling `from` with
	// `to` and dedups within a song if `to` is already present, preserving position. Both return the
	// number of songs changed (0 if none carried the spelling, and then nothing is written).
	RenameTag(bandID, from, to string) (int, error)
	DeleteTag(bandID, tag string) (int, error)

	// Song files (metadata only; bytes live in a blob.Store).
	CreateSongFile(f SongFile) error
	GetSongFile(id string) (SongFile, error)
	UpdateSongFile(f SongFile) error
	DeleteSongFile(id string) error
	FilesOfSong(songID string) ([]SongFile, error)
	// FilesWithBlob returns every SongFile pointing at blobHash (used to decide
	// whether a blob is still referenced before dereferencing it on delete).
	FilesWithBlob(blobHash string) ([]SongFile, error)
	// AllSongFiles returns every SongFile record across all bands/songs (no order
	// guarantee). Operator scan for T69's blob-repair pass.
	AllSongFiles() ([]SongFile, error)

	// Per-member, per-song file selections (personal, not shared).
	// GetFileSelection returns the caller's saved selection; ErrNotFound if the
	// member never customized this song (the service then falls back to default).
	GetFileSelection(userID, songID string) (FileSelection, error)
	// SetFileSelection stores (creates or replaces) a member's selection.
	SetFileSelection(sel FileSelection) error
	// DeleteFileSelection clears a member's customization (reverts to default).
	// Idempotent: clearing an unset selection is not an error.
	DeleteFileSelection(userID, songID string) error

	// Per-member, per-song personal cues (T50; personal, not shared).
	// GetSongCues returns the caller's saved cues; ErrNotFound if the member never
	// set cues on this song (the service then reports an empty list).
	GetSongCues(userID, songID string) (SongCues, error)
	// SetSongCues stores (creates or replaces) a member's cue list.
	SetSongCues(sc SongCues) error
	// DeleteSongCues clears a member's cues. Idempotent.
	DeleteSongCues(userID, songID string) error

	// Per-owner, per-song, per-page rehearsal notes (T170; personal, never shared).
	// The unique key is (OwnerUserID, SongID, PageInSong); CreateOrReplace is the only
	// writer, so the conflict decision lives in the service and not in three backends.
	CreateOrReplaceRehearsalNote(n RehearsalNote) error
	// GetRehearsalNote returns one note; ErrNotFound when that owner has none on that page.
	GetRehearsalNote(ownerUserID, songID string, pageInSong int) (RehearsalNote, error)
	// ListRehearsalNotes returns one owner's notes for one song, ordered by PageInSong.
	ListRehearsalNotes(ownerUserID, songID string) ([]RehearsalNote, error)
	// DeleteRehearsalNote removes one note. Idempotent: deleting an absent note is not an error.
	DeleteRehearsalNote(ownerUserID, songID string, pageInSong int) error
	// CountRehearsalNotesByBand returns, for ONE owner, how many notes they have per song across a
	// whole band — the T173 ⟨D3⟩ aggregate, so the song list costs one call and not one per song.
	// Songs with no notes are absent rather than present with a zero.
	CountRehearsalNotesByBand(ownerUserID, bandID string) (map[string]int, error)
	// CountRehearsalNotesByBlob counts notes (across all owners) still pointing at blobHash.
	// Content-addressing means two members sending the same PNG share one blob, so the bytes
	// may only be dropped when this reaches zero — AND no SongFile references them either.
	CountRehearsalNotesByBlob(blobHash string) (int, error)

	// Setlists + items.
	CreateSetlist(sl Setlist) error
	GetSetlist(id string) (Setlist, error)
	UpdateSetlist(sl Setlist) error
	DeleteSetlist(id string) error
	SetlistsOfBand(bandID string) ([]Setlist, error)
	CreateSetlistItem(it SetlistItem) error
	GetSetlistItem(id string) (SetlistItem, error)
	UpdateSetlistItem(it SetlistItem) error
	DeleteSetlistItem(id string) error
	ItemsOfSetlist(setlistID string) ([]SetlistItem, error)
}

// IdentifierMatch is one (kind, identifier) pair used to resolve an invite to a
// user without making users discoverable.
type IdentifierMatch struct {
	Kind       IdentifierKind
	Identifier string
}
