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

func TestSubscriptionEditorConfirmClockSkewPreservesExactRouterDeadline(t *testing.T) {
	const now = int64(1800000000)
	pair := fleetAuthority{RouterID: "router-fixture", OperatorBotID: 102}
	request, epoch, ref := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	cases := []struct {
		name, action string
		deadline     int64
		want         bool
	}{
		{"confirm five seconds ahead", "confirm", now + subscriptionEditorTTL + 5, true},
		{"confirm more than five seconds ahead", "confirm", now + subscriptionEditorTTL + 6, false},
		{"confirm exact expired deadline", "confirm", now, false},
		{"draft at exact bound", "preview", now + subscriptionEditorTTL, true},
		{"draft cannot extend its deadline", "preview", now + subscriptionEditorTTL + 1, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			fields := map[string]any{
				"routerId": pair.RouterID, "requestId": request, "epoch": epoch, "sequence": 1,
				"issuedAt": now, "expiresAt": test.deadline, "action": test.action,
			}
			if test.action == "confirm" {
				fields["ref"], fields["acceptMissing"] = ref, false
			} else {
				fields["part"], fields["parts"], fields["payload"] = 1, 1, "fragment"
			}
			body, _ := json.Marshal(fields)
			wire, _ := json.Marshal(map[string]any{"update_id": 1, "message": map[string]any{
				"date": now, "text": subscriptionEditPrefix + string(body), "from": map[string]any{"id": 102, "is_bot": true},
				"chat": map[string]any{"id": 102, "type": "private"},
			}})
			var update botUpdate
			if err := json.Unmarshal(wire, &update); err != nil {
				t.Fatal(err)
			}
			if _, ok := parseSubscriptionEditMessage(update, pair, now); ok != test.want {
				t.Fatalf("admission=%t, want %t", ok, test.want)
			}
			if test.action == "confirm" && test.want {
				editor := fleetSubscriptionEditor{epoch: epoch, latestRequestID: request, latestSequence: 1,
					ref: ref, expiresAt: test.deadline - 1, result: subscriptionEditOp{request, "preview"}}
				editor.receive(update, pair, now)
				if editor.confirm != nil {
					t.Fatal("wire allowance extended the actual local preview deadline")
				}
				editor.expiresAt = test.deadline
				editor.receive(update, pair, now)
				if editor.confirm == nil {
					t.Fatal("exact local preview was refused within the wire allowance")
				}
			}
		})
	}
}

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
	var confirmIssuedAt int64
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
			receipt, ok := readSubscriptionEditReceipt(filepath.Join(dir, subscriptionEditorReceipt))
			finished <- ok && receipt.IssuedAt == confirmIssuedAt && receipt.State == "accepted" && receipt.Sequence == 2 &&
				receipt.RequestID == requestID && authorize() && acceptMissing && preview.Token == "local-preview-fixture"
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
		issuedAt := now
		if action == "confirm" {
			issuedAt = confirmIssuedAt
		}
		fields["action"], fields["routerId"], fields["epoch"], fields["issuedAt"] = action, pair.RouterID, edit.epoch, issuedAt
		if _, ok := fields["requestId"]; !ok {
			fields["requestId"] = requestID
		}
		if _, ok := fields["sequence"]; !ok {
			fields["sequence"] = 2
		}
		message, _ := json.Marshal(fields)
		raw, _ := json.Marshal(map[string]any{"update_id": id, "message": map[string]any{
			"date": issuedAt, "text": subscriptionEditPrefix + string(message), "from": map[string]any{"id": sender, "is_bot": true},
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
	late := map[string]any{"expiresAt": expires, "part": 1, "parts": 2, "payload": string(wire[:subscriptionEditorChunk]),
		"requestId": strings.Repeat("c", 32), "sequence": 1}
	edit.receive(update(3, 102, "preview", late), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if previews != 0 {
		t.Fatal("started preview with a foreign or incomplete draft")
	}
	edit.receive(update(4, 102, "preview", first), pair, now)
	edit.dispatch(t.Context(), hooks, true)
	if previews != 1 || edit.getResult().State != "preview" || applies.Load() != 0 {
		t.Fatal("prepared subscription was not isolated from apply")
	}
	confirm := map[string]any{"expiresAt": edit.expiresAt, "ref": edit.ref, "acceptMissing": false}
	confirmIssuedAt = time.Now().Unix()
	edit.receive(update(5, 102, "confirm", confirm), pair, confirmIssuedAt)
	edit.dispatch(t.Context(), hooks, true)
	if applies.Load() != 0 {
		t.Fatal("apply did not require missing-member acceptance")
	}
	confirm["acceptMissing"] = true
	edit.receive(update(6, 102, "confirm", confirm), pair, confirmIssuedAt)
	edit.dispatch(t.Context(), hooks, true)
	select {
	case ok := <-finished:
		if !ok {
			t.Fatal("apply was not pinned to its durable receipt and preview")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("confirm was not dispatched")
	}
	edit.receive(update(7, 102, "confirm", confirm), pair, confirmIssuedAt)
	edit.dispatch(t.Context(), hooks, true)
	if applies.Load() != 1 {
		t.Fatal("confirmation replay dispatched")
	}
}

func TestSubscriptionEditorRecoveryReportsOriginalOperationAcrossEpochs(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	first := strings.Repeat("a", 32)
	second := strings.Repeat("b", 32)
	request := strings.Repeat("c", 32)
	receipt := subscriptionEditReceipt{RouterID: "router-fixture", OperatorBotID: 102, OperatorUserID: 456,
		Epoch: first, RequestID: request, Sequence: 22, IssuedAt: time.Now().Unix(), State: "accepted"}
	data, _ := json.Marshal(receipt)
	if err := os.WriteFile(filepath.Join(dir, subscriptionEditorReceipt), data, 0600); err != nil {
		t.Fatal(err)
	}
	editor := fleetSubscriptionEditor{path: filepath.Join(dir, "fleet.json"), epoch: second,
		pair: fleetAuthority{RouterID: receipt.RouterID, OperatorBotID: 102, EditorUserID: 456}}
	got, checked := editor.recoveryReport()
	if !checked || got == nil || *got != (subscriptionEditRecovery{request, first, 22, "accepted"}) {
		t.Fatalf("interrupted operation lost its epoch: %+v", got)
	}
	if editor.previousConfirmationSettled() {
		t.Fatal("restart allowed a replacement for an unresolved save")
	}
	lock, err := lockQualityReceipt(editor.receiptPath() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if !writeSubscriptionEditorOutcome(editor.receiptPath(), receipt, "saved") ||
		writeSubscriptionEditorOutcome(editor.receiptPath(), receipt, "failed") {
		t.Fatal("terminal receipt did not settle once")
	}
	lock()
	got, checked = editor.recoveryReport()
	if !checked || got == nil || got.Epoch != first || got.State != "saved" || !editor.previousConfirmationSettled() {
		t.Fatalf("terminal readback was lost: %+v", got)
	}
	editor.pair.EditorUserID = 457
	if got, checked := editor.recoveryReport(); got != nil || checked {
		t.Fatal("operation was revealed to a different operator")
	}
}

func TestSubscriptionEditorIndependentReconciliationIsOneShotAndProofBound(t *testing.T) {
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
	e := fleetSubscriptionEditor{path: path, pair: pair}
	if recovery, checked := e.recoveryReport(); recovery != nil || !checked {
		t.Fatal("verified absence was not distinguished from an unreadable receipt")
	}
	gate, err := lockQualityReceipt(e.receiptPath() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if recovery, checked := e.recoveryReport(); recovery != nil || checked {
		t.Error("claimed a negative proof while the receipt writer still held the gate")
	}
	gate()
	sub := subscriptionEditReceipt{RouterID: pair.RouterID, OperatorBotID: pair.OperatorBotID, OperatorUserID: pair.EditorUserID,
		Epoch: strings.Repeat("a", 32), RequestID: strings.Repeat("b", 32), Sequence: 9, IssuedAt: time.Now().Unix(),
		State: "inspection-required"}
	data, _ = json.Marshal(sub)
	if err := os.WriteFile(e.receiptPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	native := "independently-checked-generation"
	verify := func() (string, error) { return native, nil }
	view, err := InspectSubscriptionEditor(path, verify)
	if err != nil || view.RequestID != sub.RequestID || view.State != sub.State || len(view.Proof) != 64 {
		t.Fatalf("bad reconciliation preview: %+v %v", view, err)
	}
	native = "changed"
	if ReconcileSubscriptionEditor(path, sub.RequestID, view.Proof, verify) == nil {
		t.Fatal("accepted a stale independent proof")
	}
	native = "independently-checked-generation"
	lock, err := lockQualityReceipt(e.receiptPath() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if ReconcileSubscriptionEditor(path, sub.RequestID, view.Proof, verify) == nil {
		t.Fatal("reconciled a busy receipt")
	}
	lock()
	if err := ReconcileSubscriptionEditor(path, sub.RequestID, view.Proof, verify); err != nil {
		t.Fatal(err)
	}
	if ReconcileSubscriptionEditor(path, sub.RequestID, view.Proof, verify) == nil {
		t.Fatal("reconciliation was repeated")
	}
	if saved, checked := e.recoveryReport(); !checked || saved.State != "reconciled" || saved.Sequence != sub.Sequence ||
		!e.previousConfirmationSettled() {
		t.Fatalf("reconciliation did not retain the exact disputed operation: %+v", saved)
	}
	if err := os.WriteFile(e.receiptPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if recovery, checked := e.recoveryReport(); recovery != nil || checked {
		t.Fatal("malformed receipt was reported as verified absence")
	}
}
