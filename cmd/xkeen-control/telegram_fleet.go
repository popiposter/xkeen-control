package main

import (
	"time"

	"github.com/popiposter/xkeen-control/internal/notifications"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func telegramFleetObservation(running bool, native xrayapi.Snapshot, tags []string, state string, now time.Time) notifications.FleetObservation {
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
