// Package mailer sends the few emails the server needs (T213: email login) over SMTP, with the standard
// library only. It owns the transport and the wording; internal/app decides who may receive what.
//
// Boundary: MAY import stdlib and the QR encoder. MUST NOT import app, httpapi or store.
package mailer

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

// Config is the [smtp] section plus the site's public address.
type Config struct {
	Host, From, User, Pass string
	Port                   int
	// TLS: implicit on port 465, STARTTLS required on any other port. false sends in clear, for a relay on
	// the same machine or private network; the standard library then refuses to send a password unless the
	// host is localhost.
	TLS       bool
	PublicURL string // empty: emails carry a code, no link and no QR
}

// Problem says what keeps this configuration from sending, or "" when it is usable.
func (c Config) Problem() string {
	switch {
	case strings.TrimSpace(c.Host) == "":
		return "smtp.host is empty"
	case strings.TrimSpace(c.From) == "":
		return "smtp.from is empty"
	case c.Port < 1 || c.Port > 65535:
		return "smtp.port is not a valid port"
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return "smtp.from is not an email address"
	}
	if c.PublicURL != "" {
		if u, err := url.Parse(strings.TrimSpace(c.PublicURL)); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "server.public_url is not an http(s) address"
		}
	}
	return ""
}

// Mailer sends through one SMTP server. Safe for concurrent use: each email opens its own connection.
type Mailer struct {
	cfg  Config
	base string      // public origin without a trailing slash, or ""
	site string      // how emails name this server
	tls  *tls.Config // tests inject their own roots
}

// New builds a Mailer; it refuses a configuration that has a Problem.
func New(cfg Config) (*Mailer, error) {
	if p := cfg.Problem(); p != "" {
		return nil, errors.New(p)
	}
	m := &Mailer{cfg: cfg, base: strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/"), site: "TroubaStack",
		tls: &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}}
	// A server known only by its IP address is not named after it: a bare address in the subject and the text is
	// what phishing looks like, to spam filters and to people. The link still carries it.
	if u, err := url.Parse(m.base); err == nil && u.Host != "" && net.ParseIP(u.Hostname()) == nil {
		m.site = u.Host
	}
	return m, nil
}

type content struct {
	Site, Title, Intro, Code, Link, Outro string
	HasQR                                 bool
}

const ignoreLine = "If you did not ask for this, ignore this email. Do not share it with anyone."

// SendLogin sends the login code, plus the link and its QR when the public address is known.
func (m *Mailer) SendLogin(to, username, code, linkPath string) error {
	return m.sendLogin(to, "Your login code for "+m.site, linkPath, content{
		Site: m.site, Title: "Log in to " + m.site,
		Intro: "Log in as @" + username + ". This works once, for 15 minutes.",
		Code:  spaced(code), Outro: ignoreLine,
	})
}

// SendAccountExists is the login email of someone who tried to register with an address that has an account.
func (m *Mailer) SendAccountExists(to, username, code, linkPath string) error {
	return m.sendLogin(to, "You already have an account on "+m.site, linkPath, content{
		Site: m.site, Title: "You already have an account",
		Intro: "This address already belongs to the account @" + username + " on " + m.site + ", so no new one was created. Log in to it here. This works once, for 15 minutes.",
		Code:  spaced(code), Outro: ignoreLine,
	})
}

func (m *Mailer) sendLogin(to, subject, linkPath string, c content) error {
	var png []byte
	if m.base != "" && linkPath != "" {
		c.Link = m.base + linkPath
		q, err := qr.Encode(c.Link, qr.M)
		if err != nil {
			return fmt.Errorf("mailer: qr: %w", err)
		}
		png, c.HasQR = q.PNG(), true
	}
	return m.send(to, subject, c, png)
}

// SendRegister sends the code that creates an account (T215). It shows nothing the visitor typed: anyone can
// have it sent to anyone.
func (m *Mailer) SendRegister(to, code string) error {
	return m.send(to, "Your code to register on "+m.site, content{
		Site: m.site, Title: "Create your account",
		Intro: "Type this code on " + m.site + " to create your account. It works once, for 15 minutes.",
		Code:  spaced(code), Outro: ignoreLine,
	}, nil)
}

// SendAddressInUse answers a registration with an address that an account has but never confirmed.
func (m *Mailer) SendAddressInUse(to, username string, noPasswords bool) error {
	way := "Log in to that account and confirm the address in its profile, or register with another address."
	if noPasswords {
		way = "If the account is yours, ask the person who runs the server for a login link, then confirm the address in its profile. Or register with another address."
	}
	return m.send(to, "This address is already used on "+m.site, content{
		Site: m.site, Title: "This address is already used",
		Intro: "No account was created on " + m.site + ": " + account(username) + " already uses this address, but never confirmed it. " + way,
		Outro: "If you did not ask for this, ignore this email.",
	}, nil)
}

// account names an account in an email to an address nobody has confirmed yet. A username is free text, and
// mail programs turn "name.example" into a link, so anything but a plain word is left out.
func account(username string) string {
	if plainName.MatchString(username) {
		return "the account @" + username
	}
	return "an account"
}

var plainName = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,32}$`)

// SendConfirm sends the code that confirms an address. No link, on purpose (see app/emaillogin.go).
func (m *Mailer) SendConfirm(to, username, code string) error {
	return m.send(to, "Confirm your email address for "+m.site, content{
		Site: m.site, Title: "Confirm your email address",
		Intro: "Type this code in " + account(username) + " on " + m.site + ". It works once, for 15 minutes.",
		Code:  spaced(code), Outro: ignoreLine,
	}, nil)
}

// SendEmailChanged warns an address that no longer gives access to the account.
func (m *Mailer) SendEmailChanged(to, username string) error {
	return m.send(to, "Your email address was changed on "+m.site, content{
		Site: m.site, Title: "Your email address was changed",
		Intro: "The account @" + username + " on " + m.site + " no longer uses this address, so it can no longer log in with it.",
		Outro: "If this was not you, ask a band admin, or whoever runs this server, for help.",
	}, nil)
}

// SendTest is `troubacore test-email`.
func (m *Mailer) SendTest(to string) error {
	return m.send(to, "Test email from "+m.site, content{
		Site: m.site, Title: "It works", Intro: "This server can send emails.",
	}, nil)
}

// spaced prints a code in two halves, easier to copy by eye.
func spaced(code string) string {
	if len(code) != 8 {
		return code
	}
	return code[:4] + " " + code[4:]
}

var htmlTmpl = template.Must(template.New("mail").Parse(`<!DOCTYPE html>
<html lang="en"><body style="margin:0;padding:24px;font-family:sans-serif;font-size:16px;line-height:1.5">
<h1 style="font-size:20px;margin:0 0 12px">{{.Title}}</h1>
<p>{{.Intro}}</p>
{{if .Link}}<p><a href="{{.Link}}" style="display:inline-block;padding:12px 20px;background:#7a3b1d;color:#ffffff;text-decoration:none;border-radius:6px">Log in</a></p>
{{end}}{{if .HasQR}}<p>On another device, scan this with TroubaStage:</p>
<p><img src="cid:qr" alt="QR code of the login link" width="220" height="220"></p>
{{end}}{{if .Code}}<p>{{if .Link}}Or type this code where you asked for this email:{{else}}Your code:{{end}}</p>
<p style="font-size:28px;font-weight:bold;letter-spacing:2px">{{.Code}}</p>
{{end}}{{if .Outro}}<p>{{.Outro}}</p>
{{end}}</body></html>
`))

func plainText(c content) string {
	parts := []string{c.Title, c.Intro}
	if c.Link != "" {
		parts = append(parts, "Log in: "+c.Link)
	}
	if c.Code != "" {
		parts = append(parts, "Code: "+c.Code)
	}
	if c.Outro != "" {
		parts = append(parts, c.Outro)
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// compose builds the MIME message: plain text, and HTML with the QR attached inline. The QR is never a
// remote image: its content is the login link itself.
func (m *Mailer) compose(from, to *mail.Address, subject string, c content, png []byte) ([]byte, error) {
	var html bytes.Buffer
	if err := htmlTmpl.Execute(&html, c); err != nil {
		return nil, err
	}
	var related bytes.Buffer
	rel := multipart.NewWriter(&related)
	if err := addText(rel, "text/html", html.String()); err != nil {
		return nil, err
	}
	if len(png) > 0 {
		w, err := rel.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {"image/png"},
			"Content-Transfer-Encoding": {"base64"},
			"Content-Id":                {"<qr>"},
			"Content-Disposition":       {`inline; filename="login-qr.png"`},
		})
		if err != nil {
			return nil, err
		}
		for enc := base64.StdEncoding.EncodeToString(png); enc != ""; {
			n := min(76, len(enc))
			fmt.Fprintf(w, "%s\r\n", enc[:n])
			enc = enc[n:]
		}
	}
	if err := rel.Close(); err != nil {
		return nil, err
	}

	var body bytes.Buffer
	alt := multipart.NewWriter(&body)
	if err := addText(alt, "text/plain", plainText(c)); err != nil {
		return nil, err
	}
	w, err := alt.CreatePart(textproto.MIMEHeader{
		"Content-Type": {`multipart/related; type="text/html"; boundary="` + rel.Boundary() + `"`},
	})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(related.Bytes()); err != nil {
		return nil, err
	}
	if err := alt.Close(); err != nil {
		return nil, err
	}

	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\n",
		from, to, subject, time.Now().Format(time.RFC1123Z), alt.Boundary(), domainOf(from.Address))
	fmt.Fprintf(&msg, "Auto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", alt.Boundary())
	msg.Write(body.Bytes())
	return msg.Bytes(), nil
}

func addText(mw *multipart.Writer, kind, text string) error {
	w, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {kind + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	q := quotedprintable.NewWriter(w)
	if _, err := q.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n"))); err != nil {
		return err
	}
	return q.Close()
}

func domainOf(addr string) string { return addr[strings.LastIndex(addr, "@")+1:] }

func (m *Mailer) send(to, subject string, c content, png []byte) error {
	from, err := mail.ParseAddress(m.cfg.From)
	if err != nil {
		return fmt.Errorf("mailer: smtp.from: %w", err)
	}
	if from.Name == "" {
		from.Name = "TroubaStack"
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return errors.New("mailer: the recipient is not a valid address")
	}
	msg, err := m.compose(from, &mail.Address{Address: rcpt.Address}, subject, c, png)
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return fmt.Errorf("mailer: connect: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second)) // a stuck server must not hold a goroutine for ever
	implicit := m.cfg.TLS && m.cfg.Port == 465
	if implicit {
		conn = tls.Client(conn, m.tls)
	}
	cl, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		return fmt.Errorf("mailer: greeting: %w", err)
	}
	defer cl.Close()
	if err := cl.Hello(domainOf(from.Address)); err != nil {
		return fmt.Errorf("mailer: hello: %w", err)
	}
	if m.cfg.TLS && !implicit {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("mailer: the SMTP server does not offer STARTTLS (smtp.tls = false sends in clear, for a local relay only)")
		}
		if err := cl.StartTLS(m.tls); err != nil {
			return fmt.Errorf("mailer: starttls: %w", err)
		}
	}
	if m.cfg.User != "" {
		if err := cl.Auth(smtp.PlainAuth("", m.cfg.User, m.cfg.Pass, m.cfg.Host)); err != nil {
			return fmt.Errorf("mailer: login to the SMTP server: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return fmt.Errorf("mailer: sender refused: %w", err)
	}
	if err := cl.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("mailer: recipient refused: %w", err)
	}
	w, err := cl.Data()
	if err != nil {
		return fmt.Errorf("mailer: data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mailer: data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: message refused: %w", err)
	}
	_ = cl.Quit() // delivered already; a rude goodbye is not a failure
	return nil
}
