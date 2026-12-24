package httpapi

import (
	"fmt"
	"mime"
	"net/http"

	"troubastack/core/internal/app"
)

// Email login (T213). Policy — who may log in, limits, expiry — lives in app/emaillogin.go. When the
// feature is off the Service answers ErrNotFound, so every route here is a 404 except authMethods.

// authMethods (public) tells a client which ways of logging in to offer. A client that gets a 404 here is
// talking to a server from before T213: password only.
func (a *WebAPI) authMethods(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"password": !a.svc.PasswordsOff(), "email": a.svc.EmailLoginEnabled()})
}

// meBody is the caller's own account, as every login and /api/me answer it. emailVerified and hasPassword appear only
// when the server offers email login (hasPassword also when it takes no password), so an instance without it answers
// exactly as before.
func (a *WebAPI) meBody(u app.User) map[string]any {
	body := map[string]any{"user": u.Public()}
	if a.svc.EmailLoginEnabled() {
		body["emailVerified"] = u.EmailVerified()
	}
	if a.svc.EmailLoginEnabled() || a.svc.PasswordsOff() { // no password to change: T215, T216
		body["hasPassword"] = u.PasswordHash != "" && !a.svc.PasswordsOff()
	}
	return body
}

func (a *WebAPI) requestEmailLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Next  string `json:"next"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := a.svc.RequestEmailLogin(in.Email, in.Next)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeRequestID(w, id)
}

// registerByEmail (T215) asks for an account without a password. Nothing is created before its code comes back
// to verifyEmailLogin.
func (a *WebAPI) registerByEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		Next        string `json:"next"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := a.svc.RequestEmailRegister(in.Username, in.DisplayName, in.Email, in.Next)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeRequestID(w, id)
}

func (a *WebAPI) verifyEmailLogin(w http.ResponseWriter, r *http.Request) {
	if !a.requireJSON(w, r) {
		return
	}
	in, ok := decodeEmailCode(w, r)
	if !ok {
		return
	}
	a.finishEmailLogin(w, r)(a.svc.LoginWithEmailCode(in.RequestID, in.Code))
}

// previewEmailLink names the account a login link opens. It never consumes the link: mail scanners GET it.
func (a *WebAPI) previewEmailLink(w http.ResponseWriter, r *http.Request) {
	u, err := a.svc.EmailLinkTarget(r.PathValue("token"))
	if err != nil {
		writeErr(w, err)
		return
	}
	// Name and handle only: the visitor has not logged in yet.
	writeJSON(w, http.StatusOK, map[string]any{"username": u.Username, "displayName": u.DisplayName})
}

func (a *WebAPI) useEmailLink(w http.ResponseWriter, r *http.Request) {
	if !a.requireJSON(w, r) {
		return
	}
	a.finishEmailLogin(w, r)(a.svc.LoginWithEmailLink(r.PathValue("token")))
}

// requireJSON guards the two calls that open a session without a password. Another site's form can post here
// but cannot send this content type, so it cannot log a visitor in to an account of its choosing.
func (a *WebAPI) requireJSON(w http.ResponseWriter, r *http.Request) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct == "application/json" {
		return true
	}
	writeErr(w, fmt.Errorf("%w: send application/json", app.ErrUnsupportedMedia))
	return false
}

func (a *WebAPI) finishEmailLogin(w http.ResponseWriter, r *http.Request) func(app.User, string, string, error) {
	return func(u app.User, token, next string, err error) {
		if err != nil {
			writeErr(w, err)
			return
		}
		a.setSession(w, r, token)
		body := a.meBody(u)
		body["next"] = next
		writeJSON(w, http.StatusOK, body)
	}
}

func (a *WebAPI) requestEmailConfirm(w http.ResponseWriter, r *http.Request, u app.User) {
	var in struct {
		Email string `json:"email"` // T215: a new address to confirm before it replaces the present one
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := a.svc.RequestEmailConfirm(u.ID, in.Email)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeRequestID(w, id)
}

func (a *WebAPI) confirmEmail(w http.ResponseWriter, r *http.Request, u app.User) {
	in, ok := decodeEmailCode(w, r)
	if !ok {
		return
	}
	updated, err := a.svc.ConfirmEmail(u.ID, in.RequestID, in.Code)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.meBody(updated))
}

type emailCode struct {
	RequestID string `json:"requestId"`
	Code      string `json:"code"`
}

func decodeEmailCode(w http.ResponseWriter, r *http.Request) (emailCode, bool) {
	var in emailCode
	ok := decode(w, r, &in)
	return in, ok
}

func writeRequestID(w http.ResponseWriter, id string) {
	writeJSON(w, http.StatusAccepted, map[string]any{"requestId": id, "expiresInSeconds": int(app.EmailRequestTTL.Seconds())})
}
