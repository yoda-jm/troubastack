// Package config resolves troubacore's runtime configuration from three layers
// (ADR 0004): built-in defaults < INI file < TROUBA_* environment variables. CLI
// flags (currently only --config / --print-default-config) sit above these and are
// handled in the composition root. Loading is called from main.go; every subsystem
// keeps receiving already-resolved values, per ADR 0002 — nothing else reads env.
//
// The knob table below is the single source of truth: it drives both loading and
// the generated example file (`--print-default-config`), so the documented example
// can never drift from the code (a byte-equality test enforces it).
package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/ini.v1"
)

// Config is the fully resolved server configuration. Fields are plain values —
// the composition root reads them directly.
type Config struct {
	Server struct {
		Addr          string // TROUBACORE_ADDR
		SecureCookies bool   // TROUBA_SECURE_COOKIES
		AppsDir       string // TROUBA_APPS_DIR
		PublicURL     string // TROUBA_PUBLIC_URL
	}
	Storage struct {
		AppStore    string // TROUBA_APP_STORE
		Store       string // TROUBA_STORE
		DataDir     string // TROUBA_DATA_DIR
		DatabaseURL string // TROUBA_DATABASE_URL
	}
	MDNS struct {
		Enabled bool   // positive form; inverts TROUBA_NO_MDNS
		Name    string // TROUBA_MDNS_NAME
	}
	Bake struct {
		Pdftoppm    string // TROUBA_PDFTOPPM
		Pdfimages   string // TROUBA_PDFIMAGES
		Pdfinfo     string // TROUBA_PDFINFO
		Node        string // TROUBA_NODE
		CLI         string // TROUBA_BAKE_CLI
		KeepRevs    int    // TROUBA_BAKE_KEEP_REVS
		RenderCache string // TROUBA_RENDER_CACHE (T120 render cache dir; empty ⇒ auto, see bakeConfig)
	}
	Dev struct {
		DieWithParent bool // TROUBA_DIE_WITH_PARENT
	}
	Auth struct {
		EmailLogin    bool // TROUBA_EMAIL_LOGIN (T213)
		PasswordLogin bool // TROUBA_PASSWORD_LOGIN (T216)
	}
	SMTP struct {
		Host string // TROUBA_SMTP_HOST
		Port int    // TROUBA_SMTP_PORT
		From string // TROUBA_SMTP_FROM
		User string // TROUBA_SMTP_USER
		Pass string // TROUBA_SMTP_PASS — a secret: never log it
		TLS  bool   // TROUBA_SMTP_TLS
	}
}

// kind classifies a knob's value type for parsing + rendering.
type kind int

const (
	kindString kind = iota
	kindBool
	// kindBoolInv is a bool whose ENV var uses the NEGATIVE sense (set=1 disables)
	// while the file/struct use the positive sense. Only TROUBA_NO_MDNS.
	kindBoolInv
)

// DefaultBakeCLI is the built-in default for TROUBA_BAKE_CLI: repo-relative, so it works when core
// runs from core/. T128's resolver (cmd/troubacore) treats a value byte-equal to this as "the
// operator did not set it" and searches binary-relative candidates instead — so a bare-binary
// self-hoster works with no env var. Exposed so that comparison has one source of truth.
const DefaultBakeCLI = "../web/bake/dist/cli.js"

// ResolveBakeCLI decides the web/bake worker path (T128). If the operator set the value to anything
// other than DefaultBakeCLI it is used VERBATIM — no search, so an explicit (even wrong) path surfaces
// as itself. Otherwise it searches binary-relative candidates first (so a bare-binary self-hoster
// works with no env var), keeping today's cwd-relative default last; first existing wins, and if none
// exist the last is returned so the eventual error names a concrete path. `exists` is injected for
// testing. Shared by cmd/troubacore's preflight and cmd/mkbaked (A61) so there is ONE resolver, not a
// second hard-coded path.
//
// NB (CFG01): config.Load hands back a value, not its provenance, so an operator who explicitly sets
// the exact default string is indistinguishable from "unset" and gets the search too — a deliberate,
// documented compromise.
func ResolveBakeCLI(configured, exeDir, cwd string, exists func(string) bool) string {
	if configured != DefaultBakeCLI {
		return configured
	}
	candidates := []string{
		filepath.Join(exeDir, "bake", "dist", "cli.js"),
		filepath.Join(exeDir, "..", "web", "bake", "dist", "cli.js"),
		filepath.Join(cwd, "..", "web", "bake", "dist", "cli.js"),
	}
	for _, c := range candidates {
		if exists(c) {
			return c
		}
	}
	return candidates[len(candidates)-1]
}

// knob describes one configuration value: where it lives in the file, which env
// var overrides it, its default (as it appears in the example file), a one-line
// comment, and getter/setters bridging the typed Config.
type knob struct {
	section string
	key     string
	env     string
	kind    kind
	def     string // default rendered in the example file (string form)
	comment string
	get     func(*Config) string  // current value as a string (for tests/debug)
	set     func(*Config, string) // parse+assign a raw string value
}

// knobs is the ordered, authoritative list. Order here IS the example-file order.
var knobs = []knob{
	{"server", "addr", "TROUBACORE_ADDR", kindString, ":8080", "listen address",
		func(c *Config) string { return c.Server.Addr },
		func(c *Config, v string) { c.Server.Addr = v }},
	{"server", "secure_cookies", "TROUBA_SECURE_COOKIES", kindBool, "false", "Secure flag on the session cookie — enable only behind TLS",
		func(c *Config) string { return boolStr(c.Server.SecureCookies) },
		func(c *Config, v string) { c.Server.SecureCookies = parseBool(v) }},
	{"server", "apps_dir", "TROUBA_APPS_DIR", kindString, "", "directory of downloadable native app binaries (OPS02); empty = none. The Docker image sets this to the embedded apps/ dir",
		func(c *Config) string { return c.Server.AppsDir },
		func(c *Config, v string) { c.Server.AppsDir = v }},
	{"server", "public_url", "TROUBA_PUBLIC_URL", kindString, "", "the site's public address, e.g. https://band.example.org — used to print full links from operator commands (reset-password); empty = print the path only. The compose deploy sets it from DOMAIN",
		func(c *Config) string { return c.Server.PublicURL },
		func(c *Config, v string) { c.Server.PublicURL = v }},

	{"storage", "app_store", "TROUBA_APP_STORE", kindString, "mem", "relational backend: mem | file",
		func(c *Config) string { return c.Storage.AppStore },
		func(c *Config, v string) { c.Storage.AppStore = v }},
	{"storage", "store", "TROUBA_STORE", kindString, "file", "annotation store backend: mem | file | git | pg",
		func(c *Config) string { return c.Storage.Store },
		func(c *Config, v string) { c.Storage.Store = v }},
	{"storage", "data_dir", "TROUBA_DATA_DIR", kindString, "./troubadata", "data root (blobs, bakes, file backends)",
		func(c *Config) string { return c.Storage.DataDir },
		func(c *Config, v string) { c.Storage.DataDir = v }},
	{"storage", "database_url", "TROUBA_DATABASE_URL", kindString, "", "Postgres URL (only when store = pg) — may carry credentials, see header",
		func(c *Config) string { return c.Storage.DatabaseURL },
		func(c *Config, v string) { c.Storage.DatabaseURL = v }},

	{"mdns", "enabled", "TROUBA_NO_MDNS", kindBoolInv, "true", "advertise this core on the LAN (_troubacore._tcp); env TROUBA_NO_MDNS=1 disables",
		func(c *Config) string { return boolStr(c.MDNS.Enabled) },
		func(c *Config, v string) { c.MDNS.Enabled = parseBool(v) }},
	{"mdns", "name", "TROUBA_MDNS_NAME", kindString, "", "mDNS instance name (default: the host name)",
		func(c *Config) string { return c.MDNS.Name },
		func(c *Config, v string) { c.MDNS.Name = v }},

	{"bake", "pdftoppm", "TROUBA_PDFTOPPM", kindString, "pdftoppm", "poppler rasteriser binary (found on PATH by default)",
		func(c *Config) string { return c.Bake.Pdftoppm },
		func(c *Config, v string) { c.Bake.Pdftoppm = v }},
	{"bake", "pdfimages", "TROUBA_PDFIMAGES", kindString, "pdfimages", "poppler pdfimages binary (T198 crop native-ppi cap; found on PATH by default)",
		func(c *Config) string { return c.Bake.Pdfimages },
		func(c *Config, v string) { c.Bake.Pdfimages = v }},
	{"bake", "pdfinfo", "TROUBA_PDFINFO", kindString, "pdfinfo", "poppler pdfinfo binary (T199 deskew page-aspect lookup; found on PATH by default)",
		func(c *Config) string { return c.Bake.Pdfinfo },
		func(c *Config, v string) { c.Bake.Pdfinfo = v }},
	{"bake", "node", "TROUBA_NODE", kindString, "node", "Node binary for the web/bake overlay worker",
		func(c *Config) string { return c.Bake.Node },
		func(c *Config, v string) { c.Bake.Node = v }},
	{"bake", "cli", "TROUBA_BAKE_CLI", kindString, DefaultBakeCLI, "web/bake CLI path (unset: searched next to the binary as bake/dist/cli.js, then the repo layout; T128)",
		func(c *Config) string { return c.Bake.CLI },
		func(c *Config, v string) { c.Bake.CLI = v }},
	{"bake", "keep_revs", "TROUBA_BAKE_KEEP_REVS", kindString, "0", "retention: `troubacore gc` keeps only the newest N baked concert revisions per setlist (0 = keep all; a final-locked rev is never pruned)",
		func(c *Config) string { return strconv.Itoa(c.Bake.KeepRevs) },
		func(c *Config, v string) { n, _ := strconv.Atoi(v); c.Bake.KeepRevs = n }},
	{"bake", "render_cache", "TROUBA_RENDER_CACHE", kindString, "", "T120 render-cache dir for baked page rasters + overlays (empty = <data>/rendercache when app_store=file, off for a mem-backed core; empty its contents with `troubacore purge-render-cache`)",
		func(c *Config) string { return c.Bake.RenderCache },
		func(c *Config, v string) { c.Bake.RenderCache = v }},

	{"dev", "die_with_parent", "TROUBA_DIE_WITH_PARENT", kindBool, "false", "dev: exit when the launching parent process dies (set by make dev/run/demo)",
		func(c *Config) string { return boolStr(c.Dev.DieWithParent) },
		func(c *Config, v string) { c.Dev.DieWithParent = parseBool(v) }},

	{"auth", "email_login", "TROUBA_EMAIL_LOGIN", kindBool, "false", "let people log in with a link or code sent to their confirmed email address, beside the password (T213). Needs [smtp]; without a usable one the server warns at boot and does not offer it",
		func(c *Config) string { return boolStr(c.Auth.EmailLogin) },
		func(c *Config, v string) { c.Auth.EmailLogin = parseBool(v) }},
	{"auth", "password_login", "TROUBA_PASSWORD_LOGIN", kindBool, "true", "false = no password at all: people register and log in by email only (T216). Needs email_login and a usable [smtp]. Passwords already set are refused, not erased. If the emails stop arriving, `troubacore login-link <username>` prints a one-time link",
		func(c *Config) string { return boolStr(c.Auth.PasswordLogin) },
		func(c *Config, v string) { c.Auth.PasswordLogin = parseBool(v) }},

	{"smtp", "host", "TROUBA_SMTP_HOST", kindString, "", "SMTP server that sends the emails; check the section with `troubacore test-email <address>`. Filling it turns nothing on by itself (see auth.email_login)",
		func(c *Config) string { return c.SMTP.Host },
		func(c *Config, v string) { c.SMTP.Host = v }},
	{"smtp", "port", "TROUBA_SMTP_PORT", kindString, "587", "SMTP port",
		func(c *Config) string { return strconv.Itoa(c.SMTP.Port) },
		func(c *Config, v string) { n, _ := strconv.Atoi(strings.TrimSpace(v)); c.SMTP.Port = n }},
	{"smtp", "from", "TROUBA_SMTP_FROM", kindString, "", "sender address, e.g. troubastack@example.org",
		func(c *Config) string { return c.SMTP.From },
		func(c *Config, v string) { c.SMTP.From = v }},
	{"smtp", "user", "TROUBA_SMTP_USER", kindString, "", "SMTP user name; empty = no authentication",
		func(c *Config) string { return c.SMTP.User },
		func(c *Config, v string) { c.SMTP.User = v }},
	{"smtp", "pass", "TROUBA_SMTP_PASS", kindString, "", "SMTP password — a secret, see header",
		func(c *Config) string { return c.SMTP.Pass },
		func(c *Config, v string) { c.SMTP.Pass = v }},
	{"smtp", "tls", "TROUBA_SMTP_TLS", kindBool, "true", "encrypt: TLS from the start on port 465, STARTTLS required on any other port. false = clear text, for a relay on this machine or private network only",
		func(c *Config) string { return boolStr(c.SMTP.TLS) },
		func(c *Config, v string) { c.SMTP.TLS = parseBool(v) }},
}

// Default returns the built-in defaults — the bottom precedence layer, and the
// exact behavior when no file and no env vars are present (byte-for-byte today's).
func Default() Config {
	var c Config
	for _, k := range knobs {
		k.set(&c, k.def)
	}
	return c
}

// Load resolves defaults < file < env. If path is "" the default location
// (./troubacore.ini) is tried and a missing file is silently fine. If explicit is
// true (operator passed --config / TROUBA_CONFIG), a missing/unreadable file is a
// fatal startup error — fail loud on operator intent.
func Load(path string, explicit bool) (Config, error) {
	c := Default()

	if path == "" {
		path = "./troubacore.ini"
	}
	if _, err := os.Stat(path); err != nil {
		if explicit {
			return c, fmt.Errorf("config: cannot read %q: %w", path, err)
		}
		// default location, not present → defaults + env only.
	} else {
		f, err := ini.Load(path)
		if err != nil {
			return c, fmt.Errorf("config: parse %q: %w", path, err)
		}
		for _, k := range knobs {
			if sec, err := f.GetSection(k.section); err == nil && sec.HasKey(k.key) {
				k.apply(&c, sec.Key(k.key).String(), path)
			}
		}
	}

	// Env vars override the file. A set-but-empty string env var is treated as
	// unset (matches today's os.Getenv("")==default behavior).
	for _, k := range knobs {
		v, ok := os.LookupEnv(k.env)
		if !ok || v == "" {
			continue
		}
		if k.kind == kindBoolInv {
			// negative-sense env: TROUBA_NO_MDNS=1 → disabled. Preserve today's exact
			// "== 1" semantics (any other value leaves the positive default/file value).
			k.set(&c, boolStr(v != "1"))
			continue
		}
		k.apply(&c, v, k.env)
	}
	return c, nil
}

// apply sets the knob to v, read from source. A yes/no value it does not recognise is ignored with a warning: read as
// "no", a typing mistake would turn off passwords or encryption.
func (k knob) apply(c *Config, v, source string) {
	if (k.kind == kindBool || k.kind == kindBoolInv) && !isBool(v) {
		log.Printf("troubacore: WARNING: %s: %q is neither yes nor no for %s.%s, so it is ignored", source, v, k.section, k.key)
		return
	}
	k.set(c, v)
}

// PrintDefault renders the fully-commented example INI (every knob at its default,
// commented out) — the body of `troubacore --print-default-config`. Deterministic:
// knob order is fixed and a byte-equality test pins the committed example to it.
func PrintDefault() string {
	var b strings.Builder
	b.WriteString(exampleHeader)

	lastSection := ""
	for _, k := range knobs {
		if k.section != lastSection {
			if lastSection != "" {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "[%s]\n", k.section)
			lastSection = k.section
		}
		fmt.Fprintf(&b, "; %s\n", k.comment)
		if k.def == "" {
			// no trailing space after "=" for empty defaults (survives whitespace-
			// stripping editors/hooks, keeping the byte-equality test robust).
			fmt.Fprintf(&b, ";%s =\n", k.key)
		} else {
			fmt.Fprintf(&b, ";%s = %s\n", k.key, k.def)
		}
	}
	return b.String()
}

const exampleHeader = `; troubacore.ini — example configuration (GENERATED, do not hand-edit).
;
; Regenerate with:  troubacore --print-default-config > troubacore.example.ini
; A byte-equality test keeps this file in sync with the code.
;
; Precedence (most specific wins): built-in defaults < this file < TROUBA_* env
; vars < CLI flags. Every key maps 1:1 to an existing TROUBA_* env var, which still
; works as an override. Default file location is ./troubacore.ini (NOT under the
; data dir); override with --config <path> or TROUBA_CONFIG. A missing default file
; is fine; a missing --config file is a startup error.
;
; Every knob below is shown commented-out at its default — uncomment to change.
;
; SECRETS: database_url and smtp.pass may carry credentials. Prefer
; injecting those via the environment (env still wins over this file), and if you
; do put them here, chmod 600 the file.

`

// boolStr / parseBool bridge the ini/string world and Go bools. parseBool accepts
// the common truthy spellings so a hand-edited file is forgiving; env bools with
// negative sense are handled in Load.
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func isBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "0", "false", "no", "off":
		return true
	}
	return false
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
