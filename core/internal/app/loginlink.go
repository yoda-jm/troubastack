package app

import (
	"fmt"
	"strings"
)

// A server without passwords (T216): people register and log in by email only. Every use of a password is refused
// here, not just hidden by the clients; the hashes stay, so that turning passwords back on restores them.

// ErrPasswordsOff: this server takes no password.
var ErrPasswordsOff = fmt.Errorf("%w: this server does not use passwords, log in by email", ErrForbidden)

// WithoutPasswords makes the server refuse every password. It does not depend on email login being usable: a
// broken mail setup must not bring passwords back.
func (s *Service) WithoutPasswords() *Service {
	s.noPasswords = true
	return s
}

// PasswordsOff reports whether this server refuses passwords.
func (s *Service) PasswordsOff() bool { return s.noPasswords }

// IssueLoginLink mints a one-time login link for a username: the operator's way to let someone in when email cannot,
// on any server. It lasts as long as a password reset and survives a restart like one. It confirms no address. Not
// reachable over HTTP: whoever holds it holds the account, so a band admin must not be able to make one.
func (s *Service) IssueLoginLink(username string) (User, string, error) {
	u, err := s.repo.GetUserByUsername(strings.TrimSpace(username))
	if err != nil {
		return User{}, "", ErrNotFound
	}
	token, err := s.mintGrant(u.ID, true)
	if err != nil {
		return User{}, "", err
	}
	return u, token, nil
}

// loginGrant finds the account of a live operator's link, without consuming it.
func (s *Service) loginGrant(token string) (User, PasswordReset, error) {
	grant, err := s.lookupLiveReset(token, true)
	if err != nil {
		return User{}, PasswordReset{}, ErrNotFound
	}
	u, err := s.repo.GetUser(grant.UserID)
	if err != nil {
		return User{}, PasswordReset{}, ErrNotFound
	}
	return u, grant, nil
}

func (s *Service) useLoginGrant(u User, grant PasswordReset) (User, string, string, error) {
	// Deleting comes first: of two clicks at once, only the one that finds it gets in.
	if err := s.repo.DeletePasswordReset(grant.TokenHash); err != nil {
		return User{}, "", "", ErrNotFound
	}
	token, err := s.openSession(u)
	if err != nil {
		return User{}, "", "", err
	}
	return u, token, "", nil
}
