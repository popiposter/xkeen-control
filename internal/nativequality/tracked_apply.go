package nativequality

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

var errTrackedApplyRefused = errors.New("remote pool apply admission changed")

// TrackedApplyPreview is private. The fleet sender projects the two ordered
// pools to positions in that snapshot before sending anything to Telegram.
type TrackedApplyPreview struct {
	Ref           string
	Before, After []string
}

type trackedApplyPlan struct {
	preparedRecommendation
	TrackedApplyPreview
	digest, process string
	validUntil      time.Time
}

func (s *Service) PreviewTrackedApply(ctx context.Context, generation uint64) TrackedApplyPreview {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan, err := s.trackedApplyPlanLocked(ctx, generation)
	if err != nil {
		return TrackedApplyPreview{}
	}
	if q, err := quotaState(s.QuotaPath, time.Now(), s.profile().Review().Bytes); err != nil || q.InspectionRequired {
		return TrackedApplyPreview{}
	}
	return plan.TrackedApplyPreview
}

func (s *Service) trackedApplyPlanLocked(ctx context.Context, generation uint64) (trackedApplyPlan, error) {
	var plan trackedApplyPlan
	if generation == 0 || generation != s.trackedGeneration || generation != s.status.Generation ||
		s.trackedResult == nil || s.trackedResult.State != "completed" || s.autoApplying ||
		s.status.InspectionRequired || s.maintenance.Phase != "" || !s.profile().Automatic ||
		s.Editor == nil || s.Reader == nil || s.Jobs == nil || s.Lease == nil || s.Resources == nil ||
		s.Probe == nil || s.Probe.Blocked() {
		return plan, ErrUnavailable
	}
	plan.digest = s.status.Digest
	prepared, err := s.prepareRecommendationLocked(ctx, plan.digest)
	if err != nil {
		return plan, err
	}
	before, _, err := routingPool(prepared.routing, s.Nodes(ctx), prepared.targets)
	if err != nil || len(before) == 0 || len(before) > 6 || !slices.Equal(before, s.status.ActivePool) ||
		len(prepared.selected) > 6 || len(prepared.costs) != len(prepared.selected) {
		return plan, ErrUnavailable
	}
	ranking := s.trackedResult.Ranking
	if len(ranking) != len(prepared.selected) {
		return plan, ErrUnavailable
	}
	for i, entry := range ranking {
		if entry.Tag != prepared.selected[i] {
			return plan, ErrUnavailable
		}
	}
	if sameRecommendation(prepared.routing, prepared.index, prepared.selected, prepared.costs) &&
		observatoryMatchesPool(prepared.observatory, prepared.selected, !s.profile().Constrained) {
		return plan, ErrUnavailable
	}
	plan.preparedRecommendation = prepared
	plan.Before, plan.After = before, prepared.selected
	age := s.stageAge()
	plan.validUntil = s.result.CompletedAt.Add(age)
	if s.result.Sweep {
		for _, candidate := range s.result.Candidates {
			if expiry := candidate.SampledAt.Add(age); expiry.Before(plan.validUntil) {
				plan.validUntil = expiry
			}
		}
	}
	plan.process, err = s.Editor.ReadConfigProcess(ctx)
	if err != nil || plan.process == "" || !s.trackedApplyRuntime(ctx, plan) {
		return trackedApplyPlan{}, ErrUnavailable
	}
	if s.trackedApplyKey == ([32]byte{}) {
		if _, err := rand.Read(s.trackedApplyKey[:]); err != nil {
			return trackedApplyPlan{}, ErrUnavailable
		}
	}
	// No config digest, tag, or process identity leaves the device. The opaque
	// reference changes with the actual candidate, process or measured generation.
	signature, err := json.Marshal([]any{generation, plan.digest, plan.process, plan.Before, plan.After, prepared.costs})
	if err != nil {
		return trackedApplyPlan{}, ErrUnavailable
	}
	mac := hmac.New(sha256.New, s.trackedApplyKey[:])
	_, _ = mac.Write(signature)
	plan.Ref = hex.EncodeToString(mac.Sum(nil)[:16])
	return plan, nil
}

func (s *Service) trackedApplyRuntime(ctx context.Context, plan trackedApplyPlan) bool {
	if ctx.Err() != nil {
		return false
	}
	process, err := s.Editor.ReadConfigProcess(ctx)
	if err != nil || process != plan.process {
		return false
	}
	native := s.Reader.Snapshot(ctx)
	if !native.APIReachable || !native.RoutingReachable || !native.ObservatoryReachable ||
		native.Balancer.Override != "" || !slices.Contains(plan.Before, native.Balancer.NativeSelected) {
		return false
	}
	// Do not present a different configured pool as the running pool. The
	// observed outbound set and native selection must corroborate its members.
	observed := make(map[string]bool, len(plan.Before))
	for _, sample := range native.OutboundHealth {
		if !slices.Contains(plan.Before, sample.Tag) {
			return false
		}
		observed[sample.Tag] = true
	}
	return len(observed) == len(plan.Before) && s.Reader.ProbeReachable(ctx)
}

// StartTrackedApply consumes the exact tracked recommendation. Admission
// returns before the bounded native lifecycle, which has its own readback.
func (s *Service) StartTrackedApply(ctx context.Context, generation uint64, ref string, authorize func() bool) error {
	if ctx.Err() != nil || authorize == nil || !authorize() {
		return ErrUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	check, releaseCheck := context.WithTimeout(ctx, 15*time.Second)
	defer releaseCheck()
	plan, err := s.trackedApplyPlanLocked(check, generation)
	if err != nil || ref != plan.Ref || s.applyAdmission(check) != "" {
		return ErrUnavailable
	}
	path := s.QuotaPath
	if path == "" {
		path = defaultQuotaPath
	}
	unlock, err := acquireQuotaLock(path)
	if err != nil {
		return ErrUnavailable
	}
	now := time.Now().UTC()
	q, err := readQuotaLocked(path, now)
	if err != nil || q.InspectionRequired || check.Err() != nil || !authorize() {
		unlock()
		return ErrUnavailable
	}
	// The same inspection fence as the verified native review survives a
	// crash between Save and verdict. This does not start a new measurement.
	q.InspectionRequired = true
	if err := writeQuotaLocked(path, q); err != nil {
		unlock()
		return ErrUnavailable
	}
	job, cancel := context.WithTimeout(context.WithoutCancel(ctx), 11*time.Minute)
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	s.status.State = "consumed"
	s.trackedApplyGen, s.trackedApplyState = generation, "accepted"
	pool := append([]string(nil), s.pool...)
	go s.runTrackedApply(job, cancel, done, unlock, path, plan, pool, authorize)
	return nil
}

func (s *Service) runTrackedApply(ctx context.Context, cancel context.CancelFunc, done chan struct{}, unlock func(), path string, plan trackedApplyPlan, pool []string, authorize func() bool) {
	defer close(done)
	defer cancel()
	defer unlock()
	guard := func(ctx context.Context) error {
		check, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if !authorize() || s.Probe.Blocked() || !s.trackedApplyRuntime(check, plan) ||
			s.Resources.CheckConflict() != nil || !authorize() || !time.Now().Before(plan.validUntil) || check.Err() != nil {
			return errTrackedApplyRefused
		}
		return nil
	}
	result := s.applyPool(ctx, plan.digest, plan.index, pool, plan.After, plan.costs, false, plan.routing, plan.observatory, s.onApplyJob, guard)
	if settleSweepLocked(path, time.Now().UTC(), !result.inspection, result.state == "applied") != nil {
		result.state, result.reason, result.inspection = "inspection-required", "inspection-fence-unsettled", true
	}
	s.recordPoolApply(result, plan.After)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel = nil
	s.trackedApplyState = result.state
	if result.state == "not-applied" {
		s.trackedApplyState = "failed"
	}
}

func (s *Service) ReadTrackedApply(generation uint64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != 0 && s.trackedApplyGen == generation {
		return s.trackedApplyState
	}
	return "unknown"
}
