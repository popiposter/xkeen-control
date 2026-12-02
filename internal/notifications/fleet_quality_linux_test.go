//go:build linux

package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixtureQualityEpoch = "0123456789abcdef0123456789abcdef"

func TestFleetApplyPinsRequestAndPersistsBeforeDispatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	authorityPath, receiptPath := filepath.Join(dir, "fleet.json"), filepath.Join(dir, "apply.json")
	pair := fleetAuthority{SchemaVersion: 1, Enabled: true, BotToken: "103:abcdefghijklmnopqrstuvwxyz", OperatorBotID: 102,
		RouterID: strings.Repeat("x", 24), AllowQuality: true, AllowApply: true}
	data, _ := json.Marshal(pair)
	if err := os.WriteFile(authorityPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pair, _ = readFleetAuthority(authorityPath)
	now := time.Now().Unix()
	ref := strings.Repeat("b", 32)
	body, _ := json.Marshal(fleetQualityRequest{RouterID: pair.RouterID, IssuedAt: now, Epoch: fixtureQualityEpoch, Ref: ref})
	wire, _ := json.Marshal(map[string]any{"update_id": 10, "message": map[string]any{
		"date": now, "text": fleetApplyPrefix + string(body), "from": map[string]any{"id": 102, "is_bot": true},
		"chat": map[string]any{"id": 102, "type": "private"},
	}})
	var update botUpdate
	if err := json.Unmarshal(wire, &update); err != nil {
		t.Fatal(err)
	}
	request, ok := parseFleetRequest(update, pair, now, fleetApplyPrefix)
	if !ok || request.Ref != ref {
		t.Fatal("paired apply request rejected")
	}
	if _, ok := parseFleetRequest(update, pair, now+121, fleetApplyPrefix); ok {
		t.Fatal("stale apply accepted")
	}
	other := pair
	other.RouterID = "another-router"
	if _, ok := parseFleetRequest(update, other, now, fleetApplyPrefix); ok {
		t.Fatal("cross-router apply accepted")
	}
	calls := 0
	hooks := FleetQualityHooks{
		Read: func(uint64) FleetQuality { return FleetQuality{State: "completed"} },
		StartApply: func(_ context.Context, generation uint64, got string, authorize func() bool) error {
			receipt, ok := readFleetQualityReceipt(receiptPath)
			if !ok || receipt.IssuedAt != now || receipt.OperatorBotID != pair.OperatorBotID ||
				generation != 9 || got != ref || !authorize() {
				t.Fatal("apply dispatched before verifying the durable receipt and pinned generation")
			}
			calls++
			return nil
		},
		ReadApply: func(uint64) string { return "applied" },
	}
	first := fleetReviewer{epoch: fixtureQualityEpoch, generation: 9, applyReady: true}
	first.admitApply(t.Context(), authorityPath, receiptPath, pair, request, hooks)
	second := fleetReviewer{epoch: fixtureQualityEpoch, generation: 9, applyReady: true}
	second.admitApply(t.Context(), authorityPath, receiptPath, pair, request, hooks)
	if got := first.applySnapshot(pair, hooks); calls != 1 || got == nil || got.IssuedAt != now || got.State != "applied" {
		t.Fatal("sent a duplicate or lost correlated apply result", calls, got)
	}
}

func TestFleetRefreshPersistsSeparatelyAndDoesNotReplaceRunningGeneration(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	authorityPath, receiptPath := filepath.Join(dir, "fleet.json"), filepath.Join(dir, "refresh.json")
	pair := fleetAuthority{SchemaVersion: 1, Enabled: true, BotToken: "103:abcdefghijklmnopqrstuvwxyz", OperatorBotID: 102,
		RouterID: "home-fixture", AllowRefresh: true}
	data, _ := json.Marshal(pair)
	if err := os.WriteFile(authorityPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pair, ok := readFleetAuthority(authorityPath)
	if !ok {
		t.Fatal("refresh opt-in unavailable")
	}
	now := time.Now().Unix()
	wire := fmt.Sprintf(`{"update_id":10,"message":{"date":%d,"text":"xkeen-subscriptions-v1:{\"routerId\":\"home-fixture\",\"issuedAt\":%d,\"epoch\":\"%s\"}","from":{"id":102,"is_bot":true},"chat":{"id":102,"type":"private"}}}`, now, now, fixtureQualityEpoch)
	var update botUpdate
	if err := json.Unmarshal([]byte(wire), &update); err != nil {
		t.Fatal(err)
	}
	request, ok := parseFleetRequest(update, pair, now, fleetRefreshPrefix)
	if !ok {
		t.Fatal("refresh request rejected")
	}
	if _, ok := parseFleetQualityRequest(update, pair, now); ok {
		t.Fatal("refresh request confused with quality")
	}
	starts := 0
	var allowed func() bool
	hooks := FleetRefreshHooks{
		Start: func(_ context.Context, authorize func() bool) (uint64, error) {
			starts++
			allowed = authorize
			receipt, ok := readFleetQualityReceipt(receiptPath)
			if !ok || receipt.IssuedAt != request.IssuedAt {
				t.Fatal("refresh dispatched before durable receipt")
			}
			return 37, nil
		},
		Read: func(uint64) FleetRefresh { return FleetRefresh{State: "running", Total: 1} },
	}
	r := fleetReviewer{epoch: fixtureQualityEpoch}
	r.admitRefresh(t.Context(), authorityPath, receiptPath, pair, request, hooks)
	result := r.refreshSnapshot(pair, hooks)
	if starts != 1 || allowed == nil || !allowed() || result == nil || result.IssuedAt != now || result.State != "running" {
		t.Fatalf("unexpected admitted refresh: %+v", result)
	}
	replayed := fleetReviewer{epoch: fixtureQualityEpoch}
	replayed.admitRefresh(t.Context(), authorityPath, receiptPath, pair, request, hooks)
	queued := request
	queued.IssuedAt += fleetQualityTTL
	r.admitRefresh(t.Context(), authorityPath, receiptPath, pair, queued, hooks)
	if starts != 1 || r.refresh.generation != 37 || r.refresh.receipt.IssuedAt != now {
		t.Fatal("replay or overlap replaced the running refresh")
	}
	pair.AllowRefresh = false
	data, _ = json.Marshal(pair)
	if err := os.WriteFile(authorityPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if allowed() {
		t.Fatal("queued work retained authority after revocation")
	}
}

func TestFleetQualityPinsRequestAndPersistsBeforeDispatch(t *testing.T) {
	now := time.Now().Unix()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	authorityPath, receiptPath := filepath.Join(dir, "fleet.json"), filepath.Join(dir, "receipt.json")
	pair := fleetAuthority{SchemaVersion: 1, Enabled: true, BotToken: "103:abcdefghijklmnopqrstuvwxyz",
		OperatorBotID: 102, RouterID: "home-fixture", AllowQuality: true}
	data, _ := json.Marshal(pair)
	if err := os.WriteFile(authorityPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pair, configured := readFleetAuthority(authorityPath)
	if !configured {
		t.Fatal("paired authority unavailable")
	}
	wire := fmt.Sprintf(`{"update_id":10,"message":{"date":%d,"text":"xkeen-quality-v1:{\"routerId\":\"home-fixture\",\"issuedAt\":%d,\"epoch\":\"%s\"}","from":{"id":102,"is_bot":true},"chat":{"id":102,"type":"private"}}}`, now, now, fixtureQualityEpoch)
	var update botUpdate
	if err := json.Unmarshal([]byte(wire), &update); err != nil {
		t.Fatal(err)
	}
	request, ok := parseFleetQualityRequest(update, pair, now)
	if !ok {
		t.Fatal("paired request rejected")
	}
	for _, invalid := range []string{
		strings.Replace(wire, "home-fixture", "remote-fixture", 1),
		strings.Replace(wire, "private", "group", 1),
		strings.Replace(wire, `"id":102`, `"id":999`, 1),
		strings.Replace(wire, `"from"`, `"forward_origin":{},"from"`, 1),
	} {
		var update botUpdate
		if err := json.Unmarshal([]byte(invalid), &update); err != nil {
			t.Fatal(err)
		}
		if _, ok := parseFleetQualityRequest(update, pair, now); ok {
			t.Fatal("unpaired or forwarded request accepted")
		}
	}
	if _, ok := parseFleetQualityRequest(update, pair, now+121); ok {
		t.Fatal("stale request accepted")
	}

	starts := 0
	hooks := FleetQualityHooks{Start: func(context.Context) (uint64, error) {
		starts++
		receipt, ok := readFleetQualityReceipt(receiptPath)
		if !ok || receipt.IssuedAt != request.IssuedAt {
			t.Fatal("diagnostic dispatched before durable receipt")
		}
		return 43, nil
	}}
	reviewer := fleetReviewer{epoch: fixtureQualityEpoch}
	reviewer.admit(context.Background(), authorityPath, receiptPath, pair, request, hooks)
	restarted := fleetReviewer{epoch: fixtureQualityEpoch}
	restarted.admit(context.Background(), authorityPath, receiptPath, pair, request, hooks)
	if starts != 1 || reviewer.generation != 43 || restarted.generation != 0 {
		t.Fatal("a restored receipt replayed a diagnostic")
	}
}

func TestFleetQualityDrainsRequestsOnActivationAndReactivation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fleet.json")
	pair := fleetAuthority{
		SchemaVersion: 1, Enabled: true, BotToken: "103:abcdefghijklmnopqrstuvwxyz",
		OperatorBotID: 102, RouterID: "home-fixture", AllowQuality: true,
	}
	data, _ := json.Marshal(pair)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pair, _ = readFleetAuthority(path)
	var offsets []int64
	updateID := 40
	wireEpoch := fixtureQualityEpoch
	emptyDrain := false
	transport := &telegram{client: &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var query struct{ Offset int64 }
		if err := json.NewDecoder(req.Body).Decode(&query); err != nil {
			t.Fatal(err)
		}
		offsets = append(offsets, query.Offset)
		if query.Offset == -1 && emptyDrain {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":[]}`))}, nil
		}
		now := time.Now().Unix()
		wire := fmt.Sprintf(`{"ok":true,"result":[{"update_id":%d,"message":{"date":%d,"text":"xkeen-quality-v1:{\"routerId\":\"home-fixture\",\"issuedAt\":%d,\"epoch\":\"%s\"}","from":{"id":102,"is_bot":true},"chat":{"id":102,"type":"private"}}}]}`, updateID, now, now, wireEpoch)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(wire))}, nil
	})}}
	starts := 0
	hooks := FleetQualityHooks{
		Start: func(context.Context) (uint64, error) { starts++; return 43, nil },
		Read:  func(uint64) FleetQuality { return FleetQuality{State: "rtt"} },
	}
	var reviewer fleetReviewer
	firstEpoch, _ := reviewer.poll(context.Background(), path, pair, transport, hooks)
	if firstEpoch == "" || starts != 0 {
		t.Fatal("initial backlog was dispatched or the drained pairing stayed disabled")
	}
	pair.AllowQuality = false
	if epoch, _ := reviewer.poll(context.Background(), path, pair, transport, hooks); epoch != "" {
		t.Fatal("disabled capability was advertised")
	}
	pair.AllowQuality = true
	emptyDrain = true
	wireEpoch = firstEpoch
	secondEpoch, _ := reviewer.poll(context.Background(), path, pair, transport, hooks)
	if secondEpoch == "" || secondEpoch == firstEpoch || starts != 0 {
		t.Fatal("reactivation did not establish a fresh epoch")
	}
	updateID++
	if epoch, _ := reviewer.poll(context.Background(), path, pair, transport, hooks); epoch != secondEpoch || starts != 0 {
		t.Fatal("delayed request from a revoked epoch was dispatched after an empty drain")
	}
	updateID++
	wireEpoch = secondEpoch
	if epoch, quality := reviewer.poll(context.Background(), path, pair, transport, hooks); epoch != secondEpoch ||
		starts != 1 || quality == nil || quality.State != "rtt" {
		t.Fatal("fresh request was not dispatched after the drain")
	}
	if len(offsets) != 4 || offsets[0] != -1 || offsets[1] != -1 || offsets[2] != 0 || offsets[3] != 42 {
		t.Fatalf("unexpected Telegram offset sequence: %v", offsets)
	}
}
