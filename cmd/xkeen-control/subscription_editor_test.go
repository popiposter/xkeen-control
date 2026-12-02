package main

import (
	"strings"
	"testing"
)

func TestSubscriptionEditorCommandHasExactOfflineArguments(t *testing.T) {
	args := []string{"reconcile", "--request", strings.Repeat("a", 32), "--proof", strings.Repeat("b", 64)}
	if !validSubscriptionEditorArgs(args) || updateReadOnlyCommand(append([]string{"nodes", "subscription-editor"}, args...)) {
		t.Fatal("reconciliation was not recognized as a protected mutation")
	}
	if !updateReadOnlyCommand([]string{"nodes", "subscription-editor", "inspect"}) ||
		validSubscriptionEditorArgs(args[:4]) || validSubscriptionEditorArgs([]string{"inspect", "--force"}) {
		t.Fatal("editor command accepted a malformed argument or disallowed inspection")
	}
}
