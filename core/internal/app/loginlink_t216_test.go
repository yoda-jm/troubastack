package app_test

import (
	"errors"
	"testing"
	"time"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/filerepo"
	"troubastack/core/internal/app/memrepo"
)

func TestServerWithoutPasswords(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	ann := r.member("ann")
	_, session, err := r.svc.Login("ann", "pw")
	if err != nil {
		t.Fatal(err)
	}
	band, err := r.svc.CreateBand(ann, "Band")
	if err != nil {
		t.Fatal(err)
	}
	reset, err := r.svc.IssuePasswordReset(ann, band.ID, ann.ID)
	if err != nil {
		t.Fatal(err)
	}

	r.svc.WithoutPasswords()
	for name, try := range map[string]func() error{
		"log in":            func() error { _, _, err := r.svc.Login("ann", "pw"); return err },
		"log in, unknown":   func() error { _, _, err := r.svc.Login("nobody", "pw"); return err },
		"register":          func() error { _, err := r.svc.Register("bob", "", "pw", ""); return err },
		"change password":   func() error { return r.svc.ChangePassword(ann.ID, "pw", "pw2") },
		"band admin's link": func() error { _, err := r.svc.IssuePasswordReset(ann, band.ID, ann.ID); return err },
		"operator's link":   func() error { _, _, err := r.svc.IssuePasswordResetForUser("ann"); return err },
		"open an old link":  func() error { _, err := r.svc.PasswordResetTarget(reset); return err },
		"use an old link":   func() error { return r.svc.ConsumePasswordReset(reset, "pw2") },
	} {
		if err := try(); !errors.Is(err, app.ErrPasswordsOff) {
			t.Errorf("%s: %v, want ErrPasswordsOff", name, err)
		}
	}
	if _, err := r.svc.UserForToken(session); err != nil {
		t.Fatalf("a device already logged in stays so: %v", err)
	}
	// The address is the only key now, even for an account that has a password.
	empty := ""
	if _, err := r.svc.UpdateProfile(ann.ID, app.ProfilePatch{Email: &empty}); !errors.Is(err, app.ErrInvalidInput) {
		t.Fatalf("emptying the address: %v", err)
	}
	id := r.request("ann@example.org")
	if _, _, _, err := r.svc.LoginWithEmailCode(id, r.next().code); err != nil {
		t.Fatalf("by email: %v", err)
	}
}

// The operator's link opens an account on any server, email or not, once, within a day, and after a restart.
func TestLoginLink(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	open := func() *app.Service {
		repo, err := filerepo.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		return app.NewService(repo).WithClock(func() time.Time { return now })
	}
	svc := open()
	ann, err := svc.Register("ann", "", "pw", "ann@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.IssueLoginLink("nobody"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown username: %v", err)
	}
	_, link, err := svc.IssueLoginLink(" ann ")
	if err != nil {
		t.Fatal(err)
	}
	// The two kinds of link do not stand in for each other.
	if err := svc.ConsumePasswordReset(link, "stolen"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a login link used to set a password: %v", err)
	}
	_, reset, err := svc.IssuePasswordResetForUser("ann")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.LoginWithEmailLink(reset); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a password reset used to log in: %v", err)
	}

	svc = open().WithoutPasswords()
	for i := 0; i < 2; i++ { // looking does not use it
		if u, err := svc.EmailLinkTarget(link); err != nil || u.ID != ann.ID {
			t.Fatalf("target: %v %v", u.ID, err)
		}
	}
	u, session, _, err := svc.LoginWithEmailLink(link)
	if err != nil || u.ID != ann.ID || u.EmailVerified() {
		t.Fatalf("login: %+v %v", u, err)
	}
	if who, err := svc.UserForToken(session); err != nil || who.ID != ann.ID {
		t.Fatal("not logged in")
	}
	if _, _, _, err := svc.LoginWithEmailLink(link); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("twice: %v", err)
	}
	_, late, _ := svc.IssueLoginLink("ann")
	now = now.Add(25 * time.Hour)
	if _, _, _, err := svc.LoginWithEmailLink(late); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a day later: %v", err)
	}
}

// T219: the operator can see whom the mode would leave out, and those people are told whom to ask.
func TestAccountsLeftOutWithoutPasswords(t *testing.T) {
	repo, err := filerepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range []app.Repo{memrepo.New(), repo} {
		r := newEmailRig(t, repo)
		r.member("ann")
		for _, u := range [][2]string{{"bob", "bob@example.org"}, {"cleo", ""}} {
			if _, err := r.svc.Register(u[0], "", "pw", u[1]); err != nil {
				t.Fatal(err)
			}
		}
		if n, all, err := r.svc.WithoutConfirmedEmail(); n != 2 || all != 3 || err != nil {
			t.Fatalf("%d of %d, %v, want 2 of 3", n, all, err)
		}
		r.svc.WithoutPasswords()
		r.register("bob2", "bob@example.org")
		if m := r.next(); m.kind != "in-use, ask for a link" {
			t.Fatalf("email = %+v", m)
		}
	}
}
