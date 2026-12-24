package app_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/memrepo"
)

func (r *emailRig) register(name, email string) string {
	r.t.Helper()
	id, err := r.svc.RequestEmailRegister(name, "", email, "/join/abc")
	if err != nil || id == "" {
		r.t.Fatalf("register %s: %q %v", name, id, err)
	}
	return id
}

// joined registers an account by email and steps past the send gap.
func (r *emailRig) joined(name string) app.User {
	r.t.Helper()
	id := r.register(name, name+"@example.org")
	u, _, _, err := r.svc.LoginWithEmailCode(id, r.next().code)
	if err != nil {
		r.t.Fatal(err)
	}
	r.now = r.now.Add(2 * time.Minute)
	return u
}

func TestRegisterByEmail(t *testing.T) {
	repo := memrepo.New()
	r := newEmailRig(t, repo)
	id := r.register(" ann ", " Ann@Example.org ")
	m := r.next()
	if m.kind != "register" || m.to != "ann@example.org" || m.link != "" {
		t.Fatalf("email = %+v", m)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, wrong(m.code)); !errors.Is(err, app.ErrUnauthorized) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := repo.GetUserByUsername("ann"); err == nil {
		t.Fatal("the account exists before its code was typed")
	}
	u, token, next, err := r.svc.LoginWithEmailCode(id, m.code)
	if err != nil || u.Username != "ann" || u.DisplayName != "ann" || !u.EmailVerified() || u.PasswordHash != "" || u.ID == "" || next != "/join/abc" {
		t.Fatalf("created: %+v %q %v", u, next, err)
	}
	if who, err := r.svc.UserForToken(token); err != nil || who.ID != u.ID {
		t.Fatalf("not logged in: %v", err)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err == nil {
		t.Fatal("the code worked twice")
	}
	if _, _, err := r.svc.Login("ann", ""); !errors.Is(err, app.ErrUnauthorized) {
		t.Fatalf("an empty password: %v", err)
	}
	r.now = r.now.Add(2 * time.Minute)
	id = r.request("ann@example.org")
	if got, _, _, err := r.svc.LoginWithEmailCode(id, r.next().code); err != nil || got.ID != u.ID {
		t.Fatalf("logging in later: %v", err)
	}
}

func TestRegisterByEmailRefusals(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann")
	for _, c := range []struct {
		name, email string
		want        error
	}{{"", "x@example.org", app.ErrInvalidInput}, {"bob", "", app.ErrInvalidInput}, {"bob", "nope", app.ErrInvalidInput}, {"ANN", "x@example.org", app.ErrConflict}} {
		if _, err := r.svc.RequestEmailRegister(c.name, "", c.email, ""); !errors.Is(err, c.want) {
			t.Errorf("%q %q: %v, want %v", c.name, c.email, err, c.want)
		}
	}
	r.none("a refused registration")
	off := app.NewService(memrepo.New())
	if _, err := off.RequestEmailRegister("bob", "", "x@example.org", ""); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("option off: %v", err)
	}

	// Expired.
	id := r.register("bob", "bob@example.org")
	m := r.next()
	r.now = r.now.Add(16 * time.Minute)
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); !errors.Is(err, app.ErrUnauthorized) {
		t.Fatalf("expired: %v", err)
	}
	// Two people after the same username: the first code wins, the other is told.
	a, ma := r.register("cleo", "one@example.org"), r.next()
	b, mb := r.register("cleo", "two@example.org"), r.next()
	if _, _, _, err := r.svc.LoginWithEmailCode(b, mb.code); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(a, ma.code); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("username lost meanwhile: %v", err)
	}
	// A registration's code confirms nothing on somebody else's account.
	u, err := r.svc.Register("dan", "", "pw", "dan@example.org")
	if err != nil {
		t.Fatal(err)
	}
	id = r.register("eve", "eve@example.org")
	if _, err := r.svc.ConfirmEmail(u.ID, id, r.next().code); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a registration code used to confirm: %v", err)
	}
}

// The caller learns nothing; the mailbox gets what it needs.
func TestRegisterWithAKnownAddress(t *testing.T) {
	repo := memrepo.New()
	r := newEmailRig(t, repo)
	ann := r.member("ann")
	id := r.register("ann2", "ann@example.org")
	m := r.next()
	if m.kind != "exists" || m.to != "ann@example.org" || m.link == "" {
		t.Fatalf("email = %+v", m)
	}
	u, _, next, err := r.svc.LoginWithEmailCode(id, m.code)
	if err != nil || u.ID != ann.ID || next != "/join/abc" {
		t.Fatalf("the code should log in to the account of this address: %v %v", u, err)
	}
	if _, err := repo.GetUserByUsername("ann2"); err == nil {
		t.Fatal("a second account was created")
	}

	// Never confirmed: no way in, the account may be somebody else's.
	if _, err := r.svc.Register("bob", "", "pw", "bob@example.org"); err != nil {
		t.Fatal(err)
	}
	id = r.register("bob2", "bob@example.org")
	if m := r.next(); m.kind != "in-use" || m.code != "" || m.link != "" {
		t.Fatalf("email = %+v", m)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, "00000000"); !errors.Is(err, app.ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}

	// Lookalikes are two mailboxes: the email goes to the one the account has.
	if _, err := r.svc.Register("sam", "", "pw", "sam@example.org"); err != nil {
		t.Fatal(err)
	}
	r.register("sam2", "ſam@example.org")
	if m := r.next(); m.to != "sam@example.org" {
		t.Fatalf("the email went to %q", m.to)
	}
}

func TestRegisterLimits(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann")
	r.register("bob", "bob@example.org")
	r.next()
	r.register("bob", "bob@example.org") // within the minute: same answer, no email
	r.none("a second email within the minute")
	// A login email a moment ago must not show through the answer.
	r.request("ann@example.org")
	r.next()
	r.register("ann2", "ann@example.org")
	r.none("an email within a minute of the login one")

	for i := 0; i < 17; i++ {
		r.register(fmt.Sprintf("u%d", i), fmt.Sprintf("u%d@example.org", i))
		r.next()
	}
	if _, err := r.svc.RequestEmailRegister("late", "", "late@example.org", ""); !errors.Is(err, app.ErrRateLimited) {
		t.Fatalf("over the hourly limit: %v", err)
	}
	r.now = r.now.Add(2 * time.Minute)
	r.request("ann@example.org") // logging in is not affected
	if m := r.next(); m.kind != "login" {
		t.Fatalf("email = %+v", m)
	}
	r.now = r.now.Add(time.Hour)
	r.register("late", "late@example.org")
	r.next()
}

// Someone whose address is the only way in cannot lose it: a new one replaces it only once confirmed.
func TestTheOnlyKeyIsNotLost(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	ann := r.joined("ann")
	for _, e := range []string{"", "typo@example.org"} {
		if _, err := r.svc.UpdateProfile(ann.ID, app.ProfilePatch{Email: &e}); !errors.Is(err, app.ErrInvalidInput) {
			t.Fatalf("%q: %v", e, err)
		}
	}
	same := "ANN@example.org"
	if u, err := r.svc.UpdateProfile(ann.ID, app.ProfilePatch{Email: &same}); err != nil || !u.EmailVerified() {
		t.Fatalf("the same address: %v", err)
	}
	r.joined("bob")
	if _, err := r.svc.RequestEmailConfirm(ann.ID, "bob@example.org"); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("somebody's address: %v", err)
	}
	if _, err := r.svc.RequestEmailConfirm(ann.ID, "nope"); !errors.Is(err, app.ErrInvalidInput) {
		t.Fatalf("not an address: %v", err)
	}

	id, err := r.svc.RequestEmailConfirm(ann.ID, " New@example.org ")
	if err != nil {
		t.Fatal(err)
	}
	m := r.next()
	if m.kind != "confirm" || m.to != "new@example.org" {
		t.Fatalf("email = %+v", m)
	}
	r.now = r.now.Add(2 * time.Minute)
	login := r.request("ann@example.org") // still the way in
	if _, _, _, err := r.svc.LoginWithEmailCode(login, r.next().code); err != nil {
		t.Fatal(err)
	}
	u, err := r.svc.ConfirmEmail(ann.ID, id, m.code)
	if err != nil || u.Email != "new@example.org" || !u.EmailVerified() {
		t.Fatalf("after the code: %+v %v", u, err)
	}
	if m := r.next(); m.kind != "changed" || m.to != "ann@example.org" {
		t.Fatalf("the old address is warned: %+v", m)
	}
	r.request("ann@example.org")
	r.none("the old address")

	// An account with a password and no address yet can take the same path.
	dan, _ := r.svc.Register("dan", "", "pw", "")
	id, err = r.svc.RequestEmailConfirm(dan.ID, "dan@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := r.svc.ConfirmEmail(dan.ID, id, r.next().code); err != nil || !u.EmailVerified() {
		t.Fatalf("a first address: %+v %v", u, err)
	}
	r.none("there was no old address to warn")
	// And one with a password still changes it freely. A code asked for before that no longer applies.
	r.now = r.now.Add(2 * time.Minute)
	id, err = r.svc.RequestEmailConfirm(dan.ID, "late@example.org")
	if err != nil {
		t.Fatal(err)
	}
	late := r.next().code
	other := "elsewhere@example.org"
	if _, err := r.svc.UpdateProfile(dan.ID, app.ProfilePatch{Email: &other}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ConfirmEmail(dan.ID, id, late); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a code from before the address changed: %v", err)
	}
}
