package app

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"
)

// Email login (T213): access to a confirmed mailbox is a second way to open a session, beside the
// password. OFF unless WithEmailLogin is called (auth.email_login + a usable [smtp]); every entry point
// then answers ErrNotFound, so an instance that never turned it on behaves as before.
//
// Three purposes share one mechanism:
//   - login: a link (also drawn as a QR) and a code. Either one opens a session; using one burns both.
//   - confirm: a code only, typed into the account that is already open. That proves one person holds both
//     the account and the mailbox. A link would let the stranger behind a mistyped address confirm it.
//
//   - register (T215, emailregister.go): a code only, that creates the account.
//
// Only a CONFIRMED address (User.VerifiedEmail) can log in: addresses were never checked before T213.
//
// Pending requests live in memory only, as hashes. A restart drops them; the person asks again.

// ErrRateLimited: too many emails for this account, address or server. Only told to a signed-in caller —
// the public login request stays silent about it, as it is about unknown addresses.
var ErrRateLimited = errors.New("app: too many emails, try again later")

const (
	// EmailRequestTTL is how long a login link or an emailed code stays valid.
	EmailRequestTTL = 15 * time.Minute

	emailCodeDigits  = 8
	emailMaxAttempts = 5

	emailMinGap     = time.Minute
	emailMaxPerHour = 5
	emailMaxPerDay  = 10 // not for a login email, which can be the only way in
)

// emailServerHourly limits each kind of email for the whole server. They are counted apart, so that login emails
// depend on no other kind.
var emailServerHourly = map[string]int{"login": 60, "confirm": 30, "register": 20}

// AuthMailer delivers the emails of this feature. The implementation (internal/mailer) owns the wording.
type AuthMailer interface {
	// SendLogin carries the code and, when linkPath is non-empty, the link + QR to it (path only: the
	// mailer knows the public address).
	SendLogin(to, username, code, linkPath string) error
	SendConfirm(to, username, code string) error
	// SendEmailChanged warns the address that just stopped giving access to the account.
	SendEmailChanged(to, username string) error
	// SendRegister carries the code that creates an account. It must show nothing the visitor typed: anyone
	// can have it sent to anyone.
	SendRegister(to, code string) error
	// SendAccountExists answers a registration with the address of an account: its login code and link.
	SendAccountExists(to, username, code, linkPath string) error
	// SendAddressInUse answers a registration with an address that an account has but never confirmed. On a server
	// without passwords that account needs a login link from the operator (T219).
	SendAddressInUse(to, username string, noPasswords bool) error
}

type emailPurpose int

const (
	purposeLogin emailPurpose = iota
	purposeConfirm
	purposeRegister
)

type emailRequest struct {
	purpose   emailPurpose
	tokenHash string // login only
	codeHash  string
	userID    string
	email     string  // the address the mail went to; must still be the account's when used
	next      string  // in-app path to land on after a login
	newUser   User    // register only: the account to create
	replaces  *string // confirm only: the address ("" for none) that email takes the place of, when it is a new one
	expires   time.Time
	attempts  int
}

type emailAuth struct {
	mailer AuthMailer
	mu     sync.Mutex
	reqs   map[string]*emailRequest // by request id
	sends  map[string][]time.Time   // by "user:<id>" / "addr:<email>" / a kind of emailServerHourly
}

// WithEmailLogin turns email login on. A nil mailer leaves it off.
func (s *Service) WithEmailLogin(m AuthMailer) *Service {
	if m != nil {
		s.email = &emailAuth{mailer: m, reqs: map[string]*emailRequest{}, sends: map[string][]time.Time{}}
	}
	return s
}

// EmailLoginEnabled reports whether this server offers email login.
func (s *Service) EmailLoginEnabled() bool { return s.email != nil }

// EmailVerified reports whether u's current address is confirmed.
func (u User) EmailVerified() bool {
	return u.Email != "" && sameMailbox(u.Email, u.VerifiedEmail)
}

// WithoutConfirmedEmail counts the accounts that cannot log in by email, out of all of them.
func (s *Service) WithoutConfirmedEmail() (without, all int, err error) {
	users, err := s.repo.ListUsers()
	for _, u := range users {
		if !u.EmailVerified() {
			without++
		}
	}
	return without, len(users), err
}

// sameMailbox ignores case only. Not strings.EqualFold: that also equates lookalikes such as U+017F (long s)
// and "s", which are different mailboxes.
func sameMailbox(a, b string) bool { return strings.ToLower(a) == strings.ToLower(b) }

// RequestEmailLogin emails a link and a code to a confirmed address. The answer is the same whether the
// address is unknown, unconfirmed or rate-limited: a request id, and no hint.
func (s *Service) RequestEmailLogin(email, next string) (string, error) {
	if s.email == nil {
		return "", ErrNotFound
	}
	email = strings.TrimSpace(strings.ToLower(email))
	if !validEmail(email) {
		return "", fmt.Errorf("%w: invalid email", ErrInvalidInput)
	}
	id := newToken()
	u, err := s.repo.GetUserByEmail(email)
	if err != nil || !u.EmailVerified() {
		return id, nil
	}
	email = u.VerifiedEmail // never the typed one: the lookup matches more loosely than sameMailbox
	token, code := newToken(), newEmailCode()
	req := &emailRequest{purpose: purposeLogin, tokenHash: hashToken(token), userID: u.ID, email: email, next: safeNextPath(next)}
	if !s.email.add(id, code, req, s.now(), "login") {
		return id, nil
	}
	m := s.email.mailer
	go logMailError("login", func() error { return m.SendLogin(email, u.Username, code, "/login-email/"+token) })
	return id, nil
}

// LoginWithEmailCode exchanges a request id + its emailed code for a session. Every failure is the same
// ErrUnauthorized, except a registration that lost its username or address meanwhile (ErrConflict).
// Returns the user, the raw session token and the path to land on.
func (s *Service) LoginWithEmailCode(requestID, code string) (User, string, string, error) {
	if s.email == nil {
		return User{}, "", "", ErrNotFound
	}
	req, ok := s.email.takeByCode(requestID, code, "", s.now())
	if !ok {
		return User{}, "", "", ErrUnauthorized
	}
	if req.purpose == purposeRegister {
		return s.finishEmailRegister(req)
	}
	return s.finishEmailLogin(req)
}

// EmailLinkTarget names the account a login link would open, without consuming it — so a mail scanner that
// visits the link does not burn it, and the person sees whose account it is.
func (s *Service) EmailLinkTarget(token string) (User, error) {
	if u, _, err := s.loginGrant(token); err == nil {
		return u, nil
	}
	if s.email == nil {
		return User{}, ErrNotFound
	}
	req, ok := s.email.byToken(token, false, s.now())
	if !ok {
		return User{}, ErrNotFound
	}
	return s.emailRequestUser(req)
}

// LoginWithEmailLink consumes a login link: an emailed one, or the operator's (loginlink.go).
func (s *Service) LoginWithEmailLink(token string) (User, string, string, error) {
	if u, grant, err := s.loginGrant(token); err == nil {
		return s.useLoginGrant(u, grant)
	}
	if s.email == nil {
		return User{}, "", "", ErrNotFound
	}
	req, ok := s.email.byToken(token, true, s.now())
	if !ok {
		return User{}, "", "", ErrNotFound
	}
	return s.finishEmailLogin(req)
}

// RequestEmailConfirm emails a confirmation code to the caller's own address, or to newEmail when set: the
// account then keeps its present address until the code is typed.
func (s *Service) RequestEmailConfirm(userID, newEmail string) (string, error) {
	if s.email == nil {
		return "", ErrNotFound
	}
	u, err := s.repo.GetUser(userID)
	if err != nil {
		return "", ErrNotFound
	}
	email, replaces := strings.ToLower(u.Email), (*string)(nil)
	if newEmail = strings.TrimSpace(strings.ToLower(newEmail)); newEmail != "" && !sameMailbox(newEmail, email) {
		if !validEmail(newEmail) {
			return "", fmt.Errorf("%w: invalid email", ErrInvalidInput)
		}
		if other, err := s.repo.GetUserByEmail(newEmail); err == nil && other.ID != u.ID {
			return "", fmt.Errorf("%w: email taken", ErrConflict)
		}
		email, replaces = newEmail, &u.Email
	} else if !validEmail(u.Email) {
		return "", fmt.Errorf("%w: save an email address first", ErrInvalidInput)
	} else if u.EmailVerified() {
		return "", fmt.Errorf("%w: this address is already confirmed", ErrInvalidInput)
	}
	id, code := newToken(), newEmailCode()
	if !s.email.add(id, code, &emailRequest{purpose: purposeConfirm, userID: u.ID, email: email, replaces: replaces}, s.now(), "confirm") {
		return "", ErrRateLimited
	}
	m := s.email.mailer
	go logMailError("confirmation", func() error { return m.SendConfirm(email, u.Username, code) })
	return id, nil
}

// ConfirmEmail marks the caller's address confirmed. ErrForbidden for a wrong, expired or foreign code.
func (s *Service) ConfirmEmail(userID, requestID, code string) (User, error) {
	if s.email == nil {
		return User{}, ErrNotFound
	}
	req, ok := s.email.takeByCode(requestID, code, userID, s.now())
	if !ok {
		return User{}, fmt.Errorf("%w: this code is wrong or has expired", ErrForbidden)
	}
	u, err := s.repo.GetUser(userID)
	if err != nil {
		return User{}, ErrNotFound
	}
	was := req.email
	if req.replaces != nil {
		was = *req.replaces
	}
	if !sameMailbox(u.Email, was) { // changed since the mail went out
		return User{}, fmt.Errorf("%w: this code is wrong or has expired", ErrForbidden)
	}
	dropped := ""
	if req.replaces != nil {
		if u.EmailVerified() {
			dropped = u.Email
		}
		u.Email = req.email
	}
	u.VerifiedEmail = req.email
	if err := s.repo.UpdateUser(u); err != nil {
		return User{}, err
	}
	s.emailAddressDropped(dropped, u.Username)
	return u, nil
}

func (s *Service) finishEmailLogin(req emailRequest) (User, string, string, error) {
	u, err := s.emailRequestUser(req)
	if err != nil {
		return User{}, "", "", ErrUnauthorized
	}
	token, err := s.openSession(u)
	if err != nil {
		return User{}, "", "", err
	}
	return u, token, req.next, nil
}

// emailRequestUser re-checks that the address still gives access: it may have changed, or a password reset
// may have dropped the confirmation, after the mail went out.
func (s *Service) emailRequestUser(req emailRequest) (User, error) {
	u, err := s.repo.GetUser(req.userID)
	if err != nil || !u.EmailVerified() || !sameMailbox(u.Email, req.email) {
		return User{}, ErrNotFound
	}
	return u, nil
}

// emailAddressDropped warns an address that was confirmed and has just been replaced. No limit applies: a warning must
// not be lost, and each needs a confirmation first, which is limited.
func (s *Service) emailAddressDropped(old, username string) {
	if s.email == nil || old == "" {
		return
	}
	m := s.email.mailer
	go logMailError("address-change", func() error { return m.SendEmailChanged(old, username) })
}

// ---- pending requests ----

// add stores the request if the send limits allow one more email to its address and account, and under quota.
func (e *emailAuth) add(id, code string, req *emailRequest, now time.Time, quota ...string) bool {
	keys := append([]string{"addr:" + req.email}, quota...)
	if req.userID != "" {
		keys = append(keys, "user:"+req.userID)
	}
	if !e.reserve(now, keys...) {
		return false
	}
	req.codeHash = hashToken(id + ":" + code)
	req.expires = now.Add(EmailRequestTTL)
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, r := range e.reqs {
		if !now.Before(r.expires) {
			delete(e.reqs, k)
		}
	}
	e.reqs[id] = req
	return true
}

// reserve counts one email against every key, or against none if any of them is at its limit.
func (e *emailAuth) reserve(now time.Time, keys ...string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, times := range e.sends {
		kept := times[:0]
		for _, t := range times {
			if now.Sub(t) < 24*time.Hour {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(e.sends, k)
		} else {
			e.sends[k] = kept
		}
	}
	daily := !slices.Contains(keys, "login")
	for _, k := range keys {
		times, lastHour := e.sends[k], 0
		for _, t := range times {
			if now.Sub(t) < time.Hour {
				lastHour++
			}
		}
		if limit := emailServerHourly[k]; limit > 0 {
			if lastHour >= limit {
				return false
			}
			continue
		}
		if lastHour >= emailMaxPerHour || (daily && len(times) >= emailMaxPerDay) ||
			(len(times) > 0 && now.Sub(times[len(times)-1]) < emailMinGap) {
			return false
		}
	}
	for _, k := range keys {
		e.sends[k] = append(e.sends[k], now)
	}
	return true
}

// takeByCode consumes the request when the code matches. A wrong code counts as an attempt; the last one
// drops the request. A confirmation needs the userID that asked for it; the others are for someone who is
// not logged in, and userID is "".
func (e *emailAuth) takeByCode(id, code, userID string, now time.Time) (emailRequest, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	req, ok := e.reqs[id]
	if !ok || (req.purpose == purposeConfirm) != (userID != "") || (userID != "" && req.userID != userID) {
		return emailRequest{}, false
	}
	if !now.Before(req.expires) {
		delete(e.reqs, id)
		return emailRequest{}, false
	}
	got := hashToken(id + ":" + digitsOnly(code))
	if subtle.ConstantTimeCompare([]byte(got), []byte(req.codeHash)) != 1 {
		if req.attempts++; req.attempts >= emailMaxAttempts {
			delete(e.reqs, id)
		}
		return emailRequest{}, false
	}
	delete(e.reqs, id)
	return *req, true
}

func (e *emailAuth) byToken(token string, take bool, now time.Time) (emailRequest, bool) {
	h := hashToken(token)
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, req := range e.reqs {
		if req.purpose != purposeLogin || req.tokenHash != h {
			continue
		}
		if !now.Before(req.expires) {
			delete(e.reqs, id)
			return emailRequest{}, false
		}
		if take {
			delete(e.reqs, id)
		}
		return *req, true
	}
	return emailRequest{}, false
}

// ---- helpers ----

func newEmailCode() string {
	limit := big.NewInt(1)
	for i := 0; i < emailCodeDigits; i++ {
		limit.Mul(limit, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		panic("app: no randomness: " + err.Error()) // never hand out a guessable code
	}
	return fmt.Sprintf("%0*d", emailCodeDigits, n)
}

// digitsOnly lets a code be typed as the mail shows it ("1234 5678").
func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// safeNextPath keeps an in-app path and drops anything that could leave the site.
func safeNextPath(p string) string {
	if len(p) > 512 || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return ""
	}
	return p
}

func logMailError(what string, send func() error) {
	if err := send(); err != nil {
		log.Printf("troubacore: the %s email was not sent: %v", what, err)
	}
}
