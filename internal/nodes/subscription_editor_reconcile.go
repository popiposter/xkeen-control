package nodes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

// SubscriptionEditorSettlementProof verifies the current independently usable
// generation. It deliberately cannot declare the interrupted save successful.
// The offline CLI holds the exclusive setup maintenance admission throughout.
func (m *Manager) SubscriptionEditorSettlementProof(ctx context.Context, runtime RecoveryRuntime) (string, error) {
	if m.tx.Activator == nil || runtime == nil || m.tx.ConfigDir == "" ||
		m.tx.ActiveOutboundsPath != filepath.Join(m.tx.ConfigDir, "04_outbounds.json") {
		return "", ErrOperationUnavailable
	}
	stable := func() bool {
		_, err := os.Lstat(filepath.Join(m.recoveryDir(), ".pending"))
		return ctx.Err() == nil && errors.Is(err, os.ErrNotExist) && !recoveryUnsettled(m.recoveryDir()) &&
			(m.beforeCommit == nil || m.beforeCommit(ctx) == nil)
	}
	if !stable() {
		return "", ErrNodeRecoveryRequired
	}
	process, err := runtime.Snapshot(ctx)
	if err != nil || !recoveryHex(process) {
		return "", ErrNodeRecoveryRequired
	}
	tx := m.tx
	tx.PreviousDir = m.recoveryDir()
	initial, err := captureNodeGeneration(tx, nil)
	if err != nil {
		return "", ErrNodeRecoveryRequired
	}
	registry, coherent := coherentRecoveryPair(initial.registry, initial.configs["04_outbounds.json"])
	if !coherent {
		return "", ErrNodeRecoveryRequired
	}
	candidate, err := os.MkdirTemp("", "xkeen-subscription-editor-inspect-")
	if err != nil {
		return "", ErrOperationUnavailable
	}
	defer os.RemoveAll(candidate)
	for name, content := range initial.configs {
		if err := atomicWrite(filepath.Join(candidate, name), content, 0600); err != nil {
			return "", ErrOperationUnavailable
		}
	}
	budget := tx.Budget.normalized()
	validation, cancel := context.WithTimeout(ctx, budget.CandidateValidation)
	err = tx.Activator.ValidateCandidate(validation, candidate)
	cancel()
	if err != nil || tx.Activator.WaitReady(ctx) != nil || tx.Activator.VerifyOutboundTags(ctx, enabledTags(registry)) != nil {
		return "", ErrNodeRecoveryRequired
	}
	final, err := captureNodeGeneration(tx, nil)
	after, processErr := runtime.Snapshot(ctx)
	if err != nil || processErr != nil || final.proof != initial.proof || after != process || !stable() {
		return "", ErrNodeRecoveryRequired
	}
	proof := sha256.New()
	bindRecovery(proof, "subscription-editor-generation", []byte(initial.proof), nil)
	bindRecovery(proof, "subscription-editor-process", []byte(process), nil)
	return hex.EncodeToString(proof.Sum(nil)), nil
}
