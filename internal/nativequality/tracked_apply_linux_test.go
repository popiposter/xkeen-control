//go:build linux

package nativequality

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/popiposter/xkeen-control/internal/c1"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func TestTrackedApplyRequiresExactPreviewAndVerifiedNativeOutcome(t *testing.T) {
	for _, mode := range []string{"applied", "override", "config-drift", "runtime-mismatch", "revoke-before-save", "revoke-before-restart", "benchmark-before-restart", "inspection-required"} {
		t.Run(mode, func(t *testing.T) {
			s, _, digest, dir := sweepFixture(t, true)
			s.Probe = c1.NewProbeRouter(nil)
			marker := setupNativeApply(t, s, dir)
			reader := s.Reader.(*sweepReader)
			reader.count = 6
			s.Measurement.(*sweepMeasurement).rttSlow = map[string]bool{"proxy-05": true}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			generation, err := s.StartTracked(ctx)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-s.done:
			case <-ctx.Done():
				t.Fatal("tracked ranking did not finish")
			}
			preview := s.PreviewTrackedApply(ctx, generation)
			if preview.Ref == "" || !slices.Contains(preview.Before, "proxy-05") ||
				slices.Contains(preview.After, "proxy-05") || !slices.Contains(preview.After, "proxy-06") {
				t.Fatal("preview was not bound to the measured replacement", preview, s.ReadTracked(generation))
			}
			if w, err := s.Editor.Workspace(ctx); err != nil || w.Pending != nil || w.Digest != digest {
				t.Fatal("preview changed the workspace", err)
			}
			allow := func() bool { return true }
			if err := s.StartTrackedApply(ctx, generation, strings.Repeat("0", 32), allow); err == nil {
				t.Fatal("foreign preview reference accepted")
			}
			expected := "unknown"
			switch mode {
			case "override":
				reader.mutate = func(snapshot *xrayapi.Snapshot) { snapshot.Balancer.Override = "proxy-00" }
			case "runtime-mismatch":
				reader.mutate = func(snapshot *xrayapi.Snapshot) { snapshot.OutboundHealth = snapshot.OutboundHealth[:5] }
			case "config-drift":
				file := filepath.Join(dir, "05_routing.json")
				original, err := os.ReadFile(file)
				if err != nil || os.WriteFile(file, append(original, '\n'), 0600) != nil {
					t.Fatal("unable to stage synthetic drift", err)
				}
			case "revoke-before-save":
				var calls atomic.Int32
				allow = func() bool { return calls.Add(1) < 3 }
				expected = "refused"
			case "revoke-before-restart":
				var calls atomic.Int32
				allow = func() bool { return calls.Add(1) < 5 }
				expected = "inspection-required"
			case "benchmark-before-restart":
				s.Resources.Conflict = func() (bool, error) {
					_, err := os.Stat(filepath.Join(s.Editor.PreviousDir, "pending.json"))
					if errors.Is(err, os.ErrNotExist) {
						return false, nil
					}
					return err == nil, err
				}
				expected = "inspection-required"
			case "inspection-required":
				reader.failAfterFile = marker
				expected = "inspection-required"
			case "applied":
				expected = "applied"
			}
			err = s.StartTrackedApply(ctx, generation, preview.Ref, allow)
			if expected == "unknown" {
				if err == nil {
					t.Fatal("changed guard allowed a restart")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				select {
				case <-s.done:
				case <-ctx.Done():
					t.Fatal("tracked Apply did not finish")
				}
				if err := s.StartTrackedApply(ctx, generation, preview.Ref, func() bool { return true }); err == nil {
					t.Fatal("the consumed preview replayed")
				}
			}
			if got := s.ReadTrackedApply(generation); got != expected {
				t.Fatalf("outcome = %q, want %q", got, expected)
			}
			commands, err := os.ReadFile(marker)
			if mode == "applied" || mode == "inspection-required" {
				if err != nil || string(commands) != "x" {
					t.Fatal("expected exactly one native restart", err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal("a refused Apply started the native command", err)
			}
			q, err := quotaState(s.QuotaPath, time.Now(), testReviewBytes)
			if err != nil || q.InspectionRequired != (expected == "inspection-required") {
				t.Fatal("unexpected inspection fence", q, err)
			}
		})
	}
}
