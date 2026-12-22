// TroubaCore Go module.
//
// Dependency rule (I14): core depends only on the contract in proto/ (whose
// generated Go lands under internal/gen). It imports NO sibling client (web,
// app) and contains NO UI.
//
// Stdlib-only on purpose: the scaffold must build offline (net/http embed.FS).
// External deps (Postgres driver, etc.) are added deliberately when the matching
// subsystem is implemented — see docs/design/06-tech-stack.md.
module troubastack/core

go 1.26

require (
	github.com/bufbuild/protocompile v0.14.1
	github.com/go-git/go-git/v5 v5.19.1
	github.com/go-pdf/fpdf v0.9.0
	github.com/gorilla/websocket v1.5.3
	github.com/libp2p/zeroconf/v2 v2.2.0
	golang.org/x/crypto v0.55.0
	google.golang.org/protobuf v1.34.2
	gopkg.in/ini.v1 v1.67.3
	rsc.io/qr v0.2.0
)

require (
	dario.cat/mergo v1.0.0 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/ProtonMail/go-crypto v1.1.6 // indirect
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/cyphar/filepath-securejoin v0.6.1 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.0 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/kevinburke/ssh_config v1.2.0 // indirect
	github.com/klauspost/cpuid/v2 v2.3.0 // indirect
	github.com/miekg/dns v1.1.43 // indirect
	github.com/pjbgf/sha1cd v0.6.0 // indirect
	github.com/sergi/go-diff v1.3.2-0.20230802210424-5b0b94c5c0d3 // indirect
	github.com/skeema/knownhosts v1.3.1 // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	golang.org/x/net v0.58.0 // indirect
	golang.org/x/sync v0.8.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
)
