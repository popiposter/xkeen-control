package main

import (
	"math"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/popiposter/xkeen-control/internal/nativequality"
	"github.com/popiposter/xkeen-control/internal/nodes"
	"github.com/popiposter/xkeen-control/internal/notifications"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func telegramFleetQuality(status nativequality.Status, generation uint64) notifications.FleetQuality {
	result := notifications.FleetQuality{State: "unknown", Candidates: []notifications.FleetQualityCandidate{}}
	if generation != status.Generation {
		return result
	}
	result.Eligible = min(max(status.TotalEligible, 0), 8192)
	result.Probed = min(max(status.RTTProbed, 0), result.Eligible)
	result.Measured = min(max(status.ValidCount, 0), result.Probed)
	switch status.State {
	case "running":
		result.State = "rtt"
		if status.ReviewPhase == "speed" {
			result.State = "speed"
		}
	case "completed", "consumed":
		result.State = "completed"
		for _, ranked := range status.Ranking {
			for _, candidate := range status.Progress.Candidates {
				if candidate.Tag != ranked.Tag || !candidate.Valid {
					continue
				}
				result.Candidates = append(result.Candidates, notifications.FleetQualityCandidate{
					RTTMS:        min(max(candidate.RTTMS, 0), 60_000),
					DownloadMbps: safeFleetRate(candidate.DownloadBPS),
					UploadMbps:   safeFleetRate(candidate.UploadBPS),
				})
				break
			}
			if len(result.Candidates) >= notifications.FleetMaxPool {
				break
			}
		}
	case "failed", "deferred", "cancelled":
		result.State = "failed"
	}
	if (result.State == "completed" || result.State == "failed") && !status.Progress.CompletedAt.IsZero() {
		result.FinishedAt = status.Progress.CompletedAt.Unix()
	}
	return result
}

func safeFleetRate(bytesPerSecond float64) float64 {
	mbps := bytesPerSecond * 8 / 1e6
	if math.IsNaN(mbps) || math.IsInf(mbps, 0) || mbps <= 0 || mbps > 100_000 {
		return 0
	}
	return math.Round(mbps*10) / 10
}

var fleetDisplayName = regexp.MustCompile(`^[\pL\pM\pN\pSo #().\[\]_+·–—-]+$`)
var fleetRateUnit = regexp.MustCompile(`(?i)bit/s|бит/с`)

func telegramFleetObservation(running bool, native xrayapi.Snapshot, tags []string, state string, now time.Time, publicNodes []nodes.PublicNode) notifications.FleetObservation {
	observation := notifications.FleetObservation{
		XrayRunning: running || native.APIReachable,
		Observatory: native.ObservatoryReachable,
		PoolState:   "unavailable",
		Pool:        []notifications.FleetMember{},
	}
	if len(tags) == 0 || len(tags) > notifications.FleetMaxPool {
		return observation
	}
	switch state {
	case "resolved", "degraded", "frozen":
		observation.PoolState = state
	default:
		return observation
	}
	selectedTag := native.Balancer.NativeSelected
	if native.Balancer.Override != "" {
		selectedTag = native.Balancer.Override
	}
	for i, tag := range tags {
		member := notifications.FleetMember{State: "unobserved"}
		for _, node := range publicNodes {
			if node.OutboundTag != tag {
				continue
			}
			member.CountryCode = node.CountryCode
			name := nodes.ReportDisplayName(node)
			host, _, _ := net.SplitHostPort(node.Address)
			if len(name) <= 72 && fleetDisplayName.MatchString(fleetRateUnit.ReplaceAllString(name, "bits")) &&
				(host == "" || !strings.Contains(strings.ToLower(name), strings.ToLower(host))) {
				member.Name = name
			}
			break
		}
		if native.ObservatoryReachable {
			for _, health := range native.OutboundHealth {
				if health.Tag != tag || health.LastTry.IsZero() || health.LastTry.After(now) ||
					now.Sub(health.LastTry) > 2*time.Minute {
					continue
				}
				member.State = "down"
				if health.Alive {
					member.State = "up"
					if health.DelayMS > 0 && health.DelayMS <= 60_000 {
						member.RTTMS = health.DelayMS
					}
				}
				break
			}
		}
		if native.RoutingReachable && tag == selectedTag {
			observation.Selected = i + 1
		}
		observation.Pool = append(observation.Pool, member)
	}
	return observation
}
