package nativequality

import (
	"testing"
	"time"

	"github.com/popiposter/xkeen-control/internal/c1"
)

func TestTrackedTerminalResultSurvivesALaterLocalRun(t *testing.T) {
	finishedAt := time.Unix(1_800_000_000, 0)
	s := &Service{
		trackedGeneration: 43,
		status: Status{
			Generation: 43, State: "completed", RTTProbed: 5, ValidCount: 2,
			Progress: c1.AdaptivePerformanceStatus{CompletedAt: finishedAt,
				Candidates: []c1.AdaptiveCandidateStatus{{Tag: "local-only", Valid: true, DownloadBPS: 10_000_000}}},
		},
	}
	s.retainTrackedResultLocked()
	s.status = Status{Generation: 44, State: "running"}

	got := s.ReadTracked(43)
	if got.State != "completed" || got.ValidCount != 2 || !got.Progress.CompletedAt.Equal(finishedAt) ||
		len(got.Progress.Candidates) != 1 || s.ReadTracked(44).Generation != 0 {
		t.Fatalf("wrong retained terminal state: %+v", got)
	}
	got.Progress.Candidates[0].Tag = "changed"
	if s.ReadTracked(43).Progress.Candidates[0].Tag != "local-only" {
		t.Fatal("the read mutated the retained result")
	}
}
