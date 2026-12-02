package main

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/popiposter/xkeen-control/internal/nativequality"
	"github.com/popiposter/xkeen-control/internal/nodes"
	"github.com/popiposter/xkeen-control/internal/notifications"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func telegramFleetQuality(status nativequality.Status, generation uint64, readIdentities func([]string) (map[string]nodes.ReportIdentity, error)) notifications.FleetQuality {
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
		tags := make([]string, 0, notifications.FleetMaxPool)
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
				tags = append(tags, candidate.Tag)
				break
			}
			if len(result.Candidates) >= notifications.FleetMaxPool {
				break
			}
		}
		if len(tags) > 0 {
			identities, err := readIdentities(tags)
			if err == nil {
				for i, tag := range tags {
					identity := safeFleetIdentity(identities[tag])
					result.Candidates[i].Name = identity.Name
					result.Candidates[i].CountryCode = identity.CountryCode
				}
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
var fleetRateUnit = strings.NewReplacer("bit/s", "bits", "бит/с", "bits")

func safeFleetIdentity(identity nodes.ReportIdentity) nodes.ReportIdentity {
	if len(identity.Name) > 72 || !fleetDisplayName.MatchString(fleetRateUnit.Replace(identity.Name)) {
		identity.Name = ""
	}
	return identity
}

func telegramFleetApplyOffer(preview nativequality.TrackedApplyPreview, active []string) *notifications.FleetApplyOffer {
	if preview.Ref == "" || !slices.Equal(preview.Before, active) {
		return nil
	}
	retained := make([]int, len(preview.After))
	for i, tag := range preview.After {
		retained[i] = slices.Index(active, tag) + 1
	}
	return &notifications.FleetApplyOffer{Ref: preview.Ref, Retained: retained}
}

func telegramFleetObservation(running bool, native xrayapi.Snapshot, tags []string, state string, now time.Time, identities map[string]nodes.ReportIdentity) notifications.FleetObservation {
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
	if state == "resolved" {
		observation.PoolTags = tags
	}
	selectedTag := native.Balancer.NativeSelected
	if native.Balancer.Override != "" {
		selectedTag = native.Balancer.Override
	}
	for i, tag := range tags {
		identity := safeFleetIdentity(identities[tag])
		member := notifications.FleetMember{
			State:       "unobserved",
			Name:        identity.Name,
			CountryCode: identity.CountryCode,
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
