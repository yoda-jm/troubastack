package main

import (
	"fmt"
	"log"
	"os"

	"troubastack/core/internal/app"
	"troubastack/core/internal/config"
	"troubastack/core/internal/mailer"
)

func mailerConfig(cfg config.Config) mailer.Config {
	return mailer.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		User: cfg.SMTP.User, Pass: cfg.SMTP.Pass, TLS: cfg.SMTP.TLS,
		PublicURL: cfg.Server.PublicURL,
	}
}

// wireEmailLogin turns email login on when the operator asked for it and [smtp] is usable. An unusable one
// warns and leaves it off rather than stopping the server. auth.password_login = false holds even then (T216):
// a broken [smtp] must not bring passwords back.
func wireEmailLogin(cfg config.Config, svc *app.Service) {
	defer func() { // whom the operator would leave out, or has left out, without passwords
		if !svc.EmailLoginEnabled() && !svc.PasswordsOff() {
			return
		}
		if n, all, err := svc.WithoutConfirmedEmail(); err == nil && n > 0 {
			log.Printf("troubacore: %d of %d accounts have no confirmed email address: without passwords (auth.password_login = false), each needs a link from `troubacore login-link <username>`", n, all)
		}
	}()
	if !cfg.Auth.PasswordLogin {
		svc.WithoutPasswords()
		defer func() {
			if !svc.EmailLoginEnabled() {
				log.Printf("troubacore: WARNING: this server takes no password (auth.password_login) and offers no email login, so nobody new can log in. Devices already logged in stay so; `troubacore login-link <username>` lets someone in")
			}
		}()
	}
	if !cfg.Auth.EmailLogin {
		return
	}
	m, err := mailer.New(mailerConfig(cfg))
	if err != nil {
		log.Printf("troubacore: WARNING: email login is asked for (auth.email_login) but NOT offered: %v", err)
		return
	}
	if cfg.Server.PublicURL == "" {
		log.Printf("troubacore: email login: server.public_url is empty, so emails carry a code but no link and no QR")
	}
	svc.WithEmailLogin(m)
}

// runTestEmail sends one email with the server's own configuration and prints the exact failure. It reads
// no data and works whether the server runs or not, and before auth.email_login is turned on.
func runTestEmail(args []string) {
	if len(args) != 1 || args[0] == "" {
		log.Fatalf("usage: troubacore test-email <address>")
	}
	cfg, err := config.Load(os.Getenv("TROUBA_CONFIG"), os.Getenv("TROUBA_CONFIG") != "")
	if err != nil {
		log.Fatalf("troubacore: %v", err)
	}
	m, err := mailer.New(mailerConfig(cfg))
	if err != nil {
		log.Fatalf("troubacore: test-email: %v", err)
	}
	if err := m.SendTest(args[0]); err != nil {
		log.Fatalf("troubacore: test-email: %v", err)
	}
	fmt.Printf("The SMTP server accepted the email for %s. Check the inbox, and the spam folder.\n", args[0])
	if !cfg.Auth.EmailLogin {
		fmt.Println("Email login itself is off: set auth.email_login = true (TROUBA_EMAIL_LOGIN=true) and restart.")
	}
}
