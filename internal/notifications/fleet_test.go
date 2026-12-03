package notifications

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFleetAuthorityRequiresEnabledSeparateNumericPair(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fleet.json")
	const token = "103:abcdefghijklmnopqrstuvwxyz"
	data := `{"schemaVersion":1,"enabled":true,"botToken":"` + token + `","routerId":"home-fixture","operatorBotId":102}`
	for _, invalid := range []string{
		strings.Replace(data, "true", "false", 1),
		strings.Replace(data, ":102}", ":103}", 1),
		strings.Replace(data, "home-fixture", "router.internal", 1),
		strings.TrimSuffix(data, "}") + `,"alias":"extra"}`,
	} {
		if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := readFleetAuthority(path); ok {
			t.Fatal("invalid fleet authority accepted")
		}
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, ok := readFleetAuthority(path); !ok || value.OperatorBotID != 102 || value.RouterID != "home-fixture" {
		t.Fatal("valid paired authority unavailable")
	}
}

func TestFleetSnapshotDropsOldMaintenanceDetailBeforeNewDetail(t *testing.T) {
	var reports []FleetAlert
	for at := int64(8); at > 0; at-- {
		pool := make([]MaintenanceNode, FleetMaxPool)
		for i := range pool {
			pool[i] = MaintenanceNode{FleetName: strings.Repeat("Ф", 36), CountryCode: "FI"}
		}
		report := MaintenanceAlert(MaintenanceReport{FinishedAt: time.Unix(at, 0), Pool: pool}).fleet
		reports = append(reports, report)
	}
	snapshot := fleetSnapshot{RouterID: "home-test", ObservedAt: 8, Alerts: reports}
	wire := encodeFleetSnapshot(snapshot)
	if len(wire) == 0 || len(wire)+len(fleetPrefix) > fleetLimit {
		t.Fatalf("snapshot did not fit: %d bytes", len(wire))
	}
	var decoded fleetSnapshot
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Alerts) != len(reports) || decoded.Alerts[0].Report == nil ||
		decoded.Alerts[len(reports)-1].Report != nil || reports[len(reports)-1].Report == nil {
		t.Fatal("wire budget discarded recent detail, lost summaries, or modified the journal")
	}
}

func TestFullFleetHeartbeatKeepsNewestNightlyReport(t *testing.T) {
	const now = 1_800_000_000
	name := strings.Repeat("Ф", 36)
	members := make([]FleetMember, FleetMaxPool)
	candidates := make([]FleetQualityCandidate, FleetMaxPool)
	nodes := make([]MaintenanceNode, FleetMaxPool)
	for i := range members {
		members[i] = FleetMember{State: "up", RTTMS: 60_000, Name: name, CountryCode: "FI"}
		candidates[i] = FleetQualityCandidate{RTTMS: 60_000, DownloadMbps: 99_999.9, UploadMbps: 99_999.9, Name: name, CountryCode: "FI"}
		nodes[i] = MaintenanceNode{FleetName: name, CountryCode: "FI", RTTMS: 60_000, DownBPS: 1.25e9, UpBPS: 1.25e9, Measured: true}
	}
	newest := MaintenanceAlert(MaintenanceReport{
		StartedAt: time.Unix(now-3600, 0), FinishedAt: time.Unix(now, 0), Pool: nodes,
		Subscriptions: 8192, SubscriptionsUpdated: 8192, SubscriptionsFailed: 8192, ReviewStarted: true,
		Eligible: 8192, Answered: 8192, SpeedTested: 8192, Valid: 8192,
		Geodata: "unavailable", Decision: "insufficient-valid-results", Applied: "inspection-required",
	}).fleet
	alerts := []FleetAlert{newest}
	for i := 1; i < fleetAlertLimit; i++ {
		alerts = append(alerts, FleetAlert{At: now - int64(i), Kind: "maintenance", State: "attention", Valid: 8192, SubscriptionsFailed: 8192})
	}
	epoch := strings.Repeat("a", 32)
	snapshot := fleetSnapshot{
		RouterID: strings.Repeat("z", 24), ObservedAt: now,
		FleetObservation: FleetObservation{XrayRunning: true, Observatory: true, PoolState: "resolved", Pool: members, Selected: 6, Alerts: alerts},
		QualityEnabled:   true, QualityEpoch: epoch,
		Quality:      &FleetQuality{IssuedAt: now - 60, FinishedAt: now, State: "completed", Eligible: 8192, Probed: 8192, Measured: 8192, Candidates: candidates},
		RefreshEpoch: epoch, Refresh: &FleetRefresh{IssuedAt: now - 90, State: "completed", Total: 32, Changed: 10, Unchanged: 10, Deferred: 10, Review: 1, Failed: 1},
		ApplyOffer: &FleetApplyOffer{Ref: epoch, Retained: []int{1, 2, 3, 4, 5, 6}},
		Apply:      &FleetApplyStatus{IssuedAt: now - 30, State: "inspection-required"},
	}
	wire := encodeFleetSnapshot(snapshot)
	var got fleetSnapshot
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	if len(wire)+len(fleetPrefix) > fleetLimit || len(got.Alerts) == 0 || got.Alerts[0].Report == nil ||
		len(got.Alerts[0].Report.Pool) != FleetMaxPool || got.Quality.Candidates[5].Name != name ||
		got.Pool[5].Name != name || got.ApplyOffer.Ref != epoch || *got.Refresh != *snapshot.Refresh || *got.Apply != *snapshot.Apply {
		t.Fatalf("wire budget lost detailed report or fleet action evidence (%d bytes)", len(wire)+len(fleetPrefix))
	}
}

func TestFleetSendPinsNumericRecipientAndHonorsProviderBackoff(t *testing.T) {
	sends := 0
	transport := &telegram{client: &http.Client{Transport: roundTrip(func(request *http.Request) (*http.Response, error) {
		sends++
		var wire struct {
			ChatID int64  `json:"chat_id"`
			Text   string `json:"text"`
		}
		if request.URL.Host != telegramAddress || json.NewDecoder(request.Body).Decode(&wire) != nil ||
			wire.ChatID != 102 || wire.Text != `xkeen-fleet-v1:{"routerId":"home-fixture","observedAt":1800000000,"xrayRunning":true,"observatory":false,"poolState":"unavailable","pool":[],"selected":0}` {
			t.Fatal("fleet request changed the pinned wire contract")
		}
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(
			`{"ok":false,"parameters":{"retry_after":91}}`))}, nil
	})}}
	value := fleetAuthority{BotToken: "103:abcdefghijklmnopqrstuvwxyz", OperatorBotID: 102}
	observation := fleetSnapshot{RouterID: "home-fixture", ObservedAt: 1_800_000_000, FleetObservation: FleetObservation{
		XrayRunning: true, PoolState: "unavailable", Pool: []FleetMember{},
	}}
	if retry := transport.sendFleet(context.Background(), value, observation); retry != 91*time.Second || sends != 1 {
		t.Fatalf("unexpected Telegram backoff: %v, sends=%d", retry, sends)
	}
}

func TestFleetSnapshotFitsWithFullPoolAndQualityIdentities(t *testing.T) {
	pool := make([]FleetMember, FleetMaxPool)
	candidates := make([]FleetQualityCandidate, FleetMaxPool)
	name := strings.Repeat("Ф", 36)
	for i := range pool {
		pool[i] = FleetMember{State: "up", RTTMS: 60_000, Name: name, CountryCode: "FI"}
		candidates[i] = FleetQualityCandidate{RTTMS: 60_000, DownloadMbps: 99_999.9, UploadMbps: 99_999.9, Name: name, CountryCode: "FI"}
	}
	const observed = 1<<53 - 2
	alerts := make([]FleetAlert, fleetAlertLimit)
	for i := range alerts {
		alerts[i] = FleetAlert{At: observed - int64(i), Kind: "maintenance", State: "attention", SubscriptionsFailed: 8192, Valid: 8192}
	}
	snapshot := fleetSnapshot{
		RouterID: strings.Repeat("x", 24), ObservedAt: observed,
		FleetObservation: FleetObservation{XrayRunning: true, Observatory: true, PoolState: "resolved", Pool: pool,
			Selected: 6, Alerts: alerts, PoolTags: []string{"private-native-tag"}},
		QualityEnabled: true, QualityEpoch: strings.Repeat("a", 32),
		Quality: &FleetQuality{IssuedAt: observed, FinishedAt: observed, State: "completed",
			Eligible: 8192, Probed: 8192, Measured: 8192, Candidates: candidates},
		RefreshEpoch: strings.Repeat("a", 32),
		Refresh: &FleetRefresh{IssuedAt: observed, State: "completed", Total: 32,
			Changed: 10, Unchanged: 10, Deferred: 10, Review: 1, Failed: 1},
		ApplyOffer: &FleetApplyOffer{Ref: strings.Repeat("a", 32), Retained: []int{1, 0, 3, 0, 5, 6}},
		Apply:      &FleetApplyStatus{IssuedAt: observed, State: "inspection-required"},
	}
	wire, err := json.Marshal(snapshot)
	if err != nil || len(fleetPrefix)+len(wire) > fleetLimit {
		t.Fatalf("named snapshot does not fit the wire budget: %d bytes, error %v", len(wire)+len(fleetPrefix), err)
	}
	if strings.Contains(string(wire), "private-native-tag") {
		t.Fatal("pool apply offer exposed a native tag")
	}
}

func TestFleetAlertJournalRequiresOptInAndFencesPairChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fleet.json")
	service := NewServiceForTest(filepath.Join(dir, "unconfigured.json"))
	service.fleetAuthorityPath = path
	now := time.Now().UTC()
	configure := func(router string, allow bool) fleetAuthority {
		t.Helper()
		expected := fleetAuthority{
			SchemaVersion: 1, Enabled: true, BotToken: "103:abcdefghijklmnopqrstuvwxyz",
			OperatorBotID: 102, RouterID: router, AllowAlerts: allow,
		}
		wire, err := json.Marshal(expected)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, wire, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := readFleetAuthority(path); !ok {
			t.Fatal("fixture authority was not accepted")
		}
		return expected
	}
	disabled := configure("home-fixture", false)
	_ = service.Send(context.Background(), PanelAlert("0.4.32", strings.Repeat("a", 64), now))
	if got := service.fleetAlerts(disabled); len(got) != 0 {
		t.Fatalf("disabled journal: %v", got)
	}
	enabled := configure("home-fixture", true)
	if got := service.fleetAlerts(enabled); len(got) != 0 {
		t.Fatalf("prior alerts were backfilled: %v", got)
	}
	_ = service.Send(context.Background(), TestAlert())
	_ = service.Send(context.Background(), PanelAlert("0.4.32", strings.Repeat("a", 64), now))
	_ = service.Send(context.Background(), PanelAlert("0.4.32", strings.Repeat("a", 64), now.Add(time.Second)))
	_ = service.SendReport(context.Background(), MaintenanceAlert(MaintenanceReport{
		FinishedAt: now.Add(time.Second), SubscriptionsFailed: 2, Valid: 14, Pool: []MaintenanceNode{{Name: "local-only"}},
	}))
	got := service.fleetAlerts(enabled)
	if len(got) != 2 || got[0].State != "attention" || got[0].SubscriptionsFailed != 2 || got[0].Valid != 14 ||
		got[1].Version != "0.4.32" || got[1].At != now.Unix() {
		t.Fatalf("unexpected projected journal: %v", got)
	}
	newPair := configure("remote-fixture", true)
	if got := service.fleetAlerts(newPair); len(got) != 0 {
		t.Fatalf("new pair received prior journal: %v", got)
	}
	_ = service.SendReport(context.Background(), RecoveryAlert(RecoveryReport{At: now, Replaced: true}))
	got = service.fleetAlerts(newPair)
	if len(got) != 1 || got[0].State != "provisional" {
		t.Fatalf("unexpected recovery alert: %v", got)
	}
}
