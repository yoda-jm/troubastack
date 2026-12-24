package app

import (
	"fmt"
	"strings"
)

// Registration by email (T215): an account without a password, created only once its emailed code is typed. Until
// then nothing is stored but the pending request, and the username stays free.

// RequestEmailRegister emails a code to the address of a new account. LoginWithEmailCode takes it, creates the
// account and logs in. The answer never says whether the address already has an account: that mailbox gets a
// login email instead, or, when the account never confirmed it, an email that says so. A taken username is
// ErrConflict, as with a password.
func (s *Service) RequestEmailRegister(username, displayName, email, next string) (string, error) {
	if s.email == nil {
		return "", ErrNotFound
	}
	u := User{Username: strings.TrimSpace(username), DisplayName: strings.TrimSpace(displayName)}
	if u.Username == "" {
		return "", fmt.Errorf("%w: a username is required", ErrInvalidInput)
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	email = strings.TrimSpace(strings.ToLower(email))
	if !validEmail(email) {
		return "", fmt.Errorf("%w: invalid email", ErrInvalidInput)
	}
	if _, err := s.repo.GetUserByUsername(u.Username); err == nil {
		return "", errUsernameTaken
	}
	// This limit is said out loud. The one of the address is not: it could tell that a login email just went there.
	if !s.email.reserve(s.now(), "register") {
		return "", ErrRateLimited
	}
	id, code, m := newToken(), newEmailCode(), s.email.mailer
	if owner, err := s.repo.GetUserByEmail(email); err == nil {
		s.answerKnownAddress(owner, email, id, code, next)
		return id, nil
	}
	u.Email, u.VerifiedEmail = email, email
	req := &emailRequest{purpose: purposeRegister, email: email, next: safeNextPath(next), newUser: u}
	if s.email.add(id, code, req, s.now()) {
		go logMailError("registration", func() error { return m.SendRegister(email, code) })
	}
	return id, nil
}

// answerKnownAddress emails the mailbox a registration named when an account already has it.
func (s *Service) answerKnownAddress(owner User, typed, id, code, next string) {
	m, now := s.email.mailer, s.now()
	if !owner.EmailVerified() {
		// Not a login: nobody has proved that this account and this mailbox are the same person's. The typed
		// address can be a lookalike of the stored one (see sameMailbox), so the email goes to the stored one.
		to := strings.ToLower(owner.Email)
		if s.email.reserve(now, "user:"+owner.ID, "addr:"+to) {
			go logMailError("address-in-use", func() error { return m.SendAddressInUse(to, owner.Username, s.noPasswords) })
		}
		return
	}
	token, to := newToken(), owner.VerifiedEmail
	req := &emailRequest{purpose: purposeLogin, tokenHash: hashToken(token), userID: owner.ID, email: to, next: safeNextPath(next)}
	if s.email.add(id, code, req, now) {
		go logMailError("account-exists", func() error { return m.SendAccountExists(to, owner.Username, code, "/login-email/"+token) })
	}
}

// finishEmailRegister creates the account whose code was just typed, and logs in.
func (s *Service) finishEmailRegister(req emailRequest) (User, string, string, error) {
	u := req.newUser
	u.ID, u.CreatedAt = s.newID(), s.now().UTC()
	if err := s.repo.CreateUser(u); err != nil {
		if _, taken := s.repo.GetUserByUsername(u.Username); taken == nil {
			err = errUsernameTaken
		} else if _, taken := s.repo.GetUserByEmail(u.Email); taken == nil {
			err = fmt.Errorf("%w: email taken", ErrConflict)
		}
		return User{}, "", "", err
	}
	token, err := s.openSession(u)
	if err != nil {
		return User{}, "", "", err
	}
	return u, token, req.next, nil
}

// emailIsOnlyKey: u logs in with its confirmed address and nothing else, so losing it means being locked out.
func (s *Service) emailIsOnlyKey(u User) bool {
	return u.EmailVerified() && (s.noPasswords || (s.email != nil && u.PasswordHash == ""))
}
