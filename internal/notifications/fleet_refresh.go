package notifications

import (
	"context"
	"encoding/json"
	"time"
)

const fleetRefreshPrefix = "xkeen-subscriptions-v1:"

type FleetRefresh struct {
	IssuedAt  int64  `json:"issuedAt"`
	State     string `json:"state"`
	Total     int    `json:"total"`
	Changed   int    `json:"changed"`
	Unchanged int    `json:"unchanged"`
	Deferred  int    `json:"deferred"`
	Review    int    `json:"review"`
	Failed    int    `json:"failed"`
}

type FleetRefreshHooks struct {
	Start func(context.Context, func() bool) (uint64, error)
	Read  func(uint64) FleetRefresh
	Edit  *FleetSubscriptionEditorHooks
}

type fleetRefreshRun struct {
	receipt    fleetQualityReceipt
	generation uint64
	state      string
}

func (r *fleetReviewer) refreshSnapshot(value fleetAuthority, hooks FleetRefreshHooks) *FleetRefresh {
	if !value.AllowRefresh || r.epoch == "" || hooks.Read == nil || r.refresh.receipt.IssuedAt == 0 ||
		r.refresh.receipt.RouterID != value.RouterID || r.refresh.receipt.OperatorBotID != value.OperatorBotID {
		return nil
	}
	result := FleetRefresh{State: r.refresh.state}
	if r.refresh.generation != 0 {
		result = hooks.Read(r.refresh.generation)
	}
	if result.State == "" {
		result.State = "unknown"
	}
	result.IssuedAt = r.refresh.receipt.IssuedAt
	return &result
}

func (r *fleetReviewer) admitRefresh(ctx context.Context, authorityPath, receiptPath string, value fleetAuthority, request fleetQualityRequest, hooks FleetRefreshHooks) {
	if r.epoch == "" || request.Epoch != r.epoch {
		return
	}
	if r.refreshBusy(hooks) {
		return
	}
	unlock, err := lockQualityReceipt(receiptPath + ".lock")
	if err != nil {
		return
	}
	defer unlock()
	authorize := func() bool {
		latest, ok := readFleetAuthority(authorityPath)
		return ok && latest == value
	}
	if !authorize() || ctx.Err() != nil {
		return
	}
	receipt, ok := readFleetQualityReceipt(receiptPath)
	if !ok || request.IssuedAt-receipt.IssuedAt < fleetQualityTTL || request.IssuedAt < time.Now().Unix()-fleetQualityTTL {
		return
	}
	receipt = fleetQualityReceipt{RouterID: request.RouterID, IssuedAt: request.IssuedAt, OperatorBotID: value.OperatorBotID}
	data, _ := json.Marshal(receipt)
	if writeProtectedAuthority(receiptPath, data) != nil {
		return
	}
	r.refresh = fleetRefreshRun{receipt: receipt, state: "refused"}
	admission, cancel := context.WithDeadline(ctx, time.Unix(request.IssuedAt+fleetQualityTTL, 0))
	defer cancel()
	if generation, err := hooks.Start(admission, authorize); err == nil {
		r.refresh.generation = generation
	}
}

func (r *fleetReviewer) refreshBusy(hooks FleetRefreshHooks) bool {
	if r.refresh.generation == 0 || hooks.Read == nil {
		return false
	}
	state := hooks.Read(r.refresh.generation).State
	return state == "queued" || state == "running"
}
