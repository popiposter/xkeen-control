//go:build linux

package notifications

import (
	"context"
	"encoding/json"
	"fmt"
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
