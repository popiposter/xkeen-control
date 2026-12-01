package main

import (
	"context"
	"sync"
	"time"

	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

// telegramRoute ensures Xray holds the shared Telegram rule and restores it
// after Xray restarts. It reports whether Bot API requests may use Xray's
// local proxy. Without the rule they go direct.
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
		found, err := telegramRoutePresent(ctx, control)
		if err != nil {
			return false
		}
		return found || control.AddRule(ctx, xrayapi.NotifyRule(), true) == nil
	}
}

func telegramRoutePresent(ctx context.Context, control xrayapi.RoutingController) (bool, error) {
	rules, err := control.ListRules(ctx)
	if err != nil {
		return false, err
	}
	for _, rule := range rules {
		if rule.RuleTag == xrayapi.NotifyRuleTag {
			return true, nil
		}
	}
	return false, nil
}
