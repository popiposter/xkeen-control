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
