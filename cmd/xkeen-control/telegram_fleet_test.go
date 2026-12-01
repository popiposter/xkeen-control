package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/popiposter/xkeen-control/internal/c1"
	"github.com/popiposter/xkeen-control/internal/nativequality"
	"github.com/popiposter/xkeen-control/internal/nodes"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

func TestTelegramFleetQualityOnlyUsesItsOwnGenerationAndSafeMetrics(t *testing.T) {
	status := nativequality.Status{
		Generation: 43, State: "completed", TotalEligible: 5, RTTProbed: 5, ValidCount: 2,
		Ranking: []nativequality.RankedNode{{Tag: "local-secret-label", Rank: 1}},
		Progress: c1.AdaptivePerformanceStatus{Candidates: []c1.AdaptiveCandidateStatus{
			{Tag: "local-secret-label", Valid: true, RTTMS: 42, DownloadBPS: 10_000_000, UploadBPS: 2_500_000},
		}},
	}
	got := telegramFleetQuality(status, 43)
	if got.State != "completed" || got.Measured != 2 || len(got.Candidates) != 1 ||
		got.Candidates[0].DownloadMbps != 80 || got.Candidates[0].UploadMbps != 20 {
		t.Fatalf("unexpected projected result: %+v", got)
	}
	wire, _ := json.Marshal(got)
	if strings.Contains(string(wire), "local-secret-label") {
		t.Fatal("private tag reached the Telegram result")
	}
	if stale := telegramFleetQuality(status, 42); stale.State != "unknown" || len(stale.Candidates) != 0 {
		t.Fatal("unrelated generation was exposed")
	}
}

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
	public := []nodes.PublicNode{
		{Name: "Frankfurt #1", OutboundTag: "proxy-internal", CountryCode: "DE", Address: "edge.example:443"},
		{Name: "Active edge.example", OutboundTag: "proxy-stale", CountryCode: "FI"},
		{Name: "abcdef1234567890", OutboundTag: "proxy-down"},
	}
	got := telegramFleetObservation(false, native, []string{"proxy-internal", "proxy-stale", "proxy-down"}, "resolved", now, public)
	if !got.XrayRunning || !got.Observatory || got.Selected != 1 || got.Pool[0].RTTMS != 42 ||
		got.Pool[0].State != "up" || got.Pool[1].State != "unobserved" || got.Pool[2].State != "down" {
		t.Fatalf("unexpected pool observation: %+v", got)
	}
	wire, _ := json.Marshal(got)
	if got.Pool[0].Name != "Frankfurt #1" || got.Pool[0].CountryCode != "DE" || got.Pool[1].Name != "" ||
		got.Pool[1].CountryCode != "FI" || got.Pool[2].Name != "" {
		t.Fatalf("unexpected public node identities: %+v", got.Pool)
	}
	if strings.Contains(string(wire), "proxy-") || strings.Contains(string(wire), "fixture-private") || strings.Contains(string(wire), "edge.example") {
		t.Fatal("wire observation carries local metadata")
	}
	got = telegramFleetObservation(false, native, make([]string, 7), "resolved", now, nil)
	if got.PoolState != "unavailable" || len(got.Pool) != 0 || got.Selected != 0 {
		t.Fatalf("ambiguous pool was exposed: %+v", got)
	}
}
