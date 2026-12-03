package main

import (
	"context"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/popiposter/xkeen-control/internal/c1"
	"github.com/popiposter/xkeen-control/internal/nativequality"
	"github.com/popiposter/xkeen-control/internal/nodes"
	"github.com/popiposter/xkeen-control/internal/notifications"
	"github.com/popiposter/xkeen-control/internal/xkeen"
)

// routerLocation returns the router's local zone: the Keenetic POSIX zone in
// /etc/TZ (for example MSK-3), then the offset the system date reports, then
// time.Local. Entware has no zone database, and its date may print UTC.
func routerLocation() *time.Location {
	if loc, ok := xkeen.RouterLocation("/etc/TZ"); ok {
		return loc
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "date", "+%z").Output()
	if err != nil {
		return time.Local
	}
	if loc, ok := parseUTCOffset(strings.TrimSpace(string(out))); ok {
		return loc
	}
	return time.Local
}

// parseUTCOffset parses a "+hhmm" or "-hhmm" offset.
func parseUTCOffset(value string) (*time.Location, bool) {
	if len(value) != 5 || value[0] != '+' && value[0] != '-' {
		return nil, false
	}
	hours, errH := strconv.Atoi(value[1:3])
	minutes, errM := strconv.Atoi(value[3:5])
	if errH != nil || errM != nil || hours > 14 || minutes > 59 {
		return nil, false
	}
	seconds := hours*3600 + minutes*60
	if value[0] == '-' {
		seconds = -seconds
	}
	return time.FixedZone("UTC"+value, seconds), true
}

// maintenanceReport builds the closed Telegram report for one finished window
// from the review status, the node display names and the subscription
// statuses. Only endpoint-free node labels and measured figures leave the
// panel.
func maintenanceReport(m nativequality.MaintenanceStatus, st nativequality.Status, registry []nodes.PublicNode, identities map[string]nodes.ReportIdentity, subscriptions map[string]nodes.AutoRefreshStatus, loc *time.Location) notifications.MaintenanceReport {
	if loc == nil {
		loc = time.Local
	}
	report := notifications.MaintenanceReport{StartedAt: m.StartedAt.In(loc), FinishedAt: m.FinishedAt.In(loc), ReviewStarted: m.ReviewStarted, Geodata: m.GeodataState,
		SubscriptionsOff: !m.SubscriptionsRefreshed, ReviewOff: m.ReviewReason == "review-disabled"}
	for _, sub := range subscriptions {
		attempted, err := time.Parse(time.RFC3339, sub.LastAttemptAt)
		if err != nil || attempted.Before(m.StartedAt.Truncate(time.Second)) {
			continue
		}
		report.Subscriptions++
		switch {
		case sub.ErrorCode != "" || sub.State == "failed" || sub.State == "deferred":
			report.SubscriptionsFailed++
		case sub.LastResult == "updated":
			report.SubscriptionsUpdated++
		}
	}
	if m.ReviewStarted {
		report.Eligible, report.Answered = st.TotalEligible, st.RTTValidCount
		report.SpeedTested, report.Valid = st.AttemptedCount, st.ValidCount
		report.Decision, report.Applied = st.PoolDecision, st.AppliedState
		report.Recommended = st.ManualSample && st.ReviewTrigger == "nightly" && st.State == "completed"
		report.RecommendationCurrent = report.Recommended && sameMembers(st.RecommendedPool, st.ActivePool)
	}
	names := make(map[string]nodes.PublicNode, len(registry))
	for _, node := range registry {
		names[node.OutboundTag] = node
	}
	// Figures are reported only from tonight's review, never from an older
	// or manual one.
	samples := make(map[string]c1.AdaptiveCandidateStatus)
	rank := make(map[string]int)
	if m.ReviewStarted {
		for _, sample := range st.Progress.Candidates {
			samples[sample.Tag] = sample
		}
		for _, node := range st.Ranking {
			rank[node.Tag] = node.Rank
		}
	}
	pool := append([]string(nil), st.ActivePool...)
	sort.SliceStable(pool, func(i, j int) bool {
		ri, rj := rank[pool[i]], rank[pool[j]]
		return ri != 0 && (rj == 0 || ri < rj)
	})
	for i, tag := range pool {
		identity := safeFleetIdentity(identities[tag])
		entry := notifications.MaintenanceNode{Name: "unknown node", FleetName: identity.Name, CountryCode: identity.CountryCode}
		if node, ok := names[tag]; ok {
			entry.Name = nodes.ReportLabel(node, i+1)
		}
		if sample, ok := samples[tag]; ok && sample.Valid {
			entry.Measured, entry.RTTMS, entry.DownBPS, entry.UpBPS = true, sample.RTTMS, sample.DownloadBPS, sample.UploadBPS
		}
		report.Pool = append(report.Pool, entry)
	}
	return report
}

// sameMembers reports whether two non-empty pools hold the same tags.
func sameMembers(a, b []string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return slices.Equal(x, y)
}

// recoveryReport builds the closed Telegram report for one applied recovery
// from endpoint-free node labels.
func recoveryReport(outcome nativequality.RecoveryStatus, registry []nodes.PublicNode, loc *time.Location) notifications.RecoveryReport {
	if loc == nil {
		loc = time.Local
	}
	names := make(map[string]nodes.PublicNode, len(registry))
	for _, node := range registry {
		names[node.OutboundTag] = node
	}
	label := func(tag string, position int) string {
		if node, ok := names[tag]; ok {
			return nodes.ReportLabel(node, position)
		}
		return "unknown node"
	}
	report := notifications.RecoveryReport{At: outcome.CheckedAt.In(loc), Replaced: outcome.Reason == "no-healthy-member", Provisional: outcome.Provisional}
	if outcome.Unusable != "" {
		// The removed member has no pool position: a generic imported name
		// keeps only its country.
		report.Removed = strings.TrimSuffix(label(outcome.Unusable, 0), " · Node 0")
		if report.Removed == "Node 0" {
			report.Removed = "Imported node"
		}
	}
	for i, tag := range outcome.Pool {
		report.Pool = append(report.Pool, label(tag, i+1))
	}
	return report
}
