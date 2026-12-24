package app

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// Logged-in devices (T214): the caller's own sessions, each named after the browser or app that opened it.
// Only a short label is kept ("Firefox on Linux"), never the User-Agent itself nor an IP address.

// sessionSeenEvery limits how often using a session writes the store.
const sessionSeenEvery = time.Hour

const maxDeviceLen = 60

// Device is one logged-in session as its owner sees it.
type Device struct {
	ID        string    `json:"id"`     // names the session; useless as a credential
	Device    string    `json:"device"` // "" = opened before T214 and not used since
	CreatedAt time.Time `json:"createdAt"`
	// LastSeenAt is right to within an hour. Absent on a session not used since T214.
	LastSeenAt time.Time `json:"lastSeenAt,omitzero"`
	Current    bool      `json:"current"`
}

func sessionPublicID(s Session) string { return hashToken("device:" + s.Token)[:32] }

// NoteSessionUse records that the session behind token was used just now, by userAgent. Call it once the
// token has been checked.
func (s *Service) NoteSessionUse(token, userAgent string) error {
	sess, err := s.repo.GetSession(hashToken(token))
	if err != nil {
		return nil // gone since the check
	}
	device, now := betterDevice(sess.Device, userAgent), s.now().UTC()
	if device == sess.Device && now.Sub(sess.LastSeenAt) < sessionSeenEvery {
		return nil
	}
	sess.Token, sess.Device, sess.LastSeenAt = hashToken(token), device, now
	if err := s.repo.UpdateSession(sess); err != ErrNotFound {
		return err
	}
	return nil
}

// Devices lists the caller's sessions, last used first. currentToken marks the one asking.
func (s *Service) Devices(userID, currentToken string) ([]Device, error) {
	sessions, err := s.repo.SessionsForUser(userID)
	if err != nil {
		return nil, err
	}
	current := hashToken(currentToken)
	out := make([]Device, 0, len(sessions))
	for _, x := range sessions {
		out = append(out, Device{ID: sessionPublicID(x), Device: x.Device, CreatedAt: x.CreatedAt,
			LastSeenAt: x.LastSeenAt, Current: x.Token == current})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Current != b.Current {
			return a.Current
		}
		if !a.LastSeenAt.Equal(b.LastSeenAt) {
			return a.LastSeenAt.After(b.LastSeenAt)
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	return out, nil
}

// DisconnectDevice ends one of the caller's own sessions. ErrNotFound for any other id.
func (s *Service) DisconnectDevice(userID, id string) error {
	sessions, err := s.repo.SessionsForUser(userID)
	if err != nil {
		return err
	}
	for _, x := range sessions {
		if sessionPublicID(x) == id {
			return s.repo.DeleteSession(x.Token)
		}
	}
	return ErrNotFound
}

// DisconnectOtherDevices ends every session of the caller but the one asking.
func (s *Service) DisconnectOtherDevices(userID, currentToken string) error {
	return s.repo.DeleteSessionsForUser(userID, hashToken(currentToken))
}

// ---- device labels ----

const appDevice = "TroubaStage"

// betterDevice keeps the label a session was opened with, unless there is none, or it is the app's own HTTP
// client: that one does not say what it runs on, but the web view the app opens Studio in does.
func betterDevice(have, userAgent string) string {
	if have != "" && have != appDevice {
		return have
	}
	if place := devicePlace(userAgent); have == appDevice && place != "" {
		return cutDevice(appDevice + " on " + place)
	}
	if have == "" {
		return deviceLabel(userAgent)
	}
	return have
}

// deviceLabel names what a User-Agent claims to be. It is a hint for the account's owner, never a check.
func deviceLabel(ua string) string {
	ua = strings.TrimSpace(ua)
	name, place := "", devicePlace(ua)
	switch {
	case strings.HasPrefix(ua, "ktor-client"), strings.HasPrefix(ua, "okhttp/"):
		return appDevice
	case strings.Contains(ua, "; wv)"): // Android web view: Studio inside the app
		name = appDevice
	case strings.Contains(ua, "Edg"): // before Chrome, which Edge and Opera also claim to be
		name = "Edge"
	case strings.Contains(ua, "OPR/"):
		name = "Opera"
	case strings.Contains(ua, "SamsungBrowser/"):
		name = "Samsung Internet"
	case strings.Contains(ua, "Firefox/"), strings.Contains(ua, "FxiOS/"):
		name = "Firefox"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "CriOS/"):
		name = "Chrome"
	case strings.Contains(ua, "Safari/"):
		name = "Safari"
	case strings.HasPrefix(ua, "Mozilla/"):
		name = "Browser"
	default: // a script: its own first word
		name, _, _ = strings.Cut(ua, "/")
	}
	if place != "" {
		name += " on " + place
	}
	return cutDevice(name)
}

var androidModel = regexp.MustCompile(`Android [^;)]*; ([^;)]+)`)

// devicePlace is the machine or system a browser's User-Agent names, or "".
func devicePlace(ua string) string {
	if !strings.HasPrefix(ua, "Mozilla/") {
		return ""
	}
	if m := androidModel.FindStringSubmatch(ua); m != nil {
		model, _, _ := strings.Cut(m[1], " Build/")
		// "K" is what Chrome sends for every phone; Firefox gives "Mobile" or "Tablet" at that place.
		if model = strings.TrimSpace(model); model != "" && model != "K" && model != "wv" && model != "Mobile" &&
			model != "Tablet" && !strings.HasPrefix(model, "rv:") {
			return model
		}
	}
	for _, p := range [][2]string{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"},
		{"CrOS", "ChromeOS"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, p[0]) {
			return p[1]
		}
	}
	return ""
}

// cutDevice keeps a label printable and short: it comes from whoever logged in.
func cutDevice(s string) string {
	r := []rune(strings.Map(func(c rune) rune {
		if c < ' ' || c > '~' {
			return -1
		}
		return c
	}, s))
	if len(r) > maxDeviceLen {
		r = r[:maxDeviceLen]
	}
	return strings.TrimSpace(string(r))
}
