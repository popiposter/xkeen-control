package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
)

type fixedResolver struct{ addresses []net.IPAddr }

func (r fixedResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return append([]net.IPAddr(nil), r.addresses...), nil
}

func TestSubscriptionURLAndDestinationSSRFGuards(t *testing.T) {
	for _, rawURL := range []string{
		"http://subscription.example/token",
		"file:///etc/passwd",
		"https://user:password@subscription.example/token",
		"https://subscription.example:bad/token",
	} {
		if err := validateSubscriptionURL(rawURL); err == nil {
			t.Fatalf("unsafe subscription URL accepted: %q", rawURL)
		}
	}
	for _, ip := range []string{
		"0.0.0.1", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.169.254", "172.16.0.1",
		"192.0.0.1", "192.0.0.9", "192.0.2.1", "192.31.196.1", "192.52.193.1", "192.88.99.2",
		"192.168.0.1", "192.175.48.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "64:ff9b::1", "64:ff9b:1::1", "100::1", "100:0:0:1::1",
		"2001::1", "2001:2::1", "2001:db8::1", "2002::1", "3fff::1", "5f00::1", "fc00::1", "fe80::1", "ff02::1",
	} {
		if !blockedDestination(net.ParseIP(ip)) {
			t.Fatalf("reserved destination accepted: %s", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2001:4860:4860::8888", "2606:4700:4700::1111"} {
		if blockedDestination(net.ParseIP(ip)) {
			t.Fatalf("public destination rejected: %s", ip)
		}
	}
	if _, err := (safeDialer{Resolver: fixedResolver{addresses: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}}).DialContext(context.Background(), "tcp", "subscription.example:443"); err == nil {
		t.Fatal("private DNS answer was not rejected")
	}
	if _, err := (safeDialer{Resolver: fixedResolver{addresses: []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}, {IP: net.ParseIP("192.168.1.1")}}}}).DialContext(context.Background(), "tcp", "subscription.example:443"); err == nil {
		t.Fatal("mixed public/private DNS answer was not rejected fail-closed")
	}
}

func TestSubscriptionFetcherNeverUsesAmbientProxyAndReturnsSanitizedErrors(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "https://proxy.example.invalid:8443")
	_, err := (HTTPSubscriptionFetcher{Resolver: fixedResolver{addresses: []net.IPAddr{{IP: net.ParseIP("10.0.0.1")}}}}).Fetch(context.Background(), "https://subscription.example/secret-token")
	if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "subscription.example") {
		t.Fatalf("fetch error was not sanitized: %v", err)
	}
}

type subscriptionFetchFunc func(context.Context, string) ([]byte, error)

func (f subscriptionFetchFunc) Fetch(ctx context.Context, url string) ([]byte, error) {
	return f(ctx, url)
}

func TestSubscriptionFallbackFetchOrder(t *testing.T) {
	const primary, fallback = "https://primary.example/sub", "https://fallback.example/sub"
	for _, tc := range []struct {
		name      string
		primary   string
		fallback  string
		wantCalls []string
		wantErr   error
	}{
		{"primary", "valid", "valid", []string{primary}, nil},
		{"failover", "error", "valid", []string{primary, fallback}, nil},
		{"both fail", "error", "error", []string{primary, fallback}, ErrSubscriptionFetch},
		{"invalid content", "invalid", "valid", []string{primary}, ErrSubscriptionContent},
		{"canceled", "cancel", "valid", []string{primary}, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var calls []string
			fetcher := subscriptionFetchFunc(func(_ context.Context, url string) ([]byte, error) {
				calls = append(calls, url)
				outcome := tc.primary
				if url == fallback {
					outcome = tc.fallback
				}
				switch outcome {
				case "valid":
					return []byte(syntheticProfile), nil
				case "invalid":
					return []byte("<html>sign in</html>"), nil
				case "cancel":
					cancel()
				}
				return nil, errors.New("upstream error")
			})
			profiles, err := fetchSubscriptionProfiles(ctx, fetcher, primary, fallback)
			if !errors.Is(err, tc.wantErr) || !slices.Equal(calls, tc.wantCalls) || err == nil && len(profiles) != 1 {
				t.Fatalf("unexpected refresh result: %v, %d requests, %d profiles", err, len(calls), len(profiles))
			}
		})
	}
}

func TestSubscriptionFallbackPreviewBackupAndAutomaticRefresh(t *testing.T) {
	ctx := context.Background()
	registry := refresherRegistry(t, true)
	sub := registry.Subscriptions[0]
	fallback := "https://fallback.example/private-test"
	primaryAvailable := false
	fetcher := subscriptionFetchFunc(func(_ context.Context, url string) ([]byte, error) {
		if url == fallback || url == sub.URL && primaryAvailable {
			return []byte(syntheticProfile), nil
		}
		return nil, errors.New("provider unavailable")
	})
	manager, store, _ := testManager(t, &registry, fetcher)
	if _, err := manager.PreviewRefreshWithFallback(ctx, "session", sub.ID, "", "", &sub.URL); !errors.Is(err, ErrSubscriptionRejected) {
		t.Fatalf("duplicate URL rejection: %v", err)
	}
	apply := func(value *string) {
		t.Helper()
		preview, err := manager.PreviewRefreshWithFallback(ctx, "session", sub.ID, "", "", value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := manager.Apply(ctx, "session", preview.Token, false); err != nil {
			t.Fatal(err)
		}
	}
	apply(&fallback)
	saved, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := MarshalCanonical(saved)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := ParseCanonical(encoded)
	if err != nil || decoded.Subscriptions[0].FallbackURL != fallback || decoded.Subscriptions[0].URL != sub.URL {
		t.Fatalf("canonical round trip failed: %v", err)
	}
	projection, err := json.Marshal(saved.PublicSubscriptions())
	if err != nil || strings.Contains(string(projection), "private-test") || !strings.Contains(string(projection), `"hasFallback":true`) {
		t.Fatal("fallback projection does not preserve its secret boundary")
	}
	if _, err := manager.PreviewRefresh(ctx, "session", sub.ID, "", ""); err != nil {
		t.Fatalf("saved fallback not used by manual refresh: %v", err)
	}
	if result, err := manager.refreshSavedSubscription(ctx, sub.ID); err != nil || result.LastResult != autoRefreshNoop {
		t.Fatalf("automatic fallback: %v, %v", result, err)
	}
	primaryAvailable = true
	clear := ""
	apply(&clear)
	saved, err = store.Load()
	if err != nil || saved.Subscriptions[0].FallbackURL != "" {
		t.Fatalf("clear fallback failed: %v", err)
	}
}
