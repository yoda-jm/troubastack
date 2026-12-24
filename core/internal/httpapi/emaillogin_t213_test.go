package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/memrepo"
	"troubastack/core/internal/engine"
	"troubastack/core/internal/httpapi"
	"troubastack/core/internal/store"
	"troubastack/core/internal/store/memstore"
)

type mailBox chan [2]string // code, link path

func (m mailBox) SendLogin(_, _, code, link string) error { m <- [2]string{code, link}; return nil }
func (m mailBox) SendConfirm(_, _, code string) error     { m <- [2]string{code, ""}; return nil }
func (m mailBox) SendEmailChanged(_, _ string) error      { return nil }

func (m mailBox) SendRegister(_, code string) error { m <- [2]string{code, ""}; return nil }
func (m mailBox) SendAccountExists(_, _, code, link string) error {
	m <- [2]string{code, link}
	return nil
}
func (m mailBox) SendAddressInUse(_, _ string, _ bool) error { return nil }

func (m mailBox) read(t *testing.T) (string, string) {
	t.Helper()
	select {
	case v := <-m:
		return v[0], v[1]
	case <-time.After(5 * time.Second):
		t.Fatal("no email")
		return "", ""
	}
}

func str(t *testing.T, body map[string]json.RawMessage, key string) string {
	t.Helper()
	var s string
	unmarshalField(t, body, key, &s)
	return s
}

func TestEmailLoginOverHTTP(t *testing.T) {
	now := time.Now()
	box := make(mailBox, 10)
	svc := app.NewService(memrepo.New()).WithClock(func() time.Time { return now }).WithEmailLogin(box)
	h, err := httpapi.Router(context.Background(), svc, engine.New(memstore.New().(store.HistoryAware)), nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ann := &client{t: t, srv: srv}

	resp, body := ann.do(http.MethodGet, "/api/auth/methods", nil)
	mustStatus(t, resp, http.StatusOK)
	if string(body["email"]) != "true" || string(body["password"]) != "true" {
		t.Fatalf("methods = %v", body)
	}
	ann.registerLogin("ann", "pw")
	resp, _ = ann.do(http.MethodPost, "/api/me/email/confirm-request", nil)
	mustStatus(t, resp, http.StatusBadRequest) // no address yet
	resp, body = ann.do(http.MethodPatch, "/api/me", map[string]string{"email": "ann@example.org"})
	mustStatus(t, resp, http.StatusOK)
	if string(body["emailVerified"]) != "false" {
		t.Fatalf("after setting an address: %v", body)
	}
	resp, body = ann.do(http.MethodPost, "/api/me/email/confirm-request", nil)
	mustStatus(t, resp, http.StatusAccepted)
	id := str(t, body, "requestId")
	code, _ := box.read(t)
	resp, _ = ann.do(http.MethodPost, "/api/me/email/confirm-request", nil)
	mustStatus(t, resp, http.StatusTooManyRequests)
	resp, _ = ann.do(http.MethodPost, "/api/me/email/confirm", map[string]string{"requestId": id, "code": "x"})
	mustStatus(t, resp, http.StatusForbidden)
	resp, body = ann.do(http.MethodPost, "/api/me/email/confirm", map[string]string{"requestId": id, "code": code})
	mustStatus(t, resp, http.StatusOK)
	if string(body["emailVerified"]) != "true" {
		t.Fatalf("after confirming: %v", body)
	}

	// A new device logs in with the code.
	now = now.Add(2 * time.Minute)
	tablet := &client{t: t, srv: srv}
	resp, body = tablet.do(http.MethodPost, "/api/auth/email/request", map[string]string{"email": "ann@example.org", "next": "/invites"})
	mustStatus(t, resp, http.StatusAccepted)
	id = str(t, body, "requestId")
	code, _ = box.read(t)
	resp, _ = tablet.do(http.MethodPost, "/api/auth/email/verify", map[string]string{"requestId": id, "code": "00"})
	mustStatus(t, resp, http.StatusUnauthorized)
	resp, body = tablet.do(http.MethodPost, "/api/auth/email/verify", map[string]string{"requestId": id, "code": code})
	mustStatus(t, resp, http.StatusOK)
	if str(t, body, "next") != "/invites" {
		t.Fatalf("next = %s", body["next"])
	}
	c := resp.Cookies()
	if len(c) != 1 || c[0].Name != "trouba_session" || !c[0].HttpOnly || !c[0].Secure || c[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v", c)
	}
	resp, _ = tablet.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)

	// Another one with the link: looking does not consume it.
	now = now.Add(2 * time.Minute)
	phone := &client{t: t, srv: srv}
	resp, _ = phone.do(http.MethodPost, "/api/auth/email/request", map[string]string{"email": "ann@example.org"})
	mustStatus(t, resp, http.StatusAccepted)
	_, link := box.read(t)
	api := "/api/auth/email/link/" + link[len("/login-email/"):]
	for i := 0; i < 2; i++ {
		resp, body = phone.do(http.MethodGet, api, nil)
		mustStatus(t, resp, http.StatusOK)
	}
	if str(t, body, "username") != "ann" || body["email"] != nil || len(resp.Cookies()) != 0 {
		t.Fatalf("preview = %v", body)
	}
	// Another site's form cannot use it, nor a code: a form cannot send application/json.
	for _, path := range []string{api, "/api/auth/email/verify"} {
		for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
			resp, err := http.Post(srv.URL+path, ct, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			mustStatus(t, resp, http.StatusUnsupportedMediaType)
		}
	}
	resp, body = phone.do(http.MethodPost, api, nil)
	mustStatus(t, resp, http.StatusOK)
	if string(body["emailVerified"]) != "true" {
		t.Fatalf("login answer = %v", body)
	}
	resp, _ = phone.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)
	resp, _ = phone.do(http.MethodPost, api, nil)
	mustStatus(t, resp, http.StatusNotFound)
}

// With the option off, the API is what it was: no new field on /api/me, 404 on the new routes.
func TestEmailLoginOffOverHTTP(t *testing.T) {
	c := newClient(t, memrepo.New())
	resp, body := c.do(http.MethodGet, "/api/auth/methods", nil)
	mustStatus(t, resp, http.StatusOK)
	if string(body["email"]) != "false" {
		t.Fatalf("methods = %v", body)
	}
	c.registerLogin("ann", "pw")
	resp, body = c.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)
	if len(body) != 1 {
		t.Fatalf("/api/me grew while the option is off: %v", body)
	}
	for _, r := range [][2]string{
		{http.MethodPost, "/api/auth/email/request"}, {http.MethodPost, "/api/auth/email/verify"},
		{http.MethodGet, "/api/auth/email/link/x"}, {http.MethodPost, "/api/auth/email/link/x"},
		{http.MethodPost, "/api/me/email/confirm-request"}, {http.MethodPost, "/api/me/email/confirm"},
	} {
		resp, _ := c.do(r[0], r[1], nil)
		mustStatus(t, resp, http.StatusNotFound)
	}
}

// T215: an account without a password, over HTTP.
func TestRegisterByEmailOverHTTP(t *testing.T) {
	box := make(mailBox, 10)
	svc := app.NewService(memrepo.New()).WithEmailLogin(box)
	h, err := httpapi.Router(context.Background(), svc, engine.New(memstore.New().(store.HistoryAware)), nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ann := &client{t: t, srv: srv}
	form := map[string]string{"username": "ann", "displayName": "Ann", "email": "ann@example.org", "next": "/invites"}
	resp, body := ann.do(http.MethodPost, "/api/auth/email/register", form)
	mustStatus(t, resp, http.StatusAccepted)
	if len(ann.jar) != 0 {
		t.Fatal("logged in before the code")
	}
	code, _ := box.read(t)
	resp, body = ann.do(http.MethodPost, "/api/auth/email/verify", map[string]string{"requestId": str(t, body, "requestId"), "code": code})
	mustStatus(t, resp, http.StatusOK)
	if str(t, body, "next") != "/invites" || string(body["emailVerified"]) != "true" || string(body["hasPassword"]) != "false" {
		t.Fatalf("body = %v", body)
	}
	resp, _ = ann.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)
	resp, _ = ann.do(http.MethodPatch, "/api/me", map[string]string{"email": ""})
	mustStatus(t, resp, http.StatusBadRequest)
	resp, _ = ann.do(http.MethodPost, "/api/auth/email/register", form)
	mustStatus(t, resp, http.StatusConflict)
	resp, body = ann.do(http.MethodPost, "/api/me/email/confirm-request", map[string]string{"email": "new@example.org"})
	mustStatus(t, resp, http.StatusAccepted)
	code, _ = box.read(t)
	resp, _ = ann.do(http.MethodPost, "/api/me/email/confirm", map[string]string{"requestId": str(t, body, "requestId"), "code": code})
	mustStatus(t, resp, http.StatusOK)

	off := newClient(t, memrepo.New())
	resp, _ = off.do(http.MethodPost, "/api/auth/email/register", form)
	mustStatus(t, resp, http.StatusNotFound)
	off.registerLogin("bob", "pw")
	_, body = off.do(http.MethodGet, "/api/me", nil)
	if _, there := body["hasPassword"]; there {
		t.Fatal("hasPassword is answered with the option off")
	}
}

// T216: no password and no email either. The operator's link still opens an account.
func TestNoPasswordsOverHTTP(t *testing.T) {
	svc := app.NewService(memrepo.New())
	if _, err := svc.Register("ann", "", "pw", ""); err != nil {
		t.Fatal(err)
	}
	svc.WithoutPasswords()
	h, err := httpapi.Router(context.Background(), svc, engine.New(memstore.New().(store.HistoryAware)), nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ann := &client{t: t, srv: srv}
	_, body := ann.do(http.MethodGet, "/api/auth/methods", nil)
	if string(body["password"]) != "false" || string(body["email"]) != "false" {
		t.Fatalf("methods = %v", body)
	}
	resp, _ := ann.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "ann", "password": "pw"})
	mustStatus(t, resp, http.StatusForbidden)
	resp, _ = ann.do(http.MethodPost, "/api/auth/register", map[string]string{"username": "bob", "password": "pw"})
	mustStatus(t, resp, http.StatusForbidden)

	_, link, err := svc.IssueLoginLink("ann")
	if err != nil {
		t.Fatal(err)
	}
	// Another site's form must not be able to log a visitor in.
	plain, err := http.Post(srv.URL+"/api/auth/email/link/"+link, "text/plain", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	plain.Body.Close()
	mustStatus(t, plain, http.StatusUnsupportedMediaType)
	resp, body = ann.do(http.MethodGet, "/api/auth/email/link/"+link, nil)
	mustStatus(t, resp, http.StatusOK)
	if str(t, body, "username") != "ann" {
		t.Fatalf("target = %v", body)
	}
	resp, body = ann.do(http.MethodPost, "/api/auth/email/link/"+link, map[string]string{})
	mustStatus(t, resp, http.StatusOK)
	if _, there := body["emailVerified"]; there || string(body["hasPassword"]) != "false" {
		t.Fatalf("body = %v", body)
	}
	resp, _ = ann.do(http.MethodGet, "/api/me", nil)
	mustStatus(t, resp, http.StatusOK)
}
