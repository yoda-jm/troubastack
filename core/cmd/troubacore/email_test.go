package main

import (
	"testing"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/memrepo"
	"troubastack/core/internal/config"
)

// Filling [smtp] turns nothing on, and asking for email login without a usable [smtp] leaves it off.
func TestEmailLoginNeedsTheSwitchAndAUsableSMTP(t *testing.T) {
	for _, c := range []struct {
		name       string
		on         bool
		host, from string
		want       bool
	}{
		{"nothing set", false, "", "", false},
		{"smtp only", false, "smtp.example.org", "band@example.org", false},
		{"switch only", true, "", "", false},
		{"no sender", true, "smtp.example.org", "", false},
		{"both", true, "smtp.example.org", "band@example.org", true},
	} {
		cfg := config.Default()
		cfg.Auth.EmailLogin, cfg.SMTP.Host, cfg.SMTP.From = c.on, c.host, c.from
		svc := app.NewService(memrepo.New())
		wireEmailLogin(cfg, svc)
		if got := svc.EmailLoginEnabled(); got != c.want || svc.PasswordsOff() {
			t.Errorf("%s: enabled = %v, want %v, passwords off = %v", c.name, got, c.want, svc.PasswordsOff())
		}
		// T216: a mail setup that does not work must not bring passwords back.
		cfg.Auth.PasswordLogin = false
		svc = app.NewService(memrepo.New())
		wireEmailLogin(cfg, svc)
		if got := svc.EmailLoginEnabled(); got != c.want || !svc.PasswordsOff() {
			t.Errorf("%s, no passwords: enabled = %v, want %v, passwords off = %v", c.name, got, c.want, svc.PasswordsOff())
		}
	}
}
