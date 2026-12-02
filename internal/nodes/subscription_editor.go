package nodes

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"unicode/utf8"
)

type SubscriptionEditorRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	HasFallback bool   `json:"hasFallback"`
}

type SubscriptionEditorPreview struct {
	Token          string
	Added          int
	Updated        int
	Removed        int
	RuntimeChanged bool
	Unchanged      bool
	baseDigest     [32]byte
	outbounds      [32]byte
	nativeIdentity string
}

var ErrSubscriptionEditorImpactChanged = errors.New("subscription editor preview impact changed")

func (m *Manager) SubscriptionEditorRows() ([]SubscriptionEditorRow, error) {
	registry, err := m.current()
	if err != nil {
		return nil, err
	}
	private, valid := reportPrivateValues(registry)
	rows := make([]SubscriptionEditorRow, 0, len(registry.Subscriptions))
	for _, subscription := range registry.Subscriptions {
		name := reportDisplayName(subscription.Name, "")
		if !valid || len(name) > 48 || !utf8.ValidString(name) || containsReportPrivateValue(name, private) {
			name = ""
		}
		rows = append(rows, SubscriptionEditorRow{ID: subscription.ID, Name: name, HasFallback: subscription.FallbackURL != ""})
	}
	return rows, nil
}

func (m *Manager) PreviewSubscriptionEditor(ctx context.Context, binding, id, name, url string, fallback *string) (SubscriptionEditorPreview, error) {
	preview, err := m.PreviewRefreshWithFallback(ctx, binding, id, name, url, fallback)
	if err != nil {
		return SubscriptionEditorPreview{}, err
	}
	m.mu.Lock()
	entry, ok := m.previews[preview.Token]
	m.mu.Unlock()
	keep := false
	defer func() {
		if !keep {
			m.Cancel(binding, preview.Token)
		}
	}()
	before, err := m.current()
	if err != nil || !ok || registryDigest(before) != entry.BaseDigest {
		return SubscriptionEditorPreview{}, ErrPreviewStale
	}
	active, exists, err := readOptional(m.tx.ActiveOutboundsPath, MaxLegacyDocument)
	if err != nil || !exists {
		return SubscriptionEditorPreview{}, ErrOperationUnavailable
	}
	rendered, err := RenderNative(active, before, entry.Registry)
	if err != nil {
		return SubscriptionEditorPreview{}, ErrPreviewCandidate
	}
	summary := SubscriptionEditorPreview{
		Token: preview.Token, RuntimeChanged: !nativeDocumentsEqual(active, rendered),
		Unchanged: preview.Noop, baseDigest: entry.BaseDigest, outbounds: sha256.Sum256(active),
	}
	summary.nativeIdentity, err = m.subscriptionEditorNativeIdentity()
	if err != nil {
		return SubscriptionEditorPreview{}, ErrOperationUnavailable
	}
	for _, change := range preview.Changes {
		switch {
		case change.Before == "absent":
			summary.Added++
		case change.After == "removed" || change.After == "stale/missing" && change.Before != "stale/missing":
			summary.Removed++
		default:
			summary.Updated++
		}
	}
	keep = true
	return summary, nil
}

func (m *Manager) ApplySubscriptionEditor(ctx context.Context, binding string, preview SubscriptionEditorPreview, acceptMissing bool, authorize func() bool) error {
	if authorize == nil || !authorize() {
		return ErrOperationUnavailable
	}
	if preview.Removed > 0 && !acceptMissing {
		return ErrMissingAcceptance
	}
	_, err := m.applyPreview(ctx, binding, preview.Token, acceptMissing, func(previous Registry, runtimeChanged bool) error {
		if !authorize() {
			return ErrOperationUnavailable
		}
		if registryDigest(previous) != preview.baseDigest || runtimeChanged != preview.RuntimeChanged {
			return ErrSubscriptionEditorImpactChanged
		}
		active, exists, err := readOptional(m.tx.ActiveOutboundsPath, MaxLegacyDocument)
		identity, identityErr := m.subscriptionEditorNativeIdentity()
		if err != nil || !exists || sha256.Sum256(active) != preview.outbounds ||
			identityErr != nil || identity != preview.nativeIdentity {
			return ErrSubscriptionEditorImpactChanged
		}
		return nil
	})
	return err
}

func (m *Manager) subscriptionEditorNativeIdentity() (string, error) {
	tx := m.tx
	if tx.Activator == nil {
		return "", nil
	}
	if tx.ConfigDir == "" {
		tx.ConfigDir = filepath.Dir(tx.ActiveOutboundsPath)
	}
	return validationIdentity(tx)
}
