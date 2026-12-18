package xkeen

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type rciFixture func(*http.Request) (*http.Response, error)

func (f rciFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLocalRCIReadback(t *testing.T) {
	for _, tc := range []struct {
		name, config, version string
		code                  int
		want                  string
	}{
		{"legacy", "{}", "5.01.C.10.0-0", 200, "ready"},
		{"needs token", "{}", "5.02.C.2.0-0", 200, "required"},
		{"wrong path", `{"rci_token":"synthetic"}`, "5.2.2", 200, "required"},
		{"invalid", `{"xkeen":{"rci_token":"bad token"}}`, "5.2.2", 0, "unknown"},
		{"broken", "{", "5.2.2", 0, "unknown"},
		{"refused", "{}", "", 401, "required"},
		{"expired", `{"xkeen":{"rci_token":"synthetic"}}`, "", 403, "required"},
		{"unavailable", "{}", "", 503, "unavailable"},
		{"redirect", "{}", "", 302, "unavailable"},
		{"bad response", "{}", "unknown", 200, "unknown"},
		{"authorized", `{"xkeen":{"rci_token":"synthetic","policy_name":"custom","policy_full_name":"alternate"}}`, "5.2.2", 200, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Discovery{Root: t.TempDir()}
			path := d.path("opt/etc/xkeen/xkeen.json")
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			result := inspectRCI(context.Background(), d, rciFixture(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.code == 0 || req.Method != "GET" || req.URL.Host != "127.0.0.1:79" || req.URL.Scheme != "http" || req.URL.RawQuery != "" {
					t.Fatal("unexpected request")
				}
				if (req.Header.Get("X-Ndma-Tkn") == "synthetic") != (tc.name == "authorized" || tc.name == "expired") {
					t.Fatal("wrong credential source")
				}
				body := `{"release":"` + tc.version + `"}`
				if req.URL.Path == "/rci/show/ip/policy" {
					body = `{"p":{"description":"CUSTOM","mark":"fff"},"b":{"description":"alternate","mark":16}}`
				} else if req.URL.Path != "/rci/show/version" {
					t.Fatal("unexpected path")
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(body))}, nil
			}))
			if result.Access != tc.want || (tc.want == "ready" && calls != 2) || (tc.code == 401 || tc.code == 403) && calls != 2 {
				t.Fatal(result, calls)
			}
			if tc.name == "authorized" && (result.Policy != "present" || result.Full != "present") {
				t.Fatal(result)
			}
			if tc.name == "legacy" && result.Policy != "missing" {
				t.Fatal(result)
			}
			b, _ := json.Marshal(result)
			if strings.Contains(string(b), "synthetic") || strings.Contains(string(b), "custom") {
				t.Fatal("leaked settings")
			}
		})
	}
}
func TestRCIPolicies(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`[{"description":"XKEEN","mark":"ff"}]`, "present"},
		{`[]`, "missing"}, {`{"status":"error"}`, "unknown"}, {`[{"description":"XKEEN"}]`, "unknown"},
		{`null`, "unknown"}, {`[{"description":"xkeen","mark":"1"},{"description":"xkeen","mark":"2"}]`, "unknown"},
	} {
		normal, _, _ := policyPresence([]byte(c.body), "same", "SAME")
		if normal != c.want {
			t.Fatal(c, normal)
		}
	}
}
func TestSecretAcrossTerminalChunks(t *testing.T) {
	line := "prompt> \"rci_token\": \"synthetic\"\r\nnext> "
	for i := 0; i <= len(line); i++ {
		var f consoleFilter
		got := string(f.clean([]byte(line[:i]))) + string(f.clean([]byte(line[i:])))
		if got != "prompt> \"rci_token\nnext> " {
			t.Fatal("unsafe or lost prompt", i)
		}
	}
}

func TestFreshPolicyRequiresExactScope(t *testing.T) {
	for _, full := range []string{"missing", "unknown", "present"} {
		s := RCIStatus{Access: "ready"}
		body := `[{"description":"XKeen","mark":"ffffad00"}`
		if full == "present" {
			body += `,{"description":"XKEEN_full","mark":"fff01"}`
		}
		if full == "unknown" {
			body += `,{"description":"xkeen_full"}`
		}
		s.Policy, s.Full, s.selectiveMark = policyPresence([]byte(body+"]"), "", "")
		if s.Full != full || s.MatchesFreshPolicy(0xffffad00) != (full == "missing") || s.MatchesFreshPolicy(123) {
			t.Fatal(full)
		}
		b, _ := json.Marshal(s)
		if strings.Contains(string(b), "mark") || strings.Contains(string(b), "Mark") {
			t.Fatal("mark exposed")
		}
	}
}
