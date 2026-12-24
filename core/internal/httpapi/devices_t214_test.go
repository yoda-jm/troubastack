package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"troubastack/core/internal/app/memrepo"
)

type deviceRow struct {
	ID      string `json:"id"`
	Device  string `json:"device"`
	Current bool   `json:"current"`
}

func (c *client) devices() []deviceRow {
	c.t.Helper()
	resp, body := c.do(http.MethodGet, "/api/me/devices", nil)
	mustStatus(c.t, resp, http.StatusOK)
	var rows []deviceRow
	unmarshalField(c.t, body, "devices", &rows)
	return rows
}

func TestDevicesOverHTTP(t *testing.T) {
	ann := newClient(t, memrepo.New())
	for _, m := range [][2]string{{http.MethodGet, ""}, {http.MethodDelete, ""}, {http.MethodDelete, "/x"}} {
		resp, _ := ann.do(m[0], "/api/me/devices"+m[1], nil)
		mustStatus(t, resp, http.StatusUnauthorized)
	}
	ann.registerLogin("ann", "pw")
	other, third := ann.sharingClient(), ann.sharingClient()
	for _, c := range []*client{other, third} {
		resp, _ := c.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "ann", "password": "pw"})
		mustStatus(t, resp, http.StatusOK)
	}
	rows := ann.devices()
	if len(rows) != 3 || !rows[0].Current || rows[0].Device != "Go-http-client" || rows[1].Device != "Go-http-client" {
		t.Fatalf("devices = %+v", rows)
	}
	var otherID string
	for _, r := range other.devices() {
		if r.Current {
			otherID = r.ID
		}
	}
	resp, _ := ann.do(http.MethodDelete, "/api/me/devices/"+otherID, nil)
	mustStatus(t, resp, http.StatusNoContent)
	resp, _ = ann.do(http.MethodDelete, "/api/me/devices/"+otherID, nil)
	mustStatus(t, resp, http.StatusNotFound)
	resp, _ = other.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusUnauthorized)
	resp, _ = third.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)

	resp, _ = ann.do(http.MethodDelete, "/api/me/devices", nil)
	mustStatus(t, resp, http.StatusNoContent)
	resp, _ = third.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusUnauthorized)
	if rows := ann.devices(); len(rows) != 1 || !rows[0].Current {
		t.Fatalf("devices = %+v", rows)
	}
}

// An editor left open on a disconnected device must not go on writing.
func TestDisconnectedDeviceCannotEditThroughAnOpenSocket(t *testing.T) {
	ann := newClient(t, memrepo.New())
	bandID, songID := ann.makeBandSong("ann")
	lost := ann.sharingClient()
	resp, _ := lost.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "ann", "password": "pw-ann"})
	mustStatus(t, resp, http.StatusOK)
	ws, _, err := lost.dialWS(bandID, songID)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	expectSnapshot(t, ws)
	sendMut(t, ws, wsMutation{Kind: "create", UUID: "before", Object: sampleObject("before")})
	if m := readMsg(t, ws); m.Type != "echo" {
		t.Fatalf("before: %+v", m)
	}
	resp, _ = ann.do(http.MethodDelete, "/api/me/devices", nil)
	mustStatus(t, resp, http.StatusNoContent)
	sendMut(t, ws, wsMutation{Kind: "create", UUID: "after", Object: sampleObject("after")})
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, data, err := ws.ReadMessage(); err == nil {
		t.Fatalf("the edit was answered: %s", data)
	}
	mine, _, err := ann.dialWS(bandID, songID)
	if err != nil {
		t.Fatal(err)
	}
	defer mine.Close()
	snap := expectSnapshot(t, mine)
	if len(snap.Objects) != 1 || snap.Objects[0].UUID != "before" {
		t.Fatalf("saved = %+v, want only the first edit", snap.Objects)
	}
}
