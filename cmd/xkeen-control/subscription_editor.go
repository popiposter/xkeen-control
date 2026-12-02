package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/popiposter/xkeen-control/internal/nodes"
	"github.com/popiposter/xkeen-control/internal/notifications"
)

const subscriptionEditorUsage = "usage: nodes subscription-editor {inspect|reconcile --request ID --proof SHA256}"

func validSubscriptionEditorArgs(args []string) bool {
	if len(args) == 1 && args[0] == "inspect" {
		return true
	}
	if len(args) != 5 || args[0] != "reconcile" || args[1] != "--request" || args[3] != "--proof" {
		return false
	}
	return lowerHexArgument(args[2], 32) && lowerHexArgument(args[4], 64)
}

func lowerHexArgument(value string, length int) bool {
	if len(value) != length || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func runSubscriptionEditorCommand(args []string) error {
	if !validSubscriptionEditorArgs(args) {
		return errors.New(subscriptionEditorUsage)
	}
	manager, runtime := newOfflineNodeManager()
	ctx, cancel := context.WithTimeout(context.Background(), nodes.DefaultTransactionTimeout)
	defer cancel()
	verify := func() (string, error) {
		return manager.SubscriptionEditorSettlementProof(ctx, runtime)
	}
	if args[0] == "inspect" {
		view, err := notifications.InspectSubscriptionEditor(notifications.FleetAuthorityPath, verify)
		if view.State != "" {
			if writeErr := json.NewEncoder(os.Stdout).Encode(view); writeErr != nil {
				return writeErr
			}
		}
		return err
	}
	if err := notifications.ReconcileSubscriptionEditor(notifications.FleetAuthorityPath, args[2], args[4], verify); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"requestId": args[2], "state": "reconciled"})
}
