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
	wire := fmt.Sprintf(`{"update_id":10,"message":{"date":%d,"text":"xkeen-quality-v1:{\"routerId\":\"home-fixture\",\"issuedAt\":%d}","from":{"id":102,"is_bot":true},"chat":{"id":102,"type":"private"}}}`, now, now)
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
	var reviewer fleetReviewer
	reviewer.admit(context.Background(), authorityPath, receiptPath, pair, request, hooks)
	var restarted fleetReviewer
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
	transport := &telegram{client: &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		var query struct{ Offset int64 }
		if err := json.NewDecoder(req.Body).Decode(&query); err != nil {
			t.Fatal(err)
		}
		offsets = append(offsets, query.Offset)
		now := time.Now().Unix()
		wire := fmt.Sprintf(`{"ok":true,"result":[{"update_id":%d,"message":{"date":%d,"text":"xkeen-quality-v1:{\"routerId\":\"home-fixture\",\"issuedAt\":%d}","from":{"id":102,"is_bot":true},"chat":{"id":102,"type":"private"}}}]}`, updateID, now, now)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(wire))}, nil
	})}}
	starts := 0
	hooks := FleetQualityHooks{
		Start: func(context.Context) (uint64, error) { starts++; return 43, nil },
		Read:  func(uint64) FleetQuality { return FleetQuality{State: "rtt"} },
	}
	var reviewer fleetReviewer
	if enabled, _ := reviewer.poll(context.Background(), path, pair, transport, hooks); !enabled || starts != 0 {
		t.Fatal("initial backlog was dispatched or the drained pairing stayed disabled")
	}
	pair.AllowQuality = false
	if enabled, _ := reviewer.poll(context.Background(), path, pair, transport, hooks); enabled {
		t.Fatal("disabled capability was advertised")
	}
	pair.AllowQuality = true
	updateID++
	if enabled, _ := reviewer.poll(context.Background(), path, pair, transport, hooks); !enabled || starts != 0 {
		t.Fatal("revoked backlog was dispatched on reactivation")
	}
	updateID++
	if enabled, quality := reviewer.poll(context.Background(), path, pair, transport, hooks); !enabled ||
		starts != 1 || quality == nil || quality.State != "rtt" {
		t.Fatal("fresh request was not dispatched after the drain")
	}
	if len(offsets) != 3 || offsets[0] != -1 || offsets[1] != -1 || offsets[2] != 42 {
		t.Fatalf("unexpected Telegram offset sequence: %v", offsets)
	}
}
