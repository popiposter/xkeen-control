package nodes

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"time"
)

const trackedRefreshWindow = 10 * time.Minute

var errRefreshPoolReview = errors.New("subscription requires pool review")

// TrackedRefreshStatus is the bounded aggregate of one scheduler batch.
type TrackedRefreshStatus struct {
	State                                               string
	Total, Changed, Unchanged, Deferred, Review, Failed int
}

type trackedRefreshRequest struct {
	generation uint64
	startBy    time.Time
	authorize  func() bool
	pool       func(context.Context) ([]string, []string, string)
}

func (r *SubscriptionRefresher) StartTrackedRefresh(ctx context.Context, authorize func() bool, pool func(context.Context) ([]string, []string, string)) (uint64, error) {
	startBy, bounded := ctx.Deadline()
	if !bounded || ctx.Err() != nil || authorize == nil || pool == nil || !authorize() {
		return 0, errors.New("subscription refresh unavailable")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started || r.trackedStatus.State == "queued" || r.trackedStatus.State == "running" {
		return 0, errors.New("subscription refresh busy")
	}
	r.trackedGeneration++
	r.trackedStatus = TrackedRefreshStatus{State: "queued"}
	request := trackedRefreshRequest{r.trackedGeneration, startBy, authorize, pool}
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
	guard := func(ctx context.Context, before, candidate Registry) error {
		if !request.authorize() {
			return automaticError(autoRefreshAuthority, true, false)
		}
		if err := checkRefreshPool(ctx, before, candidate, request.pool); err != nil {
			return err
		}
		if !request.authorize() {
			return automaticError(autoRefreshAuthority, true, false)
		}
		return nil
	}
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
		result, err := r.runGuardedAttempt(ctx, id, guard)
		var classified *automaticRefreshError
		switch {
		case ctx.Err() != nil:
			progress.State = "unknown"
			update(progress)
			return
		case errors.Is(err, errRefreshPoolReview):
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

func checkRefreshPool(ctx context.Context, before, candidate Registry, pool func(context.Context) ([]string, []string, string)) error {
	read, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tags, selectors, state := pool(read)
	if read.Err() != nil || state != "resolved" || len(tags) == 0 || len(selectors) == 0 {
		return errRefreshPoolReview
	}
	existing := make(map[string]Node, len(before.Nodes))
	incoming := make(map[string]Node, len(candidate.Nodes))
	for _, node := range before.Nodes {
		existing[node.OutboundTag] = node
	}
	for _, node := range candidate.Nodes {
		incoming[node.OutboundTag] = node
	}
	active := make(map[string]bool, len(tags))
	for _, tag := range tags {
		active[tag] = true
		old, oldOK := existing[tag]
		next, nextOK := incoming[tag]
		if !oldOK || !nextOK || !old.Enabled || !next.Enabled || !reflect.DeepEqual(old.VLESS, next.VLESS) {
			return errRefreshPoolReview
		}
	}
	for _, node := range candidate.Nodes {
		if !node.Enabled || active[node.OutboundTag] {
			continue
		}
		for _, prefix := range selectors {
			if strings.HasPrefix(node.OutboundTag, prefix) {
				return errRefreshPoolReview
			}
		}
	}
	return nil
}
