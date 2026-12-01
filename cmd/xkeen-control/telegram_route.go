package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

// telegramRoute ensures Xray holds the shared Telegram rule and restores it
// after Xray restarts. It reports whether Bot API requests may use Xray's
// local proxy. Requests go direct when Xray cannot establish an effective rule.
func telegramRoute(control xrayapi.RoutingController) func(context.Context) bool {
	var mu sync.Mutex
	return func(parent context.Context) bool {
		if control == nil {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		ctx, cancel := context.WithTimeout(parent, 2*time.Second)
		defer cancel()
		ready, canInstall := telegramRouteState(ctx, control)
		if !canInstall {
			return ready
		}
		if control.AddRule(ctx, xrayapi.NotifyRule(), true) != nil {
			return false
		}
		// A measurement may have appended its probe rule before this add.
		ready, _ = telegramRouteState(ctx, control)
		return ready
	}
}

func telegramRouteState(ctx context.Context, control xrayapi.RoutingController) (ready, canInstall bool) {
	rules, err := control.ListRules(ctx)
	if err != nil {
		return false, false
	}
	// Xray returns rules in match order. A preceding probe rule routes the
	// whole probe inbound through the individual measurement target.
	for _, rule := range rules {
		if rule.RuleTag == xrayapi.NotifyRuleTag {
			return true, false
		}
		if strings.HasPrefix(rule.RuleTag, xrayapi.ProbeRuleTagPrefix) {
			return false, false
		}
	}
	return false, true
}
