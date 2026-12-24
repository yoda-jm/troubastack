package sync

import (
	"sync"
	"time"

	"troubastack/core/internal/domain"
)

// Auth is the membership/session gate the Hub consults before admitting a
// WebSocket. It mirrors EXACTLY the checks the annotation REST routes already use,
// just expressed as a narrow interface so the hub does not import the relational
// app/httpapi layers (boundary, doc.go). httpapi adapts app.Service to it.
//
//   - UserForToken resolves the session-cookie token to the authoritative user id
//     (the authorId of every mutation that connection sends). Empty/invalid → error.
//   - SongForMember enforces that user is a member of the band AND that the song
//     belongs to that band, returning the engine songID (the relational Song.ID) AND
//     the caller's band role ("admin"|"conductor"|"member"). A non-member or a
//     song/band mismatch returns an error → the upgrade is rejected. The role is
//     passed in as plain data so the sync package keeps its import boundary (it never
//     imports httpapi/app); the hub consults it for zone/admin write-access.
type Auth interface {
	UserForToken(token string) (userID string, err error)
	SongForMember(userID, bandID, songID string) (songID2, role string, err error)
}

// Engine is the apply authority the Hub drives (internal/engine satisfies it).
// The SAME instance backs the REST `GET …/annotations` read, so HEAD is consistent
// across the realtime and request/response surfaces.
type Engine interface {
	// Apply serializes one mutation per song, resolves LWW, assigns a seq, and
	// folds it into HEAD. It returns the ACCEPTED mutation (with server seq) or a
	// typed error (tombstoned target / stale version).
	Apply(songID string, m domain.Mutation) (domain.Mutation, error)
	// Head returns the materialized HEAD for the snapshot sent on join.
	Head(songID string) (domain.Snapshot, error)
	// Layer resolves a layer by id in the current HEAD (and whether it exists). The
	// hub uses it to find a `create` mutation's TARGET layer for the write-access gate.
	Layer(songID, layerID string) (domain.Layer, bool)
	// ObjectLayer resolves the layer of an existing object (by uuid) in the current
	// HEAD. layerFound reports whether the object's layer is materialized; objExists
	// reports whether the object is in HEAD at all. The hub uses it to find an
	// edit/move/delete's TARGET layer for the gate and to tell unknown-object (stale)
	// from known-object-with-unmaterialized-layer (ungated).
	ObjectLayer(songID, uuid string) (layer domain.Layer, layerFound, objExists bool)
}

// ChartAnchorer is the hub's seam to anchoring stage 2 (T195): the SERVER decides every mark's link to its
// chart line, and the hub never trusts a client-sent one (P26). It is a NARROW seam: the hub deliberately
// holds no app.Service or chartpdf dependency, so the implementation (an adapter in httpapi over the
// service + renderer) resolves the layer's chart and does the work. Every method must be best-effort —
// return a sensible object on any failure, never panic.
type ChartAnchorer interface {
	// AnchorMark links a mark being CREATED from where it is drawn (P2–P5). The hub has already dropped
	// any link, anchor and render hash the client sent.
	AnchorMark(songID string, o domain.Object) domain.Object
	// RelinkMark is a MOVE, RESIZE or RESTORE (P23, P24, P27): moved is the client's object (its new
	// points; its PointsRenderHash is the render the client was looking at), stored is HEAD's copy. It
	// returns what to store: re-linked from the new position, or, against a stale view, the stored link
	// shifted by the move.
	RelinkMark(songID string, moved, stored domain.Object) domain.Object
	// RebaseMark is a SETSTYLE, SETTEXT or REORDER (P25, P26): only the client's non-geometric fields are
	// taken; the stored link is kept and the mark does not move.
	RebaseMark(songID string, edited, stored domain.Object) domain.Object
	// ServeSnapshot projects every linked mark of a snapshot onto its chart's current render, exactly as
	// the REST read does, for the join snapshot (P33).
	ServeSnapshot(songID string, snap domain.Snapshot) domain.Snapshot
	// ServeEcho returns o (as stored by an accepted mutation) with its serve-time link view set (T196:
	// link.at / link.text on the echo, so Studio's dot follows a move live). It changes nothing else.
	ServeEcho(songID string, o domain.Object) domain.Object
}

// Hub fans realtime annotation traffic across clients and drives ONE apply engine
// per song. Rooms are keyed by the engine songID (the relational Song.ID).
//
// Design:
//   - rooms: one *room per active song, created lazily on first join, dropped when
//     its last connection leaves.
//   - per connection: a read pump (decode inbound client frames → apply) and a
//     write pump (drain a per-connection send channel → socket). The two-pump split
//     is the gorilla idiom: exactly one goroutine writes a socket, one reads it.
//   - per-song serialization: the engine is the single writer (its own per-song
//     mutex). The hub additionally guards each room's connection set with a mutex so
//     register/unregister/broadcast never races the pumps.
//
// The hub holds NO UI logic: it accepts mutations and broadcasts echoes (I6).
type Hub struct {
	eng  Engine
	auth Auth

	// onCommit, if set, is called with a songID after every ACCEPTED realtime apply
	// (P201 autobake trigger). Set once at wiring time via SetOnCommit before serving;
	// nil in tests/deployments without an autobaker. Must be cheap + non-blocking.
	onCommit func(songID string)

	// anchorer, if set, decides marks' chart links (T195; via SetAnchorer, at wiring time). nil in tests /
	// deployments without it: a create or move stores no link, and a restyle keeps the stored one.
	anchorer ChartAnchorer

	// pingEvery is pingPeriod, shorter in tests.
	pingEvery time.Duration

	mu         sync.Mutex
	rooms      map[string]*room  // keyed by engine songID
	applyLocks map[string]*muRef // per-song apply serialization (read-version → Apply)
}

// SetOnCommit registers the post-apply commit hook (P201). Call before Serve; it is
// read without a lock on the apply path, so it must be set during single-threaded wiring.
func (h *Hub) SetOnCommit(fn func(songID string)) { h.onCommit = fn }

// SetAnchorer registers the T145 create-time anchorer (nil = no anchoring). Call before Serve; read
// without a lock on the apply path, so set it during single-threaded wiring.
func (h *Hub) SetAnchorer(a ChartAnchorer) { h.anchorer = a }

// muRef is a per-song mutex guarding the hub's read-HEAD-then-Apply window so the
// server-assigned object version is monotonic under concurrent senders.
type muRef struct{ m sync.Mutex }

func (r *muRef) Lock()   { r.m.Lock() }
func (r *muRef) Unlock() { r.m.Unlock() }

// NewHub builds a Hub over the shared apply engine and the membership/session gate.
func NewHub(eng Engine, auth Auth) *Hub {
	return &Hub{eng: eng, auth: auth, pingEvery: pingPeriod, rooms: map[string]*room{}, applyLocks: map[string]*muRef{}}
}

// New returns a Hub with nil dependencies (kept for callers that wire later). Prefer
// NewHub. A nil-dependency Hub cannot serve connections.
func New() *Hub {
	return &Hub{pingEvery: pingPeriod, rooms: map[string]*room{}, applyLocks: map[string]*muRef{}}
}

// room is one song's live membership: the set of connected clients. Its mutex guards
// the conns set; the engine (not this mutex) serializes the actual applies.
type room struct {
	songID string
	mu     sync.Mutex
	conns  map[*conn]struct{}
}

// register adds a connection to a song's room, creating the room on first join.
func (h *Hub) register(c *conn) {
	h.mu.Lock()
	r := h.rooms[c.songID]
	if r == nil {
		r = &room{songID: c.songID, conns: map[*conn]struct{}{}}
		h.rooms[c.songID] = r
	}
	h.mu.Unlock()

	r.mu.Lock()
	r.conns[c] = struct{}{}
	r.mu.Unlock()
	c.room = r
}

// unregister removes a connection and garbage-collects an empty room.
func (h *Hub) unregister(c *conn) {
	r := c.room
	if r == nil {
		// A conn that never joined a room still has a live send channel + write pump; close it so the
		// pump exits and nothing leaks (T106). In practice readPump only runs post-register, but this
		// path must not be the one place the channel is left open.
		c.closeSend()
		return
	}
	r.mu.Lock()
	delete(r.conns, c)
	// Close the send channel HERE, under r.mu, right after removing c from the room (T106). broadcast
	// holds r.mu whenever it sends to a conn, so serialising the close with r.mu makes it structurally
	// impossible for broadcast to be mid-send to c while the channel closes — the send-on-closed panic
	// (broadcast's `c.send <- frame` has no recover) is retired, not merely ordered-around in readPump.
	c.closeSend()
	empty := len(r.conns) == 0
	r.mu.Unlock()

	if empty {
		h.mu.Lock()
		// Re-check under the hub lock: a late joiner may have repopulated it.
		if cur := h.rooms[r.songID]; cur == r {
			cur.mu.Lock()
			if len(cur.conns) == 0 {
				delete(h.rooms, r.songID)
			}
			cur.mu.Unlock()
		}
		h.mu.Unlock()
	}
}

// broadcast sends frame to every connection in the room (incl. the sender, I6).
// A connection whose send buffer is full is dropped (slow consumer): its send
// channel is closed, which ends its write pump and tears the connection down.
func (r *room) broadcast(frame []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.conns {
		select {
		case c.send <- frame:
		default:
			// Slow consumer: drop it from the room, then close its send channel (ends its write pump) —
			// both under r.mu, the same discipline as unregister, so a close never races a send. closeSend
			// is the exactly-once guard shared with unregister's teardown (T106).
			delete(r.conns, c)
			c.closeSend()
		}
	}
}
