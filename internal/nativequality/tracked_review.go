package nativequality

import (
	"regexp"
	"time"

	"github.com/popiposter/xkeen-control/internal/c1"
)

func (s *Service) measurementRankingLocked() []RankedNode {
	costs, err := c1.NativeQualityCosts(s.result, s.result.CompletedAt, s.pool)
	if err != nil {
		return nil
	}
	byMatch := make(map[string]float64, len(costs))
	for _, cost := range costs {
		byMatch[cost.Match] = cost.Value
	}
	var ranking []RankedNode
	for i, tag := range s.rankPool(s.result, costs) {
		ranking = append(ranking, RankedNode{Tag: tag, Rank: i + 1, Cost: byMatch["^"+regexp.QuoteMeta(tag)+"$"]})
	}
	return ranking
}

func trackedProgress(status Status) Status {
	return Status{
		Generation: status.Generation, State: status.State, ReviewPhase: status.ReviewPhase,
		TotalEligible: status.TotalEligible, RTTProbed: status.RTTProbed, ValidCount: status.ValidCount,
	}
}

func (s *Service) retainTrackedResultLocked() {
	if s.trackedGeneration == 0 || s.trackedGeneration != s.status.Generation {
		return
	}
	finished := trackedProgress(s.status)
	finished.Progress.CompletedAt = s.status.Progress.CompletedAt
	if finished.Progress.CompletedAt.IsZero() {
		finished.Progress.CompletedAt = time.Now().UTC()
	}
	if finished.State == "completed" {
		finished.Ranking = s.measurementRankingLocked()
		finished.Progress.Candidates = append([]c1.AdaptiveCandidateStatus(nil), s.status.Progress.Candidates...)
	}
	s.trackedResult = &finished
}

// ReadTracked returns progress or the retained terminal result of the one
// explicitly tracked run, even while a later panel or nightly test is active.
func (s *Service) ReadTracked(generation uint64) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation == 0 || generation != s.trackedGeneration {
		return Status{}
	}
	if s.trackedResult != nil {
		finished := *s.trackedResult
		finished.Ranking = append([]RankedNode(nil), finished.Ranking...)
		finished.Progress.Candidates = append([]c1.AdaptiveCandidateStatus(nil), finished.Progress.Candidates...)
		return finished
	}
	if generation == s.status.Generation {
		return trackedProgress(s.status)
	}
	return Status{}
}
