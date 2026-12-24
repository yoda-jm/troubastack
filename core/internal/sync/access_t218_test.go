package sync

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"troubastack/core/internal/domain"
)

// emptyEngine serves the join snapshot; any other call panics.
type emptyEngine struct{ Engine }

func (emptyEngine) Head(string) (domain.Snapshot, error) { return domain.Snapshot{}, nil }

// revocable is an Auth whose two answers can turn to a refusal.
type revocable struct{ session, membership atomic.Bool }

func (a *revocable) UserForToken(string) (string, error) {
	if a.session.Load() {
		return "", errors.New("logged out")
	}
	return "ann", nil
}

func (a *revocable) SongForMember(_, _, songID string) (string, string, error) {
	if a.membership.Load() {
		return "", "", errors.New("not a member")
	}
	return songID, "member", nil
}

// A socket that only reads sends nothing to check: the ping is what closes it.
func TestReadOnlySocketIsClosedAtThePing(t *testing.T) {
	for name, revoke := range map[string]func(*revocable){
		"session ended":     func(a *revocable) { a.session.Store(true) },
		"no longer in band": func(a *revocable) { a.membership.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			auth := &revocable{}
			hub := NewHub(emptyEngine{}, auth)
			hub.pingEvery = 20 * time.Millisecond
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hub.Serve(w, r, "tok", "band", "song") }))
			defer srv.Close()
			ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			var pings atomic.Int32
			answer := ws.PingHandler()
			ws.SetPingHandler(func(s string) error {
				if pings.Add(1) == 3 { // it has stayed open until here
					revoke(auth)
				}
				return answer(s)
			})
			_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
			for {
				if _, _, err = ws.ReadMessage(); err != nil {
					break
				}
			}
			if _, isClose := err.(*websocket.CloseError); !isClose || pings.Load() < 3 {
				t.Fatalf("after %d pings: %v, want closed by the server", pings.Load(), err)
			}
		})
	}
}
