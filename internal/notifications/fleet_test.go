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
	snapshot := fleetSnapshot{
		RouterID: strings.Repeat("x", 24), ObservedAt: observed,
		FleetObservation: FleetObservation{XrayRunning: true, Observatory: true, PoolState: "degraded", Pool: pool, Selected: 6},
		QualityEnabled:   true, QualityEpoch: strings.Repeat("a", 32),
		Quality: &FleetQuality{IssuedAt: observed, FinishedAt: observed, State: "completed",
			Eligible: 8192, Probed: 8192, Measured: 8192, Candidates: candidates},
	}
	wire, err := json.Marshal(snapshot)
	if err != nil || len(fleetPrefix)+len(wire) > fleetLimit {
		t.Fatalf("named snapshot does not fit the wire budget: %d bytes, error %v", len(wire)+len(fleetPrefix), err)
	}
}
