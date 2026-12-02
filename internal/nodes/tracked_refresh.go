package nodes

import (
	"context"
	"errors"
	"sort"
	"time"
)

const trackedRefreshWindow = 10 * time.Minute

var errRefreshPanelReview = errors.New("subscription changes require panel review")

// TrackedRefreshStatus is the bounded aggregate of one scheduler batch.
type TrackedRefreshStatus struct {
	State                                               string
	Total, Changed, Unchanged, Deferred, Review, Failed int
}

type trackedRefreshRequest struct {
	generation uint64
	startBy    time.Time
	authorize  func() bool
}

func (r *SubscriptionRefresher) StartTrackedRefresh(ctx context.Context, authorize func() bool) (uint64, error) {
	startBy, bounded := ctx.Deadline()
	if !bounded || ctx.Err() != nil || authorize == nil || !authorize() {
		return 0, errors.New("subscription refresh unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started || r.trackedStatus.State == "queued" || r.trackedStatus.State == "running" {
		return 0, errors.New("subscription refresh busy")
	}
	r.trackedGeneration++
	r.trackedStatus = TrackedRefreshStatus{State: "queued"}
	request := trackedRefreshRequest{r.trackedGeneration, startBy, authorize}
	select {
	case r.tracked <- request:
		return request.generation, nil
	default:
		r.trackedStatus.State = "refused"
		return 0, errors.New("subscription refresh busy")
	}
}

func (r *SubscriptionRefresher) ReadTrackedRefresh(generation uint64) TrackedRefreshStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if generation != r.trackedGeneration || generation == 0 {
		return TrackedRefreshStatus{State: "unknown"}
	}
	return r.trackedStatus
}

func (r *SubscriptionRefresher) runTrackedRefresh(ctx context.Context, request trackedRefreshRequest) {
	update := func(status TrackedRefreshStatus) {
		r.mu.Lock()
		r.trackedStatus = status
		r.mu.Unlock()
	}
	if ctx.Err() != nil || !time.Now().Before(request.startBy) || !request.authorize() ||
		r.reconcile(r.clock()) != nil {
		update(TrackedRefreshStatus{State: "refused"})
		return
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.entries))
	for id, entry := range r.entries {
		if entry.status.state != autoRefreshDisabled {
			ids = append(ids, id)
		}
	}
	r.mu.Unlock()
	sort.Strings(ids)
	progress := TrackedRefreshStatus{State: "running", Total: len(ids)}
	update(progress)
	stopStarting := time.Now().Add(trackedRefreshWindow)
	for i, id := range ids {
		if ctx.Err() != nil {
			progress.State = "unknown"
			update(progress)
			return
		}
		if !time.Now().Before(stopStarting) || !request.authorize() {
			progress.Deferred += len(ids) - i
			break
		}
		// Share the scheduler and transaction without rescheduling an
		// unrestricted background retry in response to a remote request.
		result, err := r.manager.refreshSavedSubscriptionGuarded(ctx, id, request.authorize)
		var classified *automaticRefreshError
		switch {
		case ctx.Err() != nil:
			progress.State = "unknown"
			update(progress)
			return
		case errors.Is(err, errRefreshPanelReview):
			progress.Review++
		case errors.As(err, &classified) && (classified.retryable || classified.disabled):
			progress.Deferred++
		case err != nil:
			progress.Failed++
		case result.LastResult == autoRefreshUpdated:
			progress.Changed++
		default:
			progress.Unchanged++
		}
		update(progress)
	}
	progress.State = "completed"
	update(progress)
}
