package notifications

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const fleetQualityPrefix = "xkeen-quality-v1:"
const fleetQualityTTL = 120

var fleetQualityEpoch = regexp.MustCompile(`^[a-f0-9]{32}$`)

type FleetQualityCandidate struct {
	RTTMS        int64   `json:"rttMs,omitempty"`
	DownloadMbps float64 `json:"downloadMbps,omitempty"`
	UploadMbps   float64 `json:"uploadMbps,omitempty"`
	Name         string  `json:"name,omitempty"`
	CountryCode  string  `json:"countryCode,omitempty"`
}

type FleetQuality struct {
	IssuedAt   int64                   `json:"issuedAt"`
	FinishedAt int64                   `json:"finishedAt,omitempty"`
	State      string                  `json:"state"`
	Eligible   int                     `json:"eligible"`
	Probed     int                     `json:"probed"`
	Measured   int                     `json:"measured"`
	Candidates []FleetQualityCandidate `json:"candidates"`
}

type FleetQualityHooks struct {
	Start        func(context.Context) (uint64, error)
	Read         func(uint64) FleetQuality
	PreviewApply func(context.Context, uint64, []string) *FleetApplyOffer
	StartApply   func(context.Context, uint64, string, func() bool) error
	ReadApply    func(uint64) string
}

type fleetQualityRequest struct {
	RouterID string `json:"routerId"`
	IssuedAt int64  `json:"issuedAt"`
	Epoch    string `json:"epoch"`
	Ref      string `json:"ref,omitempty"`
}

type fleetQualityReceipt struct {
	RouterID      string `json:"routerId"`
	IssuedAt      int64  `json:"issuedAt"`
	OperatorBotID int64  `json:"operatorBotId"`
}

type fleetReviewer struct {
	pair         fleetAuthority
	offset       int64
	receipt      fleetQualityReceipt
	generation   uint64
	state        string
	lastUpdate   time.Time
	result       *FleetQuality
	epoch        string
	refresh      fleetRefreshRun
	refreshReady bool
	apply        fleetApplyRun
	applyReady   bool
	editor       *fleetSubscriptionEditor
}

func parseFleetQualityRequest(update botUpdate, value fleetAuthority, now int64) (fleetQualityRequest, bool) {
	return parseFleetRequest(update, value, now, fleetQualityPrefix)
}

func parseFleetRequest(update botUpdate, value fleetAuthority, now int64, prefix string) (fleetQualityRequest, bool) {
	var request fleetQualityRequest
	msg := update.Message
	limit := 160
	if prefix == fleetApplyPrefix {
		limit = 176
	}
	if !pairedFleetMessage(update, value, now, fleetQualityTTL, limit, prefix) {
		return request, false
	}
	body := []byte(strings.TrimPrefix(msg.Text, prefix))
	fields := []string{"routerId", "issuedAt", "epoch"}
	if prefix == fleetApplyPrefix {
		fields = append(fields, "ref")
	}
	if _, err := DecodeObject(body, fields...); err != nil {
		return request, false
	}
	if json.Unmarshal(body, &request) != nil || request.RouterID != value.RouterID || !fleetQualityEpoch.MatchString(request.Epoch) ||
		request.IssuedAt < now-fleetQualityTTL || request.IssuedAt > now+5 || request.IssuedAt > msg.Date+5 ||
		prefix == fleetApplyPrefix && !fleetQualityEpoch.MatchString(request.Ref) {
		return fleetQualityRequest{}, false
	}
	return request, true
}

func pairedFleetMessage(update botUpdate, value fleetAuthority, now, ttl int64, limit int, prefix string) bool {
	msg := update.Message
	return update.ID > 0 && update.ID < 1<<63-1 && msg != nil && msg.From.Bot &&
		msg.From.ID == value.OperatorBotID && msg.Chat.ID == value.OperatorBotID && msg.Chat.Type == "private" &&
		len(msg.Forward) == 0 && len(msg.SenderChat) == 0 && len(msg.ViaBot) == 0 && msg.EditDate == 0 &&
		msg.Date >= now-ttl && msg.Date <= now+5 && len(msg.Text) <= limit && strings.HasPrefix(msg.Text, prefix)
}

func readFleetQualityReceipt(path string) (fleetQualityReceipt, bool) {
	var receipt fleetQualityReceipt
	data, state := readProtectedAuthority(path)
	if state == "unconfigured" {
		return receipt, true
	}
	if state != "configured" {
		return receipt, false
	}
	if _, err := DecodeObject(data, "routerId", "issuedAt", "operatorBotId"); err != nil {
		return receipt, false
	}
	if json.Unmarshal(data, &receipt) != nil || !fleetID.MatchString(receipt.RouterID) ||
		receipt.IssuedAt <= 0 || receipt.OperatorBotID <= 0 {
		return fleetQualityReceipt{}, false
	}
	return receipt, true
}

func (r *fleetReviewer) poll(ctx context.Context, authorityPath string, value fleetAuthority, transport *telegram, hooks FleetQualityHooks) (string, *FleetQuality) {
	return r.pollActions(ctx, authorityPath, value, transport, hooks, FleetRefreshHooks{})
}

func (r *fleetReviewer) pollActions(ctx context.Context, authorityPath string, value fleetAuthority, transport *telegram, hooks FleetQualityHooks, refresh FleetRefreshHooks) (string, *FleetQuality) {
	qualityOn := value.AllowQuality && hooks.Start != nil && hooks.Read != nil
	refreshOn := value.AllowRefresh && refresh.Start != nil && refresh.Read != nil
	editOn := value.AllowEdit && value.EditorUserID > 0 && value.EditorUserID < 1<<52 && refresh.Edit.ready()
	if !qualityOn && !refreshOn && !editOn {
		r.closeSubscriptionEditor()
		*r = fleetReviewer{}
		return "", nil
	}
	// The separate agent must not compete with the installed command receiver.
	legacy, state := readAuthority(filepath.Join(filepath.Dir(authorityPath), "notifications.json"))
	if state == "unavailable" || legacy.BotToken == value.BotToken {
		r.closeSubscriptionEditor()
		*r = fleetReviewer{}
		return "", nil
	}
	path := filepath.Join(filepath.Dir(authorityPath), "telegram-fleet-quality.json")
	refreshPath := filepath.Join(filepath.Dir(authorityPath), "telegram-fleet-refresh.json")
	applyPath := filepath.Join(filepath.Dir(authorityPath), "telegram-fleet-apply.json")
	receipt, qualityReceiptOK := readFleetQualityReceipt(path)
	refreshReceipt, refreshReceiptOK := readFleetQualityReceipt(refreshPath)
	applyReceipt, applyReceiptOK := readFleetQualityReceipt(applyPath)
	qualityOn = qualityOn && qualityReceiptOK
	refreshOn = refreshOn && refreshReceiptOK
	applyOn := qualityOn && value.AllowApply && applyReceiptOK && hooks.PreviewApply != nil && hooks.StartApply != nil && hooks.ReadApply != nil
	if !qualityOn && !refreshOn && !editOn {
		r.closeSubscriptionEditor()
		*r = fleetReviewer{}
		return "", nil
	}
	if r.pair != value || r.receipt != receipt || r.refresh.receipt != refreshReceipt || r.apply.receipt != applyReceipt {
		r.closeSubscriptionEditor()
		*r = fleetReviewer{pair: value, receipt: receipt, refresh: fleetRefreshRun{receipt: refreshReceipt}, apply: fleetApplyRun{receipt: applyReceipt}}
	}
	r.configureSubscriptionEditor(authorityPath, value, refresh.Edit, editOn)
	r.refreshReady = refreshOn
	r.applyReady = applyOn
	if r.epoch == "" {
		r.offset = -1
	} else if time.Since(r.lastUpdate) > 4*time.Minute {
		r.offset = 0
	}
	pollCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	updates, err := transport.updates(pollCtx, authority{BotToken: value.BotToken}, r.offset, true)
	cancel()
	if err != nil && r.epoch == "" {
		return "", nil
	}
	if err == nil {
		draining := r.epoch == ""
		if draining {
			var epoch [16]byte
			if _, err := rand.Read(epoch[:]); err != nil {
				return "", nil
			}
			r.epoch = hex.EncodeToString(epoch[:])
			r.offset = 0
			r.lastUpdate = time.Now()
		}
		var request fleetQualityRequest
		var refreshRequest fleetQualityRequest
		var applyRequest fleetQualityRequest
		for _, update := range updates {
			if update.ID < r.offset || update.ID <= 0 || update.ID >= 1<<63-1 {
				continue
			}
			r.offset = update.ID + 1
			r.lastUpdate = time.Now()
			if draining {
				continue
			}
			now := time.Now().Unix()
			if r.editor != nil {
				r.editor.receive(update, value, now)
			}
			if candidate, ok := parseFleetQualityRequest(update, value, now); qualityOn && ok && candidate.Epoch == r.epoch &&
				candidate.IssuedAt > r.receipt.IssuedAt && candidate.IssuedAt > request.IssuedAt {
				request = candidate
			}
			if candidate, ok := parseFleetRequest(update, value, now, fleetRefreshPrefix); refreshOn && ok && candidate.Epoch == r.epoch &&
				candidate.IssuedAt > r.refresh.receipt.IssuedAt && candidate.IssuedAt > refreshRequest.IssuedAt {
				refreshRequest = candidate
			}
			if candidate, ok := parseFleetRequest(update, value, now, fleetApplyPrefix); applyOn && ok && candidate.Epoch == r.epoch &&
				candidate.IssuedAt > r.apply.receipt.IssuedAt && candidate.IssuedAt > applyRequest.IssuedAt {
				applyRequest = candidate
			}
		}
		editorBusy := r.editor != nil && r.editor.getResult().State == "accepted"
		if !editorBusy && applyRequest.IssuedAt != 0 && !r.refreshBusy(refresh) {
			r.admitApply(ctx, authorityPath, applyPath, value, applyRequest, hooks)
		}
		if !editorBusy && request.IssuedAt != 0 && !r.refreshBusy(refresh) && !r.applyBusy(hooks) {
			r.admit(ctx, authorityPath, path, value, request, hooks)
		}
		if !editorBusy && refreshRequest.IssuedAt != 0 && !r.applyBusy(hooks) {
			qualityBusy := false
			if r.generation != 0 && hooks.Read != nil {
				state := hooks.Read(r.generation).State
				qualityBusy = state == "rtt" || state == "speed"
			}
			if !qualityBusy {
				r.admitRefresh(ctx, authorityPath, refreshPath, value, refreshRequest, refresh)
			}
		}
		if r.editor != nil {
			qualityBusy := false
			if r.generation != 0 && hooks.Read != nil {
				state := hooks.Read(r.generation).State
				qualityBusy = state == "rtt" || state == "speed"
			}
			r.editor.dispatch(ctx, refresh.Edit, !qualityBusy && !r.refreshBusy(refresh) && !r.applyBusy(hooks))
		}
	}
	if !qualityOn {
		return "", nil
	}
	if r.receipt.IssuedAt == 0 || r.receipt.RouterID != value.RouterID || r.receipt.OperatorBotID != value.OperatorBotID {
		return r.epoch, nil
	}
	if r.result != nil {
		return r.epoch, r.result
	}
	if r.generation != 0 {
		result := hooks.Read(r.generation)
		result.IssuedAt = r.receipt.IssuedAt
		if result.State != "rtt" && result.State != "speed" {
			r.result = &result
		}
		return r.epoch, &result
	}
	state = r.state
	if state == "" {
		state = "unknown"
	}
	return r.epoch, &FleetQuality{IssuedAt: r.receipt.IssuedAt, State: state, Candidates: []FleetQualityCandidate{}}
}

func (r *fleetReviewer) admit(ctx context.Context, authorityPath, receiptPath string, value fleetAuthority, request fleetQualityRequest, hooks FleetQualityHooks) {
	if r.epoch == "" || request.Epoch != r.epoch {
		return
	}
	unlock, err := lockQualityReceipt(receiptPath + ".lock")
	if err != nil {
		return
	}
	defer unlock()
	latest, ok := readFleetAuthority(authorityPath)
	if !ok || latest != value || ctx.Err() != nil {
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
	r.receipt, r.state, r.generation, r.result = receipt, "refused", 0, nil
	admission, cancel := context.WithDeadline(ctx, time.Unix(request.IssuedAt+fleetQualityTTL, 0))
	defer cancel()
	if generation, err := hooks.Start(admission); err == nil {
		r.generation = generation
	}
}
