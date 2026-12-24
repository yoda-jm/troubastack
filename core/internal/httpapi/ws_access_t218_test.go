package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// T218: an editor left open must follow what became of its member. Each case edits once before, so the socket works.
func TestOpenSocketFollowsTheMembership(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(t *testing.T, band, song string, alice, carol *client)
		closed bool // else the next edit is refused and the socket stays
	}{
		"removed": {func(t *testing.T, band, _ string, alice, carol *client) {
			resp, _ := alice.do(http.MethodDelete, "/api/bands/"+band+"/members/"+carol.meID(), nil)
			mustStatus(t, resp, http.StatusNoContent)
		}, true},
		"left": {func(t *testing.T, band, _ string, _, carol *client) {
			resp, _ := carol.do(http.MethodPost, "/api/bands/"+band+"/leave", nil)
			mustStatus(t, resp, http.StatusNoContent)
		}, true},
		"song deleted": {func(t *testing.T, band, song string, alice, _ *client) {
			resp, _ := alice.do(http.MethodDelete, "/api/bands/"+band+"/songs/"+song, nil)
			mustStatus(t, resp, http.StatusNoContent)
		}, true},
		"no longer conductor": {func(t *testing.T, band, _ string, alice, carol *client) {
			setRole(t, alice, band, carol.meID(), "member")
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			band, song, alice, carol, _ := conductorBand(t)
			ws, _, err := carol.dialWS(band, song)
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			expectSnapshot(t, ws)
			edit := func(uuid string) {
				sendMut(t, ws, wsMutation{Kind: "create", UUID: uuid, Object: objOn(uuid, "L-cond")})
			}
			edit("before")
			if m := readMsg(t, ws); m.Type != "echo" {
				t.Fatalf("before: %+v", m)
			}
			tc.change(t, band, song, alice, carol)
			edit("after")
			if !tc.closed {
				if m := readMsg(t, ws); m.Type != "reject" || m.Reason != "forbidden" {
					t.Fatalf("after: %+v", m)
				}
				return
			}
			_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
			_, data, err := ws.ReadMessage()
			if err == nil {
				t.Fatalf("the edit was answered: %s", data)
			}
			if _, isClose := err.(*websocket.CloseError); !isClose {
				t.Fatalf("not closed: %v", err)
			}
		})
	}
}
