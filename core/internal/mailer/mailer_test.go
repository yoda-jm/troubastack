package mailer

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"image/png"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// smtpServer is one SMTP conversation: enough to receive a message and record how it arrived.
type smtpServer struct {
	port      int
	cert      tls.Certificate
	offerTLS  bool // advertise STARTTLS
	rejectTo  bool
	msg       chan string
	encrypted chan bool
}

func startSMTP(t *testing.T, s *smtpServer) *x509.CertPool {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	s.cert = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	s.msg, s.encrypted = make(chan string, 1), make(chan bool, 1)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s.port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		s.serve(c)
	}()
	return pool
}

func (s *smtpServer) serve(c net.Conn) {
	conf := &tls.Config{Certificates: []tls.Certificate{s.cert}}
	secure := false
	r := bufio.NewReader(c)
	say := func(l string) { fmt.Fprintf(c, "%s\r\n", l) }
	say("220 test")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.Fields(line + " .")[0]); cmd {
		case "EHLO":
			say("250-test")
			if s.offerTLS && !secure {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case "STARTTLS":
			say("220 go")
			c = tls.Server(c, conf)
			r, secure = bufio.NewReader(c), true
		case "AUTH":
			say("235 ok")
		case "RCPT":
			if s.rejectTo {
				say("550 no such user")
				continue
			}
			say("250 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			s.encrypted <- secure
			s.msg <- b.String()
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (s *smtpServer) mailer(t *testing.T, pool *x509.CertPool, tlsOn bool, publicURL string) *Mailer {
	t.Helper()
	m, err := New(Config{Host: "127.0.0.1", Port: s.port, From: "Band <band@example.org>", User: "u", Pass: "p", TLS: tlsOn, PublicURL: publicURL})
	if err != nil {
		t.Fatal(err)
	}
	m.tls.RootCAs = pool
	return m
}

// parts flattens a message to content-type → decoded body.
func parts(t *testing.T, raw string) (mail.Header, map[string]string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var walk func(ct string, body io.Reader)
	walk = func(ct string, body io.Reader) {
		_, p, err := mime.ParseMediaType(ct)
		if err != nil {
			t.Fatal(err)
		}
		mr := multipart.NewReader(body, p["boundary"])
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			kind, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if strings.HasPrefix(kind, "multipart/") {
				walk(part.Header.Get("Content-Type"), part)
				continue
			}
			b, _ := io.ReadAll(part) // quoted-printable is decoded by the reader
			if part.Header.Get("Content-Transfer-Encoding") == "base64" {
				if b, err = base64.StdEncoding.DecodeString(strings.ReplaceAll(string(b), "\r\n", "")); err != nil {
					t.Fatal(err)
				}
			}
			out[kind] = string(b)
		}
	}
	walk(msg.Header.Get("Content-Type"), msg.Body)
	return msg.Header, out
}

func TestLoginEmailOverSTARTTLS(t *testing.T) {
	s := &smtpServer{offerTLS: true}
	pool := startSMTP(t, s)
	if err := s.mailer(t, pool, true, "https://band.example.org/").SendLogin("ann@example.org", "<ann>", "12345678", "/login-email/tok"); err != nil {
		t.Fatal(err)
	}
	if !<-s.encrypted {
		t.Fatal("sent in clear")
	}
	h, p := parts(t, <-s.msg)
	if !strings.Contains(h.Get("Subject"), "band.example.org") || h.Get("To") != "<ann@example.org>" {
		t.Fatalf("headers: %v", h)
	}
	for _, kind := range []string{"text/plain", "text/html"} {
		if !strings.Contains(p[kind], "https://band.example.org/login-email/tok") || !strings.Contains(p[kind], "1234 5678") {
			t.Errorf("%s misses the link or the code:\n%s", kind, p[kind])
		}
	}
	if strings.Contains(p["text/html"], "<ann>") || !strings.Contains(p["text/html"], "&lt;ann&gt;") {
		t.Error("the user name is not escaped in the HTML")
	}
	if strings.Contains(p["text/html"], `src="http`) || !strings.Contains(p["text/html"], `src="cid:qr"`) {
		t.Error("the QR must be attached, never loaded from a site")
	}
	if _, err := png.Decode(bytes.NewReader([]byte(p["image/png"]))); err != nil {
		t.Errorf("the QR is not a PNG: %v", err)
	}
}

func TestNoPublicAddressMeansCodeOnly(t *testing.T) {
	s := &smtpServer{offerTLS: true}
	pool := startSMTP(t, s)
	if err := s.mailer(t, pool, true, "").SendLogin("ann@example.org", "ann", "12345678", "/login-email/tok"); err != nil {
		t.Fatal(err)
	}
	_, p := parts(t, <-s.msg)
	if p["image/png"] != "" || strings.Contains(p["text/plain"]+p["text/html"], "login-email") || !strings.Contains(p["text/plain"], "1234 5678") {
		t.Fatalf("want a code, no link, no QR: %v", p["text/plain"])
	}
}

func TestTLSIsNotSilentlyDropped(t *testing.T) {
	s := &smtpServer{} // no STARTTLS on offer
	pool := startSMTP(t, s)
	if err := s.mailer(t, pool, true, "").SendTest("ann@example.org"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v, want a refusal that names STARTTLS", err)
	}
	s = &smtpServer{offerTLS: true}
	startSMTP(t, s)
	if err := s.mailer(t, x509.NewCertPool(), true, "").SendTest("ann@example.org"); err == nil {
		t.Fatal("an untrusted certificate was accepted")
	}
	s = &smtpServer{}
	pool = startSMTP(t, s)
	if err := s.mailer(t, pool, false, "").SendTest("ann@example.org"); err != nil {
		t.Fatalf("clear text to a local relay: %v", err)
	}
}

func TestRefusedRecipientIsReported(t *testing.T) {
	s := &smtpServer{offerTLS: true, rejectTo: true}
	pool := startSMTP(t, s)
	if err := s.mailer(t, pool, true, "").SendTest("ann@example.org"); err == nil || !strings.Contains(err.Error(), "550") {
		t.Fatalf("err = %v, want the server's own words", err)
	}
}

func TestProblem(t *testing.T) {
	ok := Config{Host: "h", Port: 587, From: "a@example.org"}
	if p := ok.Problem(); p != "" {
		t.Fatalf("a usable config has a problem: %s", p)
	}
	for name, mut := range map[string]func(*Config){
		"host": func(c *Config) { c.Host = " " }, "from": func(c *Config) { c.From = "" },
		"from syntax": func(c *Config) { c.From = "nope" }, "port": func(c *Config) { c.Port = 0 },
		"public url": func(c *Config) { c.PublicURL = "band.example.org" },
	} {
		c := ok
		mut(&c)
		if c.Problem() == "" {
			t.Errorf("%s: no problem reported", name)
		}
	}
}

// A server without a name must not put its IP address in what the person reads, except in the link itself.
func TestServerKnownByItsAddressIsNotNamedAfterIt(t *testing.T) {
	for _, base := range []string{"http://192.0.2.8:8080", "http://[2001:db8::1]:8080"} {
		s := &smtpServer{offerTLS: true}
		pool := startSMTP(t, s)
		if err := s.mailer(t, pool, true, base).SendLogin("ann@example.org", "ann", "12345678", "/login-email/tok"); err != nil {
			t.Fatal(err)
		}
		h, p := parts(t, <-s.msg)
		if got := h.Get("Subject"); got != "Your login code for TroubaStack" {
			t.Errorf("%s: subject = %q", base, got)
		}
		text := strings.ReplaceAll(p["text/plain"], base+"/login-email/tok", "LINK")
		if !strings.Contains(text, "LINK") || strings.Contains(text, "192.0.2.8") || strings.Contains(text, "2001:db8") {
			t.Errorf("%s: the address must appear in the link only:\n%s", base, text)
		}
	}
}

func TestSenderIsNamed(t *testing.T) {
	for from, want := range map[string]string{
		"band@example.org":            `"TroubaStack" <band@example.org>`,
		"The Band <band@example.org>": `"The Band" <band@example.org>`,
	} {
		s := &smtpServer{offerTLS: true}
		pool := startSMTP(t, s)
		m := s.mailer(t, pool, true, "")
		m.cfg.From = from
		if err := m.SendTest("ann@example.org"); err != nil {
			t.Fatal(err)
		}
		if h, _ := parts(t, <-s.msg); h.Get("From") != want {
			t.Errorf("From = %q, want %q", h.Get("From"), want)
		}
	}
}

func TestRegistrationEmails(t *testing.T) {
	sent := func(send func(m *Mailer) error) map[string]string {
		t.Helper()
		s := &smtpServer{offerTLS: true}
		if err := send(s.mailer(t, startSMTP(t, s), true, "https://band.example.org")); err != nil {
			t.Fatal(err)
		}
		_, p := parts(t, <-s.msg)
		return p
	}
	p := sent(func(m *Mailer) error { return m.SendRegister("new@example.org", "12345678") })
	if got := p["text/plain"]; !strings.Contains(got, "1234 5678") || strings.Contains(got, "http") {
		t.Fatalf("register: %s", got)
	}
	p = sent(func(m *Mailer) error {
		return m.SendAccountExists("ann@example.org", "ann", "12345678", "/login-email/tok")
	})
	if got := p["text/plain"]; !strings.Contains(got, "@ann") || !strings.Contains(got, "https://band.example.org/login-email/tok") || p["image/png"] == "" {
		t.Fatalf("account exists: %s", got)
	}
	for noPasswords, want := range map[bool]string{false: "Log in to that account", true: "ask the person who runs the server for a login link"} {
		if got := sent(func(m *Mailer) error { return m.SendAddressInUse("ann@example.org", "ann", noPasswords) })["text/plain"]; !strings.Contains(strings.Join(strings.Fields(got), " "), want) {
			t.Fatalf("address in use, no passwords = %v: %s", noPasswords, got)
		}
	}
	// A username is free text: only a plain word is shown to an address nobody has confirmed.
	for name, shown := range map[string]bool{"ann_2": true, "Zo\u00eb": true, "evil.example": false, "win a prize": false, "http://evil": false} {
		for _, send := range []func(m *Mailer) error{
			func(m *Mailer) error { return m.SendAddressInUse("ann@example.org", name, false) },
			func(m *Mailer) error { return m.SendConfirm("ann@example.org", name, "12345678") },
		} {
			if got := sent(send)["text/plain"]; strings.Contains(got, name) != shown {
				t.Errorf("%q shown = %v, want %v: %s", name, !shown, shown, got)
			}
		}
	}
}
