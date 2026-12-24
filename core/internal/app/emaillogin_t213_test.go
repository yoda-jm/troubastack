package app_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/filerepo"
	"troubastack/core/internal/app/memrepo"
)

type sentMail struct{ kind, to, code, link string }

// fakeMailer hands each email to the test. Sending is asynchronous, so tests read the channel.
type fakeMailer struct{ out chan sentMail }

func (f fakeMailer) SendLogin(to, _, code, link string) error {
	f.out <- sentMail{"login", to, code, link}
	return nil
}
func (f fakeMailer) SendConfirm(to, _, code string) error {
	f.out <- sentMail{"confirm", to, code, ""}
	return nil
}
func (f fakeMailer) SendEmailChanged(to, _ string) error {
	f.out <- sentMail{"changed", to, "", ""}
	return nil
}

func (f fakeMailer) SendRegister(to, code string) error {
	f.out <- sentMail{"register", to, code, ""}
	return nil
}
func (f fakeMailer) SendAccountExists(to, _, code, link string) error {
	f.out <- sentMail{"exists", to, code, link}
	return nil
}
func (f fakeMailer) SendAddressInUse(to, _ string, noPasswords bool) error {
	kind := "in-use"
	if noPasswords {
		kind = "in-use, ask for a link"
	}
	f.out <- sentMail{kind, to, "", ""}
	return nil
}

type emailRig struct {
	t    *testing.T
	svc  *app.Service
	mail fakeMailer
	now  time.Time
}

func newEmailRig(t *testing.T, repo app.Repo) *emailRig {
	r := &emailRig{t: t, mail: fakeMailer{make(chan sentMail, 100)}, now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	r.svc = app.NewService(repo).WithClock(func() time.Time { return r.now }).WithEmailLogin(r.mail)
	return r
}

func (r *emailRig) next() sentMail {
	r.t.Helper()
	select {
	case m := <-r.mail.out:
		return m
	case <-time.After(5 * time.Second):
		r.t.Fatal("no email was sent")
		return sentMail{}
	}
}

func (r *emailRig) none(why string) {
	r.t.Helper()
	select {
	case m := <-r.mail.out:
		r.t.Fatalf("%s: unexpected email %+v", why, m)
	case <-time.After(50 * time.Millisecond):
	}
}

// member registers an account and confirms its address, then steps past the send gap.
func (r *emailRig) member(name string) app.User {
	r.t.Helper()
	u, err := r.svc.Register(name, name, "pw", name+"@example.org")
	if err != nil {
		r.t.Fatal(err)
	}
	id, err := r.svc.RequestEmailConfirm(u.ID, "")
	if err != nil {
		r.t.Fatal(err)
	}
	u, err = r.svc.ConfirmEmail(u.ID, id, r.next().code)
	if err != nil || !u.EmailVerified() {
		r.t.Fatalf("confirm: %v, verified=%v", err, u.EmailVerified())
	}
	r.now = r.now.Add(2 * time.Minute)
	return u
}

func (r *emailRig) request(email string) string {
	r.t.Helper()
	id, err := r.svc.RequestEmailLogin(email, "/join/abc")
	if err != nil || id == "" {
		r.t.Fatalf("request: %q %v", id, err)
	}
	return id
}

func token(m sentMail) string { return strings.TrimPrefix(m.link, "/login-email/") }

func wrong(code string) string {
	if code[0] == '0' {
		return "1" + code[1:]
	}
	return "0" + code[1:]
}

func TestEmailLoginByCodeAndLink(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	u := r.member("ann")

	id := r.request(" ANN@example.org ")
	m := r.next()
	got, sess, next, err := r.svc.LoginWithEmailCode(id, m.code[:4]+" "+m.code[4:]) // as the mail prints it
	if err != nil || got.ID != u.ID || next != "/join/abc" {
		t.Fatalf("code login: %v %v %q", err, got.ID, next)
	}
	if who, err := r.svc.UserForToken(sess); err != nil || who.ID != u.ID {
		t.Fatalf("the session does not work: %v", err)
	}
	// One request, one use: the code burned the link, and itself.
	if _, _, _, err := r.svc.LoginWithEmailLink(token(m)); err == nil {
		t.Fatal("the link still works after its code was used")
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err == nil {
		t.Fatal("the code works twice")
	}

	r.now = r.now.Add(2 * time.Minute)
	id = r.request("ann@example.org")
	m = r.next()
	for i := 0; i < 3; i++ { // a scanner visiting the link must not burn it
		if who, err := r.svc.EmailLinkTarget(token(m)); err != nil || who.Username != "ann" {
			t.Fatalf("preview %d: %v", i, err)
		}
	}
	if got, _, _, err := r.svc.LoginWithEmailLink(token(m)); err != nil || got.ID != u.ID {
		t.Fatalf("link login: %v", err)
	}
	if _, _, _, err := r.svc.LoginWithEmailLink(token(m)); err == nil {
		t.Fatal("the link works twice")
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err == nil {
		t.Fatal("the code still works after its link was used")
	}
	// The password is untouched.
	if _, _, err := r.svc.Login("ann", "pw"); err != nil {
		t.Fatalf("password login: %v", err)
	}
}

func TestEmailLoginExpires(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann")
	id := r.request("ann@example.org")
	m := r.next()
	r.now = r.now.Add(app.EmailRequestTTL)
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); !errors.Is(err, app.ErrUnauthorized) {
		t.Fatalf("expired code: %v", err)
	}
	id = r.request("ann@example.org")
	m = r.next()
	r.now = r.now.Add(app.EmailRequestTTL)
	if _, _, _, err := r.svc.LoginWithEmailLink(token(m)); err == nil {
		t.Fatal("an expired link works")
	}
	id = r.request("ann@example.org")
	m = r.next()
	r.now = r.now.Add(app.EmailRequestTTL - time.Second)
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err != nil {
		t.Fatalf("one second before expiry: %v", err)
	}
}

func TestEmailCodeAttempts(t *testing.T) {
	for _, tries := range []int{4, 5} {
		r := newEmailRig(t, memrepo.New())
		r.member("ann")
		id := r.request("ann@example.org")
		m := r.next()
		for i := 0; i < tries; i++ {
			if _, _, _, err := r.svc.LoginWithEmailCode(id, wrong(m.code)); !errors.Is(err, app.ErrUnauthorized) {
				t.Fatalf("wrong code: %v", err)
			}
		}
		_, _, _, err := r.svc.LoginWithEmailCode(id, m.code)
		if ok := err == nil; ok != (tries < 5) {
			t.Fatalf("after %d wrong codes, the right one works = %v", tries, ok)
		}
	}
}

// A code belongs to the device that asked: another request id does not accept it.
func TestEmailCodeIsBoundToItsRequest(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann")
	r.request("ann@example.org")
	first := r.next()
	r.now = r.now.Add(2 * time.Minute)
	second := r.request("ann@example.org")
	r.next()
	if _, _, _, err := r.svc.LoginWithEmailCode(second, first.code); err == nil {
		t.Fatal("a code worked on another device's request")
	}
}

// Unknown and unconfirmed addresses get the same answer as a real one, and no email.
func TestEmailLoginIsSilentAboutWhoExists(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	if _, err := r.svc.Register("bob", "Bob", "pw", "bob@example.org"); err != nil {
		t.Fatal(err)
	}
	r.request("nobody@example.org")
	r.request("bob@example.org")
	r.none("unknown or unconfirmed address")
}

func TestEmailSendLimits(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann") // one email already counted
	r.request("ann@example.org")
	r.next()
	r.request("ann@example.org")
	r.none("two within a minute")
	for i := 0; i < 3; i++ { // up to 5 in the hour
		r.now = r.now.Add(time.Minute)
		r.request("ann@example.org")
		r.next()
	}
	r.now = r.now.Add(time.Minute)
	r.request("ann@example.org")
	r.none("sixth in an hour")
	// Logging in has no daily limit (VLL), even once other emails to the address have reached theirs.
	registered := 0
	for i := 0; i < 12; i++ {
		r.now = r.now.Add(61 * time.Minute)
		r.register("other", "ann@example.org")
		select {
		case <-r.mail.out:
			registered++
		case <-time.After(50 * time.Millisecond):
		}
		r.now = r.now.Add(2 * time.Minute)
		r.request("ann@example.org")
		if m := r.next(); m.kind != "login" {
			t.Fatalf("email = %+v", m)
		}
	}
	if registered != 3 { // 5 emails before, then two more each time: 5, 7 and 9 are under 10
		t.Fatalf("%d emails about a registration, want 3", registered)
	}
}

// Each kind of email has its own limit for the whole server: one running out leaves the others alone.
func TestEmailServerWideLimits(t *testing.T) {
	repo := memrepo.New()
	r := newEmailRig(t, repo)
	r.mail.out = make(chan sentMail, 200)
	r.svc.WithEmailLogin(r.mail)
	add := func(name string, confirmed bool) app.User { // straight into the repo: bcrypt hashes are slow
		u := app.User{ID: name, Username: name, Email: name + "@example.org"}
		if confirmed {
			u.VerifiedEmail = u.Email
		}
		if err := repo.CreateUser(u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	mover := add("mover", true)
	moved, err := r.svc.RequestEmailConfirm(mover.ID, "moved@example.org")
	if err != nil {
		t.Fatal(err)
	}
	code := r.next().code

	for i := 0; i < 30; i++ {
		_, err := r.svc.RequestEmailConfirm(add(fmt.Sprintf("c%d", i), false).ID, "")
		if want := i == 29; errors.Is(err, app.ErrRateLimited) != want { // mover's was the first of the 30
			t.Fatalf("confirmation %d: %v", i+2, err)
		}
	}
	for i := 0; i < 29; i++ {
		r.next()
	}
	for i := 0; i < 61; i++ {
		add(fmt.Sprintf("l%d", i), true)
		r.request(fmt.Sprintf("l%d@example.org", i))
	}
	for i := 0; i < 60; i++ {
		if m := r.next(); m.kind != "login" {
			t.Fatalf("email = %+v", m)
		}
	}
	r.none("login email 61")
	r.register("new", "new@example.org")
	r.next()
	// The warning to a replaced address is never held back.
	if _, err := r.svc.ConfirmEmail(mover.ID, moved, code); err != nil {
		t.Fatal(err)
	}
	if m := r.next(); m.kind != "changed" || m.to != "mover@example.org" {
		t.Fatalf("email = %+v", m)
	}
}

func TestConfirmCodeCannotLogIn(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	u, _ := r.svc.Register("bob", "Bob", "pw", "bob@example.org")
	id, err := r.svc.RequestEmailConfirm(u.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	m := r.next()
	if m.kind != "confirm" || m.link != "" {
		t.Fatalf("confirmation email = %+v, want a code and no link", m)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err == nil {
		t.Fatal("a confirmation code opened a session")
	}
	eve, _ := r.svc.Register("eve", "Eve", "pw", "")
	if _, err := r.svc.ConfirmEmail(eve.ID, id, m.code); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("someone else's code: %v", err)
	}
	if _, err := r.svc.ConfirmEmail(u.ID, id, m.code); err != nil {
		t.Fatalf("the owner's code: %v", err)
	}
	// And the other way round: a login code does not confirm.
	r.now = r.now.Add(2 * time.Minute)
	id = r.request("bob@example.org")
	if _, err := r.svc.ConfirmEmail(u.ID, id, r.next().code); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a login code confirmed an address: %v", err)
	}
}

func TestChangingTheAddressEndsItsAccess(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	u := r.member("ann")
	id := r.request("ann@example.org")
	pending := r.next()
	other := "new@example.org"
	got, err := r.svc.UpdateProfile(u.ID, app.ProfilePatch{Email: &other})
	if err != nil || got.EmailVerified() {
		t.Fatalf("change: %v, verified=%v", err, got.EmailVerified())
	}
	if m := r.next(); m.kind != "changed" || m.to != "ann@example.org" {
		t.Fatalf("the old address got %+v", m)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, pending.code); err == nil {
		t.Fatal("a code sent to the old address still opens the account")
	}
	r.request(other)
	r.none("the new address is not confirmed")
	// A→B→A must confirm again.
	back := "ann@example.org"
	if got, _ := r.svc.UpdateProfile(u.ID, app.ProfilePatch{Email: &back}); got.EmailVerified() {
		t.Fatal("going back to the old address restored its access")
	}
}

// U+017F (long s) folds to "s" under strings.EqualFold, which the account lookup uses, but it is another mailbox.
func TestEmailLookalikeIsAnotherMailbox(t *testing.T) {
	const lookalike = "\u017fam@example.org"
	r := newEmailRig(t, memrepo.New())
	u := r.member("sam")

	r.request(lookalike)
	if m := r.next(); m.to != "sam@example.org" {
		t.Fatalf("the login email went to %q, not to the confirmed address", m.to)
	}
	r.request("sam@example.org")
	r.none("a lookalike must share the address's send limit")
	r.now = r.now.Add(2 * time.Minute)

	addr := lookalike
	u, err := r.svc.UpdateProfile(u.ID, app.ProfilePatch{Email: &addr})
	if err != nil || u.EmailVerified() {
		t.Fatalf("moving to a lookalike kept the confirmation: %v", err)
	}
	if m := r.next(); m.kind != "changed" || m.to != "sam@example.org" {
		t.Fatalf("the old address was not warned: %+v", m)
	}
	r.request(lookalike)
	r.none("an unconfirmed lookalike")
}

func TestSavingTheSameAddressKeepsIt(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	u := r.member("ann")
	same, name := "Ann@Example.org", "Ann A."
	got, err := r.svc.UpdateProfile(u.ID, app.ProfilePatch{Email: &same, DisplayName: &name})
	if err != nil || !got.EmailVerified() {
		t.Fatalf("saving the profile dropped the confirmation: %v", err)
	}
	r.none("nothing changed")
}

func TestPasswordResetDropsTheConfirmation(t *testing.T) {
	r := newEmailRig(t, memrepo.New())
	r.member("ann")
	id := r.request("ann@example.org")
	m := r.next()
	_, tok, err := r.svc.IssuePasswordResetForUser("ann")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.ConsumePasswordReset(tok, "new"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := r.svc.LoginWithEmailCode(id, m.code); err == nil {
		t.Fatal("a code from before the reset still opens the account")
	}
	r.now = r.now.Add(2 * time.Minute)
	r.request("ann@example.org")
	r.none("the reset dropped the confirmation")
}

func TestEmailNextStaysOnTheSite(t *testing.T) {
	for in, want := range map[string]string{
		"/bands/1": "/bands/1", "": "", "//evil.example": "", "https://evil.example": "", `/\evil.example`: "", "/a\nb": "",
	} {
		r := newEmailRig(t, memrepo.New())
		r.member("ann")
		id, _ := r.svc.RequestEmailLogin("ann@example.org", in)
		if _, _, next, err := r.svc.LoginWithEmailCode(id, r.next().code); err != nil || next != want {
			t.Errorf("next %q → %q (%v), want %q", in, next, err, want)
		}
	}
}

func TestEmailLoginOff(t *testing.T) {
	svc := app.NewService(memrepo.New())
	u, _ := svc.Register("ann", "Ann", "pw", "ann@example.org")
	if svc.EmailLoginEnabled() {
		t.Fatal("on by default")
	}
	_, e1 := svc.RequestEmailLogin("ann@example.org", "")
	_, _, _, e2 := svc.LoginWithEmailCode("x", "1")
	_, e3 := svc.EmailLinkTarget("x")
	_, _, _, e4 := svc.LoginWithEmailLink("x")
	_, e5 := svc.RequestEmailConfirm(u.ID, "")
	_, e6 := svc.ConfirmEmail(u.ID, "x", "1")
	for i, err := range []error{e1, e2, e3, e4, e5, e6} {
		if !errors.Is(err, app.ErrNotFound) {
			t.Errorf("entry point %d while off: %v, want ErrNotFound", i+1, err)
		}
	}
}

// An app.json from before T213 loads with its password, session and address intact and nobody confirmed; a
// confirmation then survives a restart.
func TestEmailLoginOnAnOldDataset(t *testing.T) {
	dir := t.TempDir()
	repo, err := filerepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := app.NewService(repo)
	if _, err := old.Register("ann", "Ann", "pw", "ann@example.org"); err != nil {
		t.Fatal(err)
	}
	_, sess, err := old.Login("ann", "pw")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "app.json"))
	if err != nil || strings.Contains(string(raw), "verifiedEmail") {
		t.Fatalf("an instance without email login writes the new field (%v)", err)
	}

	open := func() *emailRig {
		rp, err := filerepo.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		return newEmailRig(t, rp)
	}
	r := open()
	u, err := r.svc.UserForToken(sess)
	if err != nil || u.EmailVerified() {
		t.Fatalf("old session: %v, verified=%v", err, u.EmailVerified())
	}
	id, err := r.svc.RequestEmailConfirm(u.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ConfirmEmail(u.ID, id, r.next().code); err != nil {
		t.Fatal(err)
	}
	r = open()
	r.request("ann@example.org")
	r.next()
}
