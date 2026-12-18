package xkeen

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RCIStatus is the entire public projection. Neither firmware responses nor
// native settings (including policy names) belong in a job receipt or API.
type RCIStatus struct {
	selectiveMark uint32
	Access        string `json:"access"`
	Policy        string `json:"policy,omitempty"`
	Full          string `json:"full,omitempty"`
}

// Fresh setup owns exactly one selective mark. Existing installations may
// legitimately have a second, forced policy.
func (s RCIStatus) MatchesFreshPolicy(mark uint32) bool {
	return s.Access == "ready" && s.Policy == "present" && s.Full == "missing" && mark != 0 && s.selectiveMark == mark
}

func (m *Jobs) supportsRCI() bool {
	d := Discovery{Root: filepath.Dir(m.Binary)}
	data, state := d.read(".xkeen/01_info/01_info_common.sh", maxNativeSource)
	if state == CapabilityMissing && !m.checkInstalled {
		// Before the first dispatcher run the pinned setup tree is still visible.
		data, state = d.read("_xkeen/01_info/01_info_common.sh", maxNativeSource)
	}
	return state == CapabilityAvailable && bytes.Contains(data, []byte("auto_setup_rci_token()")) && bytes.Contains(data, []byte("_rci_probe_needed=1"))
}

// Use the native credential transiently, only for two fixed local readbacks.
// Never follow a redirect, consult proxy variables, or retain an HTTP error.
var localRCI = &http.Transport{DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, MaxConnsPerHost: 2}

func (m *Jobs) RCI(ctx context.Context) RCIStatus {
	if m.rciProbe != nil {
		return m.rciProbe(ctx)
	}
	return inspectRCI(ctx, Discovery{}, localRCI)
}

func inspectRCI(ctx context.Context, d Discovery, transport http.RoundTripper) RCIStatus {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	unknown := RCIStatus{Access: "unknown"}
	var token, normal, full string
	data, state := d.read("opt/etc/xkeen/xkeen.json", maxNativeConfig)
	if state == CapabilityAvailable {
		obj, err := decodeNativeObject(data)
		if err != nil {
			return unknown
		}
		if raw, ok := obj["xkeen"]; ok {
			var settings map[string]json.RawMessage
			if json.Unmarshal(raw, &settings) != nil || settings == nil {
				return unknown
			}
			for key, dst := range map[string]*string{"rci_token": &token, "policy_name": &normal, "policy_full_name": &full} {
				if v, ok := settings[key]; ok && json.Unmarshal(v, dst) != nil {
					return unknown
				}
			}
		}
	} else if state != CapabilityMissing {
		return unknown
	}
	if len(token) > 4096 || !validRCIToken.MatchString(token) {
		return unknown
	}
	get := func(path string) (int, []byte) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:79/rci/show/"+path, nil)
		if err != nil {
			return 0, nil
		}
		if token != "" {
			req.Header.Set("X-Ndma-Tkn", token)
		}
		resp, err := transport.RoundTrip(req)
		if err != nil {
			return 0, nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return resp.StatusCode, nil
		}
		const limit = 128 << 10
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(b) > limit {
			return 0, nil
		}
		return 200, b
	}
	code, b := get("version")
	if code == 401 || code == 403 {
		// Reconfirm a transient authorization error before offering recovery.
		select {
		case <-ctx.Done():
			return unknown
		case <-time.After(150 * time.Millisecond):
		}
		code, b = get("version")
		if code == 401 || code == 403 {
			return RCIStatus{Access: "required"}
		}
	}
	if code != 200 {
		return RCIStatus{Access: "unavailable"}
	}
	var version struct{ Release string }
	if json.Unmarshal(b, &version) != nil {
		return unknown
	}
	parts := strings.Split(version.Release, ".")
	if len(parts) < 3 {
		return unknown
	}
	major, e1 := strconv.Atoi(parts[0])
	minor, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || major < 1 || minor < 0 {
		return unknown
	}
	if token == "" && (major > 5 || major == 5 && minor >= 2) {
		return RCIStatus{Access: "required"}
	}
	result := RCIStatus{Access: "ready", Policy: "unknown", Full: "unknown"}
	code, b = get("ip/policy")
	if code == 401 || code == 403 {
		return RCIStatus{Access: "denied"}
	}
	if code != 200 {
		return RCIStatus{Access: "unavailable"}
	}
	result.Policy, result.Full, result.selectiveMark = policyPresence(b, normal, full)
	if result.Policy == "unknown" && result.Full == "unknown" {
		return unknown
	}
	return result
}

var validRCIToken = regexp.MustCompile(`^[a-zA-Z0-9._~+/=-]*$`)

func policyPresence(b []byte, normal, full string) (string, string, uint32) {
	type policy struct {
		Description *string
		Mark        json.RawMessage
	}
	var policies []policy
	if json.Unmarshal(b, &policies) != nil || policies == nil {
		var object map[string]policy
		if json.Unmarshal(b, &object) != nil || object == nil {
			return "unknown", "unknown", 0
		}
		if _, ok := object["status"]; ok {
			return "unknown", "unknown", 0
		}
		for _, p := range object {
			policies = append(policies, p)
		}
	}
	normalize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return r
		}, s)
	}
	name := func(s, fallback string) string {
		s = strings.TrimSpace(s)
		if s == "" || strings.IndexFunc(s, func(r rune) bool { return r == '|' || r < 32 || r == 127 }) >= 0 {
			return fallback
		}
		return normalize(s)
	}
	normal, full = name(normal, "xkeen"), name(full, "xkeen_full")
	if normal == full {
		normal, full = "xkeen", "xkeen_full"
	}
	presence := func(expected string) (string, uint32) {
		var mark uint64
		for _, p := range policies {
			if p.Description == nil {
				return "unknown", 0
			}
			if normalize(*p.Description) == expected {
				if mark != 0 || !policyMark.Match(p.Mark) {
					return "unknown", 0
				}
				var err error
				mark, err = strconv.ParseUint(strings.Trim(string(p.Mark), `"`), 16, 32)
				if err != nil || mark == 0 {
					return "unknown", 0
				}
			}
		}
		if mark != 0 {
			return "present", uint32(mark)
		}
		return "missing", 0
	}
	selective, mark := presence(normal)
	forced, _ := presence(full)
	return selective, forced, mark
}

var policyMark = regexp.MustCompile(`^(?:"[0-9A-Fa-f]{1,8}"|[0-9]{1,8})$`)

// A failed native token write prints a manual JSON assignment on stderr.
// Recognize the key across arbitrary PTY chunks before releasing any value.
type consoleFilter struct {
	matched int
	hiding  bool
}

func (f *consoleFilter) clean(b []byte) []byte {
	const key = "rci_token"
	out := b[:0]
	for _, c := range b {
		if f.hiding {
			if c != '\n' {
				continue
			}
			f.hiding = false
		}
		out = append(out, c)
		if c == key[f.matched] {
			f.matched++
		} else if c == key[0] {
			f.matched = 1
		} else {
			f.matched = 0
		}
		if f.matched == len(key) {
			f.hiding = true
			f.matched = 0
		}
	}
	return out
}
