package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func TestTelegramFleetProjectionUsesFreshPoolObservationsOnly(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	native := xrayapi.Snapshot{
		APIReachable: true, RoutingReachable: true, ObservatoryReachable: true,
		Balancer: xrayapi.BalancerState{NativeSelected: "proxy-internal"},
		OutboundHealth: []xrayapi.OutboundHealth{
			{Tag: "proxy-internal", Alive: true, DelayMS: 42, LastTry: now.Add(-time.Second), LastError: "fixture-private"},
			{Tag: "proxy-stale", Alive: true, DelayMS: 17, LastTry: now.Add(-3 * time.Minute)},
			{Tag: "proxy-down", LastTry: now},
			{Tag: "proxy-external", Alive: true, DelayMS: 1, LastTry: now},
		},
	}
	got := telegramFleetObservation(false, native, []string{"proxy-internal", "proxy-stale", "proxy-down"}, "resolved", now)
	if !got.XrayRunning || !got.Observatory || got.Selected != 1 || got.Pool[0].RTTMS != 42 ||
		got.Pool[0].State != "up" || got.Pool[1].State != "unobserved" || got.Pool[2].State != "down" {
		t.Fatalf("unexpected pool observation: %+v", got)
	}
	wire, _ := json.Marshal(got)
	if strings.Contains(string(wire), "proxy-") || strings.Contains(string(wire), "fixture-private") {
		t.Fatal("wire observation carries local metadata")
	}
	got = telegramFleetObservation(false, native, make([]string, 7), "resolved", now)
	if got.PoolState != "unavailable" || len(got.Pool) != 0 || got.Selected != 0 {
		t.Fatalf("ambiguous pool was exposed: %+v", got)
	}
}
