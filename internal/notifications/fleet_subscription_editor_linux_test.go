//go:build linux

package notifications

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/popiposter/xkeen-control/internal/nodes"
)

func TestSubscriptionEditorCombinesPinnedFragmentsAndClaimsConfirmationBeforeApply(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the browser cryptography fixture")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fleet.json")
	pair := fleetAuthority{SchemaVersion: 1, Enabled: true, RouterID: "router-fixture", EditorUserID: 456,
		BotToken: "103:abcdefghijklmnopqrstuvwxyz", OperatorBotID: 102, AllowEdit: true}
	data, _ := json.Marshal(pair)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	pair, _ = readFleetAuthority(path)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, subscriptionEditorKeyFile), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	expires := now + 150
	requestID := strings.Repeat("a", 32)
	source := "https://provider.test/" + strings.Repeat("x", 2026)
	fallback := "https://backups0.test/" + strings.Repeat("y", 2026)
	previews := 0
	var applies atomic.Int32
	finished := make(chan bool, 1)
	hooks := &FleetSubscriptionEditorHooks{
		List: func() ([]nodes.SubscriptionEditorRow, error) { return nil, nil },
		Preview: func(_ context.Context, binding, id, label, url string, backup *string) (nodes.SubscriptionEditorPreview, error) {
			previews++
			if binding == "" || id != "sub-fixture" || label != "Provider" || url != source || backup == nil || *backup != fallback {
				t.Error("transport did not preserve the exact draft")
			}
			return nodes.SubscriptionEditorPreview{Token: "local-preview-fixture", Added: 1, Removed: 1, RuntimeChanged: true}, nil
		},
		Apply: func(_ context.Context, _ string, preview nodes.SubscriptionEditorPreview, acceptMissing bool, authorize func() bool) error {
			applies.Add(1)
			receipt, ok := readFleetQualityReceipt(filepath.Join(dir, subscriptionEditorReceipt))
			finished <- ok && receipt.IssuedAt == now && authorize() && acceptMissing && preview.Token == "local-preview-fixture"
			return nil
		},
		Cancel: func(string, string) {},
	}
	reviewer := fleetReviewer{}
	reviewer.configureSubscriptionEditor(path, pair, hooks, true)
	edit := reviewer.editor
	if edit == nil {
		t.Fatal("configured editor is unavailable")
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(public)
	const browser = `
		import { readFileSync } from 'node:fs';
		import { sealSubscriptionDraft } from "../../telegram/pilot/mini-app/subscription-envelope.js";
		const spki = Uint8Array.from(Buffer.from(process.argv[1], "base64"));
		process.stdout.write(await sealSubscriptionDraft(spki, process.argv[2], Uint8Array.from(readFileSync(0))));
	`
	cmd := exec.Command(node, "--input-type=module", "--eval", browser,
		base64.StdEncoding.EncodeToString(public), hex.EncodeToString(fingerprint[:]))
	cmd.Stdin = strings.NewReader(strings.Join([]string{"1", pair.RouterID, "456", edit.epoch, requestID,
		strconv.FormatInt(expires, 10), "sub-fixture", "Provider", source, "replace", fallback}, "\x00"))
	wire, err := cmd.CombinedOutput()
	if err != nil || len(wire) <= subscriptionEditorChunk {
		t.Fatalf("fixture did not produce two fragments: %v", err)
	}
	update := func(id int64, sender int64, action string, fields map[string]any) botUpdate {
		fields["action"], fields["routerId"], fields["requestId"], fields["epoch"], fields["issuedAt"] =
			action, pair.RouterID, requestID, edit.epoch, now
		message, _ := json.Marshal(fields)
		raw, _ := json.Marshal(map[string]any{"update_id": id, "message": map[string]any{
			"date": now, "text": subscriptionEditPrefix + string(message), "from": map[string]any{"id": sender, "is_bot": true},
			"chat": map[string]any{"id": sender, "type": "private"},
		}})
		var decoded botUpdate
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	first := map[string]any{"expiresAt": expires, "part": 1, "parts": 2, "payload": string(wire[:subscriptionEditorChunk])}
	second := map[string]any{"expiresAt": expires, "part": 2, "parts": 2, "payload": string(wire[subscriptionEditorChunk:])}
	edit.receive(update(1, 999, "preview", first), pair, now)
	edit.receive(update(2, 102, "preview", second), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if previews != 0 {
		t.Fatal("started preview with a foreign or incomplete draft")
	}
	edit.receive(update(3, 102, "preview", first), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if previews != 1 || edit.getResult().State != "preview" || applies.Load() != 0 {
		t.Fatal("prepared subscription was not isolated from apply")
	}
	confirm := map[string]any{"expiresAt": edit.expiresAt, "ref": edit.ref, "acceptMissing": false}
	edit.receive(update(4, 102, "confirm", confirm), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if applies.Load() != 0 {
		t.Fatal("apply did not require missing-member acceptance")
	}
	confirm["acceptMissing"] = true
	edit.receive(update(5, 102, "confirm", confirm), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	select {
	case ok := <-finished:
		if !ok {
			t.Fatal("apply was not pinned to its durable receipt and preview")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("confirm was not dispatched")
	}
	edit.receive(update(6, 102, "confirm", confirm), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if applies.Load() != 1 {
		t.Fatal("confirmation replay dispatched")
	}
}
