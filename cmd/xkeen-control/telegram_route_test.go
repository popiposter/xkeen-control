package main

import (
	"context"
	"errors"
	"testing"

	"github.com/popiposter/xkeen-control/internal/c1"
	"github.com/popiposter/xkeen-control/internal/xrayapi"
)

type routeControl struct {
	rules     []xrayapi.Rule
	added     []xrayapi.Rule
	listErr   error
	addErr    error
	beforeAdd func()
}

func (c *routeControl) OverrideBalancerTarget(context.Context, string, string) error { return nil }
func (c *routeControl) RemoveRule(context.Context, string) error                     { return nil }
func (c *routeControl) ListRules(context.Context) ([]xrayapi.Rule, error) {
	return c.rules, c.listErr
}
func (c *routeControl) AddRule(_ context.Context, rule xrayapi.Rule, _ bool) error {
	if c.addErr != nil {
		return c.addErr
	}
	if c.beforeAdd != nil {
		c.beforeAdd()
	}
	c.added = append(c.added, rule)
	c.rules = append(c.rules, xrayapi.Rule{RuleTag: rule.RuleTag})
	return nil
}

func TestTelegramRouteInstallsTheRuleOnceAndFallsBackDirect(t *testing.T) {
	control := &routeControl{}
	route := telegramRoute(control)
	if !route(context.Background()) || !route(context.Background()) || len(control.added) != 1 {
		t.Fatal("rule not installed exactly once", control.added)
	}
	if got := control.added[0]; got.RuleTag != xrayapi.NotifyRuleTag || got.BalancerTag != "bal-proxy" || len(got.Domains) != 1 || got.Domains[0] != "api.telegram.org" {
		t.Fatal("unexpected rule", got)
	}
	// Xray restarted: the runtime rule is gone and is added again.
	control.rules = nil
	if !route(context.Background()) || len(control.added) != 2 {
		t.Fatal("rule not restored after an Xray restart")
	}
	if telegramRoute(&routeControl{listErr: errors.New("api down")})(context.Background()) {
		t.Fatal("unreachable Xray routed through the proxy")
	}
	if telegramRoute(&routeControl{addErr: errors.New("no balancer")})(context.Background()) {
		t.Fatal("refused rule routed through the proxy")
	}
	if telegramRoute(nil)(context.Background()) {
		t.Fatal("nil control routed through the proxy")
	}
}

func TestTelegramRouteWaitsForEarlierProbeRule(t *testing.T) {
	ctx := context.Background()
	probe := xrayapi.Rule{RuleTag: c1.RTTRuleTag}
	control := &routeControl{rules: []xrayapi.Rule{probe}}
	route := telegramRoute(control)
	if route(ctx) || len(control.added) != 0 {
		t.Fatal("an active probe must prevent installation behind it")
	}
	control.rules = append(control.rules, xrayapi.NotifyRule())
	if route(ctx) || len(control.added) != 0 {
		t.Fatal("a Telegram rule shadowed by a retained probe must not select the proxy")
	}
	control.rules = control.rules[1:]
	control.rules = append(control.rules, probe)
	if !route(ctx) || len(control.added) != 0 {
		t.Fatal("the earlier Telegram rule should be reused while a later probe runs")
	}
}

func TestTelegramRouteVerifiesOrderAfterInstallation(t *testing.T) {
	ctx := context.Background()
	control := &routeControl{}
	control.beforeAdd = func() {
		control.rules = append(control.rules, xrayapi.Rule{RuleTag: c1.AdaptiveRuleTag})
	}
	route := telegramRoute(control)
	if route(ctx) || len(control.added) != 1 {
		t.Fatal("a probe that starts during installation must not capture the Telegram request")
	}
	control.rules = control.rules[1:]
	if !route(ctx) || len(control.added) != 1 {
		t.Fatal("Telegram should use the existing rule after probe cleanup")
	}
}
