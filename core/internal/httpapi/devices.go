package httpapi

import (
	"log"
	"net/http"

	"troubastack/core/internal/app"
)

// Logged-in devices (T214): the caller's own sessions. Policy lives in app/devices.go.

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// noteDevice keeps the name and last use of the session behind token. It never fails the request it rides on.
func (a *WebAPI) noteDevice(r *http.Request, token string) {
	if err := a.svc.NoteSessionUse(token, r.UserAgent()); err != nil {
		log.Printf("troubacore: a session's last use was not saved: %v", err)
	}
}

func (a *WebAPI) listDevices(w http.ResponseWriter, r *http.Request, u app.User) {
	devices, err := a.svc.Devices(u.ID, sessionToken(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (a *WebAPI) disconnectDevice(w http.ResponseWriter, r *http.Request, u app.User) {
	if err := a.svc.DisconnectDevice(u.ID, r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *WebAPI) disconnectOtherDevices(w http.ResponseWriter, r *http.Request, u app.User) {
	if err := a.svc.DisconnectOtherDevices(u.ID, sessionToken(r)); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
