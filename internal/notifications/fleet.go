package notifications

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const FleetAuthorityPath = "/opt/etc/xkeen-control/secrets/telegram-fleet.json"
const fleetPrefix = "xkeen-fleet-v1:"
const FleetMaxPool = 6
const fleetLimit = 3584

var fleetID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,23}$`)

type fleetAuthority struct {
	SchemaVersion int    `json:"schemaVersion"`
	Enabled       bool   `json:"enabled"`
	BotToken      string `json:"botToken"`
	OperatorBotID int64  `json:"operatorBotId"`
	RouterID      string `json:"routerId"`
	AllowQuality  bool   `json:"allowQualityTest,omitempty"`
	AllowAlerts   bool   `json:"allowAlerts,omitempty"`
	AllowRefresh  bool   `json:"allowSubscriptionRefresh,omitempty"`
	AllowApply    bool   `json:"allowPoolApply,omitempty"`
	AllowEdit     bool   `json:"allowSubscriptionEdit,omitempty"`
	EditorUserID  int64  `json:"subscriptionEditorUserId,omitempty"`
	modifiedAt    int64
}

func readFleetAuthority(path string) (fleetAuthority, bool) {
	var value fleetAuthority
	before, err := os.Lstat(path)
	if err != nil {
		return value, false
	}
	data, state := readProtectedAuthority(path)
	if state != "configured" {
		return value, false
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(data, &object) != nil {
		return value, false
	}
	fields := []string{"schemaVersion", "enabled", "botToken", "operatorBotId", "routerId"}
	if _, ok := object["allowQualityTest"]; ok {
		fields = append(fields, "allowQualityTest")
	}
	if _, ok := object["allowAlerts"]; ok {
		fields = append(fields, "allowAlerts")
	}
	if _, ok := object["allowSubscriptionRefresh"]; ok {
		fields = append(fields, "allowSubscriptionRefresh")
	}
	if _, ok := object["allowPoolApply"]; ok {
		fields = append(fields, "allowPoolApply")
	}
	for _, field := range []string{"allowSubscriptionEdit", "subscriptionEditorUserId"} {
		if _, ok := object[field]; ok {
			fields = append(fields, field)
		}
	}
	if _, err := DecodeObject(data, fields...); err != nil {
		return value, false
	}
	if json.Unmarshal(data, &value) != nil || value.SchemaVersion != 1 || !value.Enabled ||
		!tokenGrammar.MatchString(value.BotToken) || !fleetID.MatchString(value.RouterID) ||
		value.OperatorBotID <= 0 || value.OperatorBotID >= 1<<52 {
		return fleetAuthority{}, false
	}
	agentID, _, _ := strings.Cut(value.BotToken, ":")
	number, err := strconv.ParseInt(agentID, 10, 64)
	if err != nil || number >= 1<<52 || number == value.OperatorBotID {
		return fleetAuthority{}, false
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		return fleetAuthority{}, false
	}
	value.modifiedAt = after.ModTime().UnixNano()
	return value, true
}

type FleetMember struct {
	State       string `json:"state"`
	RTTMS       int64  `json:"rttMs,omitempty"`
	Name        string `json:"name,omitempty"`
	CountryCode string `json:"countryCode,omitempty"`
}

// FleetObservation has a closed wire projection. The configured pool order
// supplies the displayed order. Tags and private endpoint data stay on-box.
type FleetObservation struct {
	XrayRunning bool          `json:"xrayRunning"`
	Observatory bool          `json:"observatory"`
	PoolState   string        `json:"poolState"`
	Pool        []FleetMember `json:"pool"`
	Selected    int           `json:"selected"`
	Alerts      []FleetAlert  `json:"alerts,omitempty"`
	PoolTags    []string      `json:"-"`
}

type fleetSnapshot struct {
	RouterID   string `json:"routerId"`
	ObservedAt int64  `json:"observedAt"`
	FleetObservation
	QualityEnabled bool              `json:"qualityEnabled,omitempty"`
	QualityEpoch   string            `json:"qualityEpoch,omitempty"`
	Quality        *FleetQuality     `json:"quality,omitempty"`
	RefreshEpoch   string            `json:"refreshEpoch,omitempty"`
	Refresh        *FleetRefresh     `json:"refresh,omitempty"`
	ApplyOffer     *FleetApplyOffer  `json:"applyOffer,omitempty"`
	Apply          *FleetApplyStatus `json:"apply,omitempty"`
}

// RunFleet publishes an opt-in snapshot at most once per minute. Only a
// separately enabled quality capability polls for a typed diagnostic request.
func RunFleet(ctx context.Context, route func(context.Context) bool, observe func(context.Context) FleetObservation, quality FleetQualityHooks, refresh FleetRefreshHooks, alerts *Service) {
	t := newTelegram()
	t.route = route
	runFleet(ctx, FleetAuthorityPath, t, observe, quality, refresh, alerts)
}

func runFleet(ctx context.Context, path string, t *telegram, observe func(context.Context) FleetObservation, quality FleetQualityHooks, refresh FleetRefreshHooks, alerts *Service) {
	value, ok := readFleetAuthority(path)
	if !ok {
		return
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(value.RouterID))
	jitter := time.Duration(hash.Sum32()%16) * time.Second
	timer := time.NewTimer(jitter)
	defer timer.Stop()
	var reviewer fleetReviewer
	defer reviewer.closeSubscriptionEditor()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		value, ok = readFleetAuthority(path)
		if !ok || ctx.Err() != nil {
			return
		}
		qualityEpoch, review := reviewer.pollActions(ctx, path, value, t, quality, refresh)
		readCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		snapshot := fleetSnapshot{RouterID: value.RouterID, ObservedAt: time.Now().Unix(), FleetObservation: observe(readCtx),
			QualityEnabled: qualityEpoch != "", QualityEpoch: qualityEpoch, Quality: review}
		snapshot.Alerts = alerts.fleetAlerts(value)
		if reviewer.refreshReady && reviewer.epoch != "" {
			snapshot.RefreshEpoch = reviewer.epoch
			snapshot.Refresh = reviewer.refreshSnapshot(value, refresh)
		}
		if reviewer.applyReady && qualityEpoch != "" {
			snapshot.Apply = reviewer.applySnapshot(value, quality)
			if snapshot.PoolState == "resolved" && review != nil && review.State == "completed" &&
				!reviewer.refreshBusy(refresh) && !reviewer.applyBusy(quality) && reviewer.generation != 0 {
				preview := quality.PreviewApply(readCtx, reviewer.generation, snapshot.PoolTags)
				if preview != nil && len(preview.Retained) == len(review.Candidates) {
					snapshot.ApplyOffer = preview
				}
			}
		}
		cancel()
		retry := t.sendFleet(ctx, value, snapshot)
		retry = max(retry, reviewer.sendSubscriptionEditorReport(ctx, value, refresh.Edit, t))
		next := time.Minute + jitter
		if retry > next {
			next = retry
		}
		timer.Reset(next)
	}
}

func (t *telegram) sendFleet(ctx context.Context, value fleetAuthority, snapshot fleetSnapshot) time.Duration {
	data := encodeFleetSnapshot(snapshot)
	if data == nil || ctx.Err() != nil {
		return 0
	}
	result, err := t.postMessage(ctx, value.BotToken, telegramMessage{
		ChatID: value.OperatorBotID,
		Text:   fleetPrefix + string(data),
	})
	if err != nil {
		if retry := result.Parameters.RetryAfter; retry > 0 {
			return time.Duration(min(retry, 24*60*60)) * time.Second
		}
	}
	return 0
}

func encodeFleetSnapshot(snapshot fleetSnapshot) []byte {
	fits := func(data []byte) bool { return len(data)+len(fleetPrefix) <= fleetLimit }
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil
	}
	if fits(data) {
		return data
	}
	// Preserve the base heartbeat and the newest detailed report. The relay
	// already retains earlier alerts, so history can yield before new detail.
	snapshot.Alerts = slices.Clone(snapshot.Alerts)
	newest := slices.IndexFunc(snapshot.Alerts, func(alert FleetAlert) bool { return alert.Report != nil })
	for i := len(snapshot.Alerts) - 1; i >= 0; i-- {
		if i != newest && snapshot.Alerts[i].Report != nil {
			snapshot.Alerts[i].Report = nil
			data, _ = json.Marshal(snapshot)
			if fits(data) {
				return data
			}
		}
	}
	for len(snapshot.Alerts) > 0 {
		oldest := len(snapshot.Alerts) - 1
		if oldest == newest && oldest > 0 {
			oldest--
		}
		if oldest == newest && snapshot.Alerts[oldest].Report != nil {
			snapshot.Alerts[oldest].Report = nil
		} else {
			snapshot.Alerts = slices.Delete(snapshot.Alerts, oldest, oldest+1)
			if oldest < newest {
				newest--
			}
		}
		data, _ = json.Marshal(snapshot)
		if fits(data) {
			return data
		}
	}
	return nil
}
