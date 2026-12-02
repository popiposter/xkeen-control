package notifications

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
)

var errSubscriptionEditorInspection = errors.New("subscription editor receipt or independent runtime proof unavailable")

type SubscriptionEditorInspection struct {
	RequestID string `json:"requestId"`
	State     string `json:"state"`
	IssuedAt  int64  `json:"issuedAt,omitempty"`
	Proof     string `json:"proof,omitempty"`
}

func subscriptionEditorInspection(path string, verify func() (string, error)) (SubscriptionEditorInspection, subscriptionEditReceipt, error) {
	var view SubscriptionEditorInspection
	receiptPath := filepath.Join(filepath.Dir(path), subscriptionEditorReceipt)
	pair, pairOK := readFleetAuthority(path)
	receipt, ok := readSubscriptionEditReceipt(receiptPath)
	editor := fleetSubscriptionEditor{pair: pair}
	if !pairOK || !ok || (receipt.RequestID != "" && !editor.ownsReceipt(receipt)) {
		return view, receipt, errSubscriptionEditorInspection
	}
	if receipt.RequestID == "" {
		return SubscriptionEditorInspection{State: "idle"}, receipt, nil
	}
	view = SubscriptionEditorInspection{RequestID: receipt.RequestID, State: receipt.State, IssuedAt: receipt.IssuedAt}
	if receipt.needsInspection() {
		if verify == nil {
			return view, receipt, errSubscriptionEditorInspection
		}
		native, err := verify()
		current, currentOK := readSubscriptionEditReceipt(receiptPath)
		pairNow, pairStillOK := readFleetAuthority(path)
		if err != nil || native == "" || !currentOK || current != receipt || !pairStillOK || pairNow != pair {
			return view, receipt, errSubscriptionEditorInspection
		}
		data, err := json.Marshal(receipt)
		if err != nil {
			return view, receipt, errSubscriptionEditorInspection
		}
		hash := sha256.Sum256(append(data, ("\x00" + native)...))
		view.Proof = hex.EncodeToString(hash[:])
	}
	return view, receipt, nil
}

// InspectSubscriptionEditor and ReconcileSubscriptionEditor are private
// console operations. The caller must hold exclusive offline admission.
func InspectSubscriptionEditor(path string, verify func() (string, error)) (SubscriptionEditorInspection, error) {
	view, _, err := subscriptionEditorInspection(path, verify)
	return view, err
}

func ReconcileSubscriptionEditor(path, request, proof string, verify func() (string, error)) error {
	if !fleetQualityEpoch.MatchString(request) || len(proof) != sha256.Size*2 {
		return errSubscriptionEditorInspection
	}
	receiptPath := filepath.Join(filepath.Dir(path), subscriptionEditorReceipt)
	hold, err := lockQualityReceipt(receiptPath + ".lock")
	if err != nil {
		return errSubscriptionEditorInspection
	}
	defer hold()
	view, receipt, err := subscriptionEditorInspection(path, verify)
	if err != nil || view.RequestID != request || view.Proof != proof || !receipt.needsInspection() ||
		!writeSubscriptionEditorOutcome(receiptPath, receipt, "reconciled") {
		return errSubscriptionEditorInspection
	}
	return nil
}
