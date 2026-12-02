//go:build linux

package nodes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubscriptionEditorConfirmsTheExactCandidateOnce(t *testing.T) {
	registry := refresherRegistry(t, true)
	manager, store, active := testManager(t, &registry, &fakeFetcher{body: []byte(syntheticProfileTwo)})
	before, err := Render(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, before, 0600); err != nil {
		t.Fatal(err)
	}
	activator := &batchCountingActivator{}
	manager.tx.Activator = activator
	const source = "https://provider.test/secret-fixture"
	preview, err := manager.PreviewSubscriptionEditor(t.Context(), "fleet", "", "Second provider", source, nil)
	if err != nil || preview.Added != 1 || !preview.RuntimeChanged || preview.Unchanged {
		t.Fatalf("unexpected preview: %+v %v", preview, err)
	}
	if saved, _ := store.Load(); len(saved.Subscriptions) != 1 {
		t.Fatal("preview modified the registry")
	}
	allow := func() bool { return true }
	if err := manager.ApplySubscriptionEditor(t.Context(), "elsewhere", preview, false, allow); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("wrong binding: %v", err)
	}
	if err := manager.ApplySubscriptionEditor(t.Context(), "fleet", preview, false, func() bool { return false }); !errors.Is(err, ErrOperationUnavailable) {
		t.Fatalf("revoked authority: %v", err)
	}
	if err := manager.ApplySubscriptionEditor(t.Context(), "fleet", preview, false, allow); err != nil {
		t.Fatal(err)
	}
	if err := manager.ApplySubscriptionEditor(t.Context(), "fleet", preview, false, allow); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("accepted replay: %v", err)
	}
	saved, err := store.Load()
	if err != nil || len(saved.Subscriptions) != 2 || saved.Subscriptions[1].URL != source || activator.restarts != 1 {
		t.Fatalf("subscription did not settle once, error=%v restarts=%d", err, activator.restarts)
	}
}

type editorProofRuntime struct {
	id string
}

func (runtime editorProofRuntime) Snapshot(context.Context) (string, error) { return runtime.id, nil }

func TestSubscriptionEditorIndependentProofNeverRestartsOrAcceptsPendingState(t *testing.T) {
	registry := refresherRegistry(t, true)
	manager, _, active := testManager(t, &registry, nil)
	rendered, err := Render(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, rendered, 0600); err != nil {
		t.Fatal(err)
	}
	activator := &batchCountingActivator{}
	manager.tx.Activator, manager.tx.ConfigDir = activator, filepath.Dir(active)
	runtime := editorProofRuntime{id: strings.Repeat("a", 64)}
	proof, err := manager.SubscriptionEditorSettlementProof(t.Context(), runtime)
	if err != nil || len(proof) != 64 || activator.restarts != 0 {
		t.Fatalf("read-only proof failed: %v restarts=%d", err, activator.restarts)
	}
	other, err := manager.SubscriptionEditorSettlementProof(t.Context(), editorProofRuntime{id: strings.Repeat("b", 64)})
	if err != nil || other == proof {
		t.Fatal("proof did not bind the running process")
	}
	marker := filepath.Join(manager.tx.PreviousDir, ".pending")
	if err := atomicWrite(marker, []byte("node-operation-pending\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SubscriptionEditorSettlementProof(t.Context(), runtime); !errors.Is(err, ErrNodeRecoveryRequired) {
		t.Fatalf("accepted unresolved native state: %v", err)
	}
}

func TestSubscriptionEditorKeepsPrimaryAndChecksNativeDrift(t *testing.T) {
	registry := refresherRegistry(t, true)
	registry.Subscriptions[0].FallbackURL = "https://fallback.test/private-override"
	registry.Subscriptions[0].Name = "fallback.test"
	manager, store, active := testManager(t, &registry, &fakeFetcher{body: []byte(syntheticProfile)})
	before, err := Render(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, before, 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := manager.SubscriptionEditorRows()
	if err != nil || len(rows) != 1 || rows[0].Name != "" || !rows[0].HasFallback {
		t.Fatalf("unsafe subscription inventory: %+v %v", rows, err)
	}
	empty := ""
	subscription := registry.Subscriptions[0]
	preview, err := manager.PreviewSubscriptionEditor(t.Context(), "fleet", subscription.ID, "", "", &empty)
	if err != nil || preview.RuntimeChanged {
		t.Fatalf("fallback metadata preview=%+v err=%v", preview, err)
	}
	if err := os.WriteFile(active, append(append([]byte(nil), before...), ' '), 0600); err != nil {
		t.Fatal(err)
	}
	allow := func() bool { return true }
	if err := manager.ApplySubscriptionEditor(t.Context(), "fleet", preview, false, allow); !errors.Is(err, ErrSubscriptionEditorImpactChanged) {
		t.Fatalf("preview applied after native drift: %v", err)
	}
	preview, err = manager.PreviewSubscriptionEditor(t.Context(), "fleet", subscription.ID, "", "", &empty)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.ApplySubscriptionEditor(t.Context(), "fleet", preview, false, allow); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Load()
	if err != nil || saved.Subscriptions[0].URL != subscription.URL || saved.Subscriptions[0].FallbackURL != "" {
		t.Fatalf("primary was not retained while fallback was cleared: %v", err)
	}
}
