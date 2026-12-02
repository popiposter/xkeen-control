//go:build linux

package nodes

import (
	"errors"
	"os"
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
