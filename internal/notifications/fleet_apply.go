package notifications

import (
	"context"
	"encoding/json"
	"time"
)

const fleetApplyPrefix = "xkeen-pool-apply-v1:"

// FleetApplyOffer maps each ranked candidate to its one-based current-pool
// position. Zero means it will be added. Neither list carries native tags.
type FleetApplyOffer struct {
	Ref      string `json:"ref"`
	Retained []int  `json:"retained"`
}

type FleetApplyStatus struct {
	IssuedAt int64  `json:"issuedAt"`
	State    string `json:"state"`
}

type fleetApplyRun struct {
	receipt    fleetQualityReceipt
	generation uint64
	state      string
}

func (r *fleetReviewer) applySnapshot(value fleetAuthority, hooks FleetQualityHooks) *FleetApplyStatus {
	if !r.applyReady || r.apply.receipt.IssuedAt == 0 || r.apply.receipt.RouterID != value.RouterID ||
		r.apply.receipt.OperatorBotID != value.OperatorBotID {
		return nil
	}
	state := r.apply.state
	if r.apply.generation != 0 {
		state = hooks.ReadApply(r.apply.generation)
	}
	if state == "" {
		state = "unknown"
	}
	return &FleetApplyStatus{IssuedAt: r.apply.receipt.IssuedAt, State: state}
}

func (r *fleetReviewer) applyBusy(hooks FleetQualityHooks) bool {
	return r.apply.generation != 0 && hooks.ReadApply != nil && hooks.ReadApply(r.apply.generation) == "accepted"
}

func (r *fleetReviewer) admitApply(ctx context.Context, authorityPath, receiptPath string, value fleetAuthority, request fleetQualityRequest, hooks FleetQualityHooks) {
	if r.generation == 0 || r.epoch == "" || request.Epoch != r.epoch || r.applyBusy(hooks) {
		return
	}
	if result := hooks.Read(r.generation); result.State != "completed" {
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
	receipt, ok := readFleetQualityReceipt(receiptPath)
	if !ok || request.IssuedAt <= receipt.IssuedAt || request.IssuedAt < time.Now().Unix()-fleetQualityTTL || !authorize() || ctx.Err() != nil {
		return
	}
	receipt = fleetQualityReceipt{RouterID: request.RouterID, IssuedAt: request.IssuedAt, OperatorBotID: value.OperatorBotID}
	data, _ := json.Marshal(receipt)
	if writeProtectedAuthority(receiptPath, data) != nil {
		return
	}
	r.apply = fleetApplyRun{receipt: receipt, state: "refused"}
	admission, cancel := context.WithDeadline(ctx, time.Unix(request.IssuedAt+fleetQualityTTL, 0))
	defer cancel()
	if hooks.StartApply(admission, r.generation, request.Ref, authorize) == nil {
		r.apply.generation = r.generation
	}
}
