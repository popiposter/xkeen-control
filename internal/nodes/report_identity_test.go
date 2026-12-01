package nodes

import "testing"

func TestReportIdentitiesKeepPrivateValuesAndSubscriptionPolicyLocal(t *testing.T) {
	registry := Registry{Nodes: []Node{
		{ID: "test-first", OutboundTag: "first", Name: "Frankfurt CA12BF", VLESS: VLESS{Host: "germany.fixture.test", ShortID: "ca12bf"}},
		{ID: "test-second", OutboundTag: "second", Name: "Berlin routealias", VLESS: VLESS{ServerName: "routealias"}},
		{ID: "test-third", OutboundTag: "third", Name: "Amsterdam #1", VLESS: VLESS{Host: "turkey.fixture.test"}},
		{ID: "test-fourth", OutboundTag: "fourth", Name: "[AMS] 10 Gbit/s", VLESS: VLESS{Host: "edge.fixture.test", Path: "/"}},
		{ID: "test-fifth", OutboundTag: "fifth", Name: "Edge 7C", VLESS: VLESS{ShortID: "7c"}},
		{ID: "test-sixth", OutboundTag: "sixth", Name: "Node signalkey"},
	}, Subscriptions: []Subscription{{URL: "https://sub.fixture.test/pool?key=signalkey"}}}
	got := registry.reportIdentities([]string{"first", "second", "third", "fourth", "fifth", "sixth"})
	if got["first"] != (ReportIdentity{CountryCode: "DE"}) || got["second"].Name != "" || got["fifth"].Name != "" || got["sixth"].Name != "" {
		t.Fatalf("private node value was not omitted: %+v", got)
	}
	if got["third"] != (ReportIdentity{Name: "Amsterdam #1", CountryCode: "TR"}) ||
		got["fourth"] != (ReportIdentity{Name: "[AMS] 10 Gbit/s", CountryCode: "NL"}) ||
		!subscriptionCountryDisabledByDefault("Amsterdam #1", "turkey.fixture.test") {
		t.Fatalf("country labels crossed into subscription admission: %+v", got)
	}
}

func TestReportIdentitiesProtectSubscriptionURLComponents(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{"Berlin mQ7vK3R9zT2yZsP", "https://sub.fixture.test/feed?mQ7vK3R9zT2yZsP"},
		{"Berlin q7z", "https://sub.fixture.test/q7z"},
		{"Berlin ab7", "https://sub.fixture.test/%61b7/feed"},
		{"Berlin opaque+key", "https://sub.fixture.test/feed?opaque+key"},
		{"Berlin decoded key", "https://sub.fixture.test/feed?decoded%20key"},
		{"Berlin any", "https://sub.fixture.test/feed?key=invalid;opaque"},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			registry := Registry{
				Nodes:         []Node{{ID: "fixture-one", OutboundTag: "first", Name: item.name, VLESS: VLESS{Host: "germany.fixture.test"}}},
				Subscriptions: []Subscription{{URL: "https://sub.fixture.test/feed", FallbackURL: item.source}},
			}
			if got := registry.reportIdentities([]string{"first"})["first"]; got != (ReportIdentity{CountryCode: "DE"}) {
				t.Fatalf("expected the safe country without a name, got %+v", got)
			}
		})
	}
}

func TestReportIdentitiesProtectPrivateTransportRouteComponents(t *testing.T) {
	cases := []struct {
		label   string
		profile VLESS
	}{
		{"Berlin mQ7vK3R9zT2yZsP", VLESS{Network: "xhttp", Path: "/mQ7vK3R9zT2yZsP/stream"}},
		{"Berlin opaque+key", VLESS{Network: "ws", Path: "/stream?opaque+key"}},
		{"Berlin seekkey", VLESS{SpiderX: "/probe/%73eekkey/page"}},
		{"Berlin matrixkey", VLESS{Network: "ws", Path: "/stream;sid=matrixkey"}},
		{"Berlin servicekey", VLESS{Network: "grpc", ServiceName: "route/servicekey"}},
		{"Berlin qz", VLESS{ServerName: "qz"}},
		{"Berlin any", VLESS{SpiderX: "/probe?key=invalid;opaque"}},
	}
	for _, item := range cases {
		t.Run(item.label, func(t *testing.T) {
			// These values belong to a different profile in the same registry.
			registry := Registry{Nodes: []Node{
				{ID: "fixture-one", OutboundTag: "first", Name: item.label, VLESS: VLESS{Host: "germany.fixture.test"}},
				{ID: "fixture-two", OutboundTag: "second", Name: "Second", VLESS: item.profile},
			}}
			if got := registry.reportIdentities([]string{"first"})["first"]; got != (ReportIdentity{CountryCode: "DE"}) {
				t.Fatalf("expected the safe country without a name, got %+v", got)
			}
		})
	}
}

func TestReportIdentitiesPreserveNamesWithSingleCharacterRouteComponents(t *testing.T) {
	registry := Registry{
		Nodes: []Node{
			{ID: "fixture-one", OutboundTag: "first", Name: "Amsterdam #1"},
			{ID: "fixture-two", OutboundTag: "second", Name: "Stockholm #2", VLESS: VLESS{Path: "/a"}},
			{ID: "fixture-three", OutboundTag: "third", Name: "Edge #s"},
			{ID: "fixture-four", OutboundTag: "fourth", Name: "Edge 1"},
		},
		Subscriptions: []Subscription{{URL: "https://sub.fixture.test/s/list?format=1"}},
	}
	got := registry.reportIdentities([]string{"first", "second", "third", "fourth"})
	if got["first"].Name != "Amsterdam #1" || got["second"].Name != "Stockholm #2" ||
		got["third"].Name != "" || got["fourth"].Name != "" {
		t.Fatalf("expected bounded token matching for short routes, got %+v", got)
	}
}
