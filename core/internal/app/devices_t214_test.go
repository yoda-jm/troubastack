package app_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"troubastack/core/internal/app"
	"troubastack/core/internal/app/filerepo"
	"troubastack/core/internal/app/memrepo"
)

const (
	uaFirefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	uaWebView = "Mozilla/5.0 (Linux; Android 13; SM-X200 Build/TP1A.220624.014; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/143.0.0.0 Safari/537.36"
	uaEdge    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0"
)

func login(t *testing.T, svc *app.Service, name, ua string) (app.User, string) {
	t.Helper()
	u, token, err := svc.Login(name, "pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.NoteSessionUse(token, ua); err != nil {
		t.Fatal(err)
	}
	return u, token
}

func devices(t *testing.T, svc *app.Service, u app.User, token string) []app.Device {
	t.Helper()
	d, err := svc.Devices(u.ID, token)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func labels(ds []app.Device) string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Device)
	}
	return strings.Join(out, ", ")
}

func TestDeviceLabels(t *testing.T) {
	for ua, want := range map[string]string{
		uaFirefox: "Firefox on Linux",
		uaWebView: "TroubaStage on SM-X200",
		uaEdge:    "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36":                         "Chrome on Android",
		"Mozilla/5.0 (Linux; Android 13; SAMSUNG SM-X200) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130 Safari/537.36":    "Samsung Internet on SAMSUNG SM-X200",
		"Mozilla/5.0 (Android 14; Mobile; rv:140.0) Gecko/140.0 Firefox/140.0":                                                                    "Firefox on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1": "Safari on iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15":                   "Safari on Mac",
		"ktor-client":           "TroubaStage",
		"curl/8.5.0":            "curl",
		"":                      "",
		"a\x00b‮c\n/1":          "abc",
		strings.Repeat("x", 99): strings.Repeat("x", 60),
	} {
		svc := app.NewService(memrepo.New())
		if _, err := svc.Register("ann", "", "pw", ""); err != nil {
			t.Fatal(err)
		}
		u, token := login(t, svc, "ann", ua)
		if got := labels(devices(t, svc, u, token)); got != want {
			t.Errorf("%q = %q, want %q", ua, got, want)
		}
	}
}

// The app signs in with an HTTP client that does not say what it runs on. Opening Studio in it does; a later browser
// must not rename a session that has a name.
func TestAppSessionGetsItsMachineOnce(t *testing.T) {
	svc := app.NewService(memrepo.New())
	_, _ = svc.Register("ann", "", "pw", "")
	u, token := login(t, svc, "ann", "ktor-client")
	for _, step := range [][2]string{{"ktor-client", "TroubaStage"}, {uaWebView, "TroubaStage on SM-X200"},
		{"ktor-client", "TroubaStage on SM-X200"}, {uaFirefox, "TroubaStage on SM-X200"}} {
		if err := svc.NoteSessionUse(token, step[0]); err != nil {
			t.Fatal(err)
		}
		if got := labels(devices(t, svc, u, token)); got != step[1] {
			t.Fatalf("after %q: %q, want %q", step[0], got, step[1])
		}
	}
}

func TestDevicesListAndDisconnect(t *testing.T) {
	file, err := filerepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, repo := range map[string]app.Repo{"mem": memrepo.New(), "file": file} {
		t.Run(name, func(t *testing.T) {
			now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
			svc := app.NewService(repo).WithClock(func() time.Time { return now })
			_, _ = svc.Register("ann", "", "pw", "")
			_, _ = svc.Register("bob", "", "pw", "")
			ann, tablet := login(t, svc, "ann", uaWebView)
			now = now.Add(time.Minute)
			_, office := login(t, svc, "ann", uaEdge)
			now = now.Add(time.Minute)
			_, laptop := login(t, svc, "ann", uaFirefox)
			bob, bobs := login(t, svc, "bob", uaFirefox)

			list := devices(t, svc, ann, tablet)
			if got := labels(list); got != "TroubaStage on SM-X200, Firefox on Linux, Edge on Windows" {
				t.Fatalf("this device first, then last used first: %s", got)
			}
			if !list[0].Current || list[1].Current || list[2].Current {
				t.Fatalf("current is wrong: %+v", list)
			}
			// Another account's device cannot be ended, nor told apart from one that does not exist.
			if err := svc.DisconnectDevice(bob.ID, list[2].ID); !errors.Is(err, app.ErrNotFound) {
				t.Fatalf("bob on ann's device: %v", err)
			}
			if err := svc.DisconnectDevice(ann.ID, list[2].ID); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.UserForToken(office); !errors.Is(err, app.ErrUnauthorized) {
				t.Fatalf("the disconnected device still works: %v", err)
			}
			// A request that was already under way must not bring it back.
			now = now.Add(48 * time.Hour)
			if err := svc.NoteSessionUse(office, uaEdge); err != nil {
				t.Fatal(err)
			}
			if err := repo.UpdateSession(app.Session{Token: tokenHash(office), UserID: ann.ID}); !errors.Is(err, app.ErrNotFound) {
				t.Fatalf("updating an ended session: %v", err)
			}
			if n := len(devices(t, svc, ann, tablet)); n != 2 {
				t.Fatalf("%d devices, want 2", n)
			}
			if err := svc.DisconnectOtherDevices(ann.ID, tablet); err != nil {
				t.Fatal(err)
			}
			for token, alive := range map[string]bool{tablet: true, laptop: false, bobs: true} {
				if _, err := svc.UserForToken(token); (err == nil) != alive {
					t.Fatalf("after disconnecting the others: alive=%v, err=%v", alive, err)
				}
			}
		})
	}
}

// Sessions opened before T214 keep working, are listed without a name, and get one when used. Using a session writes
// the store once an hour at most, and neither a token nor its hash leaves the server.
func TestOldSessionsAndLastUse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.json")
	repo, err := filerepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	svc := app.NewService(repo).WithClock(clock)
	_, _ = svc.Register("ann", "", "pw", "")
	ann, token, err := svc.Login("ann", "pw") // never noted, like every session before T214
	if err != nil {
		t.Fatal(err)
	}
	read := func() string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if on := read(); strings.Contains(on, "lastSeenAt") || strings.Contains(on, `"device"`) {
		t.Fatal("an unused session should be stored as before T214")
	}
	reopened, err := filerepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc = app.NewService(reopened).WithClock(clock)
	list := devices(t, svc, ann, token)
	if len(list) != 1 || list[0].Device != "" || !list[0].LastSeenAt.IsZero() || !list[0].Current {
		t.Fatalf("old session: %+v", list)
	}
	wire, _ := json.Marshal(list)
	if s := string(wire); strings.Contains(s, "lastSeenAt") || strings.Contains(s, token) || strings.Contains(s, tokenHash(token)) {
		t.Fatalf("on the wire: %s", s)
	}
	note := func() { // use it now
		if err := svc.NoteSessionUse(token, uaFirefox); err != nil {
			t.Fatal(err)
		}
	}
	note()
	first := read()
	now = now.Add(59 * time.Minute)
	note()
	if read() != first {
		t.Fatal("the store was written again within the hour")
	}
	now = now.Add(2 * time.Minute)
	note()
	if d := devices(t, svc, ann, token)[0]; d.Device != "Firefox on Linux" || !d.LastSeenAt.Equal(now) || !d.CreatedAt.Equal(list[0].CreatedAt) || d.ID != list[0].ID {
		t.Fatalf("after use: %+v", d)
	}
	if _, err := svc.UserForToken(token); err != nil {
		t.Fatal(err)
	}
}
