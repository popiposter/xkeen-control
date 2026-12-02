package notifications

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/popiposter/xkeen-control/internal/nodes"
)

const (
	subscriptionEditPrefix       = "xkeen-subscription-editor-v1:"
	subscriptionEditReportPrefix = "xkeen-subscription-editor-report-v1:"
	subscriptionEditorKeyFile    = "telegram-fleet-editor-key.pem"
	subscriptionEditorReceipt    = "telegram-fleet-editor.json"
	subscriptionEditorTTL        = 180
	subscriptionEditorClockSkew  = 5
	subscriptionEditorChunk      = 3400
)

var subscriptionCiphertext = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type FleetSubscriptionEditorHooks struct {
	List    func() ([]nodes.SubscriptionEditorRow, error)
	Preview func(context.Context, string, string, string, string, *string) (nodes.SubscriptionEditorPreview, error)
	Apply   func(context.Context, string, nodes.SubscriptionEditorPreview, bool, func() bool) error
	Cancel  func(string, string)
}

func (h *FleetSubscriptionEditorHooks) ready() bool {
	return h != nil && h.List != nil && h.Preview != nil && h.Apply != nil && h.Cancel != nil
}

type subscriptionEditMessage struct {
	RouterID      string `json:"routerId"`
	Action        string `json:"action"`
	RequestID     string `json:"requestId"`
	Epoch         string `json:"epoch"`
	ExpiresAt     int64  `json:"expiresAt"`
	IssuedAt      int64  `json:"issuedAt"`
	Sequence      int64  `json:"sequence"`
	Part          int    `json:"part"`
	Parts         int    `json:"parts"`
	Payload       string `json:"payload"`
	Ref           string `json:"ref"`
	AcceptMissing bool   `json:"acceptMissing"`
}

type subscriptionEditDraft struct {
	id       string
	name     string
	source   string
	fallback *string
}

type subscriptionEditAssembly struct {
	message subscriptionEditMessage
	parts   [2]string
	invalid bool
}

type subscriptionEditOp struct {
	RequestID string `json:"requestId"`
	State     string `json:"state"`
}

type subscriptionEditPreviewReport struct {
	subscriptionEditOp
	Ref            string `json:"ref"`
	ExpiresAt      int64  `json:"expiresAt"`
	Added          int    `json:"added"`
	Updated        int    `json:"updated"`
	Removed        int    `json:"removed"`
	RuntimeChanged bool   `json:"runtimeChanged"`
}

type subscriptionEditReceipt struct {
	RouterID       string `json:"routerId"`
	OperatorBotID  int64  `json:"operatorBotId"`
	OperatorUserID int64  `json:"operatorUserId"`
	Epoch          string `json:"epoch"`
	RequestID      string `json:"requestId"`
	Sequence       int64  `json:"sequence"`
	IssuedAt       int64  `json:"issuedAt"`
	State          string `json:"state"`
}

type subscriptionEditRecovery struct {
	RequestID string `json:"requestId"`
	Epoch     string `json:"epoch"`
	Sequence  int64  `json:"sequence"`
	State     string `json:"state"`
}

type fleetSubscriptionEditor struct {
	path, fingerprint, epoch string
	pair                     fleetAuthority
	key                      *rsa.PrivateKey
	hooks                    *FleetSubscriptionEditorHooks
	assembly                 subscriptionEditAssembly
	confirm                  *subscriptionEditMessage
	latestSequence           int64
	latestRequestID          string
	preview                  nodes.SubscriptionEditorPreview
	ref                      string
	expiresAt                int64

	mu     sync.Mutex
	result subscriptionEditOp
}

func readSubscriptionEditorKey(authorityPath string) (*rsa.PrivateKey, string) {
	data, state := readProtectedAuthority(filepath.Join(filepath.Dir(authorityPath), subscriptionEditorKeyFile))
	defer clear(data)
	if state != "configured" {
		return nil, ""
	}
	block, remaining := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(block.Headers) != 0 || strings.TrimSpace(string(remaining)) != "" {
		return nil, ""
	}
	defer clear(block.Bytes)
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok || key.N.BitLen() != subscriptionDraftKeyBits || key.E != 65537 || key.Validate() != nil {
		return nil, ""
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, ""
	}
	hash := sha256.Sum256(public)
	return key, hex.EncodeToString(hash[:])
}

func randomSubscriptionEditorID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(raw[:])
}

func (r *fleetReviewer) configureSubscriptionEditor(path string, value fleetAuthority, hooks *FleetSubscriptionEditorHooks, enabled bool) {
	if !enabled {
		r.closeSubscriptionEditor()
		return
	}
	key, fingerprint := readSubscriptionEditorKey(path)
	if key == nil {
		r.closeSubscriptionEditor()
		return
	}
	if r.editor != nil && r.editor.fingerprint == fingerprint {
		return
	}
	r.closeSubscriptionEditor()
	epoch := randomSubscriptionEditorID()
	if epoch != "" {
		r.editor = &fleetSubscriptionEditor{path: path, pair: value, key: key, hooks: hooks, fingerprint: fingerprint, epoch: epoch}
	}
}

func (r *fleetReviewer) closeSubscriptionEditor() {
	if r.editor != nil {
		r.editor.clearPreview()
		r.editor = nil
	}
}

func (e *fleetSubscriptionEditor) clearPreview() {
	if e.preview.Token != "" {
		e.hooks.Cancel(e.binding(), e.preview.Token)
	}
	e.preview = nodes.SubscriptionEditorPreview{}
	e.ref, e.expiresAt = "", 0
}

func (e *fleetSubscriptionEditor) binding() string {
	return subscriptionEditPrefix + e.pair.RouterID + "/" + e.epoch
}

func (e *fleetSubscriptionEditor) authorized() bool {
	value, ok := readFleetAuthority(e.path)
	if !ok || value != e.pair {
		return false
	}
	_, fingerprint := readSubscriptionEditorKey(e.path)
	return fingerprint == e.fingerprint
}

func parseSubscriptionEditMessage(update botUpdate, pair fleetAuthority, now int64) (subscriptionEditMessage, bool) {
	var message subscriptionEditMessage
	if !pairedFleetMessage(update, pair, now, subscriptionEditorTTL, 3900, subscriptionEditPrefix) {
		return message, false
	}
	body := []byte(strings.TrimPrefix(update.Message.Text, subscriptionEditPrefix))
	if json.Unmarshal(body, &message) != nil || message.RouterID != pair.RouterID ||
		!fleetQualityEpoch.MatchString(message.RequestID) || !fleetQualityEpoch.MatchString(message.Epoch) ||
		message.Sequence < 1 || message.Sequence >= 1<<53 ||
		message.IssuedAt <= now-subscriptionEditorTTL || message.IssuedAt > now+subscriptionEditorClockSkew ||
		message.IssuedAt > update.Message.Date+subscriptionEditorClockSkew || message.ExpiresAt <= now {
		return message, false
	}
	fields := []string{"routerId", "action", "requestId", "epoch", "expiresAt", "issuedAt", "sequence"}
	switch message.Action {
	case "preview":
		fields = append(fields, "part", "parts", "payload")
		length := len(message.Payload)
		if message.ExpiresAt > message.IssuedAt+subscriptionEditorTTL ||
			message.Part < 1 || message.Part > message.Parts || message.Parts > 2 ||
			length > subscriptionEditorChunk || !subscriptionCiphertext.MatchString(message.Payload) ||
			(message.Parts == 2 && message.Part == 1 && length != subscriptionEditorChunk) {
			return message, false
		}
	case "confirm":
		fields = append(fields, "ref", "acceptMissing")
		// The router's preview deadline can be ahead of the relay's clock.
		// receive still requires the exact local deadline without any extension.
		if !fleetQualityEpoch.MatchString(message.Ref) ||
			message.ExpiresAt > message.IssuedAt+subscriptionEditorTTL+subscriptionEditorClockSkew {
			return message, false
		}
	default:
		return message, false
	}
	_, err := DecodeObject(body, fields...)
	return message, err == nil
}

func (e *fleetSubscriptionEditor) receive(update botUpdate, value fleetAuthority, now int64) {
	message, ok := parseSubscriptionEditMessage(update, value, now)
	if !ok || message.Epoch != e.epoch {
		return
	}
	result := e.getResult()
	if result.State == "accepted" {
		return
	}
	if message.Action == "confirm" {
		if result.State == "preview" && result.RequestID == message.RequestID && e.ref == message.Ref &&
			message.Sequence == e.latestSequence && message.RequestID == e.latestRequestID &&
			e.expiresAt == message.ExpiresAt && (e.preview.Removed == 0 || message.AcceptMissing) {
			e.confirm = &message
		}
		return
	}
	if message.Sequence < e.latestSequence || message.RequestID == result.RequestID ||
		message.Sequence == e.latestSequence && message.RequestID != e.latestRequestID {
		return
	}
	a := &e.assembly
	if message.Sequence > e.latestSequence {
		e.latestSequence, e.latestRequestID = message.Sequence, message.RequestID
		e.confirm = nil
		*a = subscriptionEditAssembly{message: message}
		a.message.Payload = ""
	}
	if a.message.RequestID != message.RequestID || a.message.Sequence != message.Sequence {
		return
	}
	part := message.Part - 1
	if a.message.Parts != message.Parts || a.message.IssuedAt != message.IssuedAt || a.message.ExpiresAt != message.ExpiresAt ||
		a.parts[part] != "" && a.parts[part] != message.Payload {
		a.invalid = true
	}
	if !a.invalid {
		a.parts[part] = message.Payload
	}
}

func decodeSubscriptionEditDraft(data []byte, message subscriptionEditMessage, user int64) (draft subscriptionEditDraft, err error) {
	raw := string(data)
	fields := strings.Split(raw, "\x00")
	if !utf8.Valid(data) || len(fields) != 11 || fields[0] != "1" || fields[1] != message.RouterID ||
		fields[2] != strconv.FormatInt(user, 10) || fields[3] != message.Epoch || fields[4] != message.RequestID ||
		fields[5] != strconv.FormatInt(message.ExpiresAt, 10) || len(fields[6]) > 64 ||
		len(fields[7]) > nodes.MaxNameLength || len(fields[8]) > nodes.MaxSubscriptionURL || len(fields[10]) > nodes.MaxSubscriptionURL {
		return draft, errSubscriptionDraft
	}
	draft.id, draft.name, draft.source = fields[6], fields[7], fields[8]
	if draft.id == "" && draft.source == "" {
		return draft, errSubscriptionDraft
	}
	switch {
	case fields[9] == "keep" && fields[10] == "":
	case fields[9] == "clear" && fields[10] == "", fields[9] == "replace" && fields[10] != "":
		draft.fallback = &fields[10]
	default:
		return draft, errSubscriptionDraft
	}
	return draft, nil
}

func (e *fleetSubscriptionEditor) getResult() subscriptionEditOp {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.result
}

func (e *fleetSubscriptionEditor) setResult(requestID, state string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.result = subscriptionEditOp{RequestID: requestID, State: state}
}

func (e *fleetSubscriptionEditor) dispatch(ctx context.Context, hooks *FleetSubscriptionEditorHooks, allowed bool) {
	now := time.Now().Unix()
	if e.expiresAt > 0 && e.expiresAt <= now && e.getResult().State == "preview" {
		e.setResult(e.getResult().RequestID, "refused")
		e.clearPreview()
	}
	if e.confirm != nil {
		confirm := *e.confirm
		e.confirm = nil
		// Once the receipt is durable, the exact preview is consumed regardless of the outcome.
		if receipt, release := e.claimConfirm(confirm, allowed && confirm.ExpiresAt > now); release != nil {
			preview := e.preview
			e.preview = nodes.SubscriptionEditorPreview{}
			e.ref, e.expiresAt = "", 0
			e.setResult(confirm.RequestID, "accepted")
			go func() {
				defer release()
				err := hooks.Apply(ctx, e.binding(), preview, confirm.AcceptMissing, e.authorized)
				hooks.Cancel(e.binding(), preview.Token)
				state := "saved"
				if err != nil {
					state = "failed"
					if errors.Is(err, nodes.ErrNodeRecoveryRequired) || errors.Is(err, nodes.ErrRollbackFailed) || ctx.Err() != nil {
						state = "inspection-required"
					}
				}
				if !writeSubscriptionEditorOutcome(e.receiptPath(), receipt, state) {
					state = "inspection-required"
				}
				e.setResult(confirm.RequestID, state)
			}()
			return
		}
		e.clearPreview()
		e.setResult(confirm.RequestID, "refused")
	}
	a := e.assembly
	if a.message.RequestID == "" {
		return
	}
	if a.message.ExpiresAt <= now || a.invalid {
		e.assembly = subscriptionEditAssembly{}
		return
	}
	if a.parts[0] == "" || a.message.Parts == 2 && a.parts[1] == "" {
		return
	}
	e.assembly = subscriptionEditAssembly{}
	e.clearPreview()
	e.setResult(a.message.RequestID, "refused")
	if !allowed || !e.authorized() || !e.previousConfirmationSettled() {
		return
	}
	plaintext, err := openSubscriptionDraft(e.key, a.parts[0]+a.parts[1])
	if err != nil {
		return
	}
	draft, err := decodeSubscriptionEditDraft(plaintext, a.message, e.pair.EditorUserID)
	clear(plaintext)
	if err != nil {
		return
	}
	previewCtx, cancel := context.WithDeadline(ctx, time.Unix(a.message.ExpiresAt, 0))
	defer cancel()
	preview, err := hooks.Preview(previewCtx, e.binding(), draft.id, draft.name, draft.source, draft.fallback)
	if err != nil {
		e.setResult(a.message.RequestID, "failed")
		return
	}
	ref := randomSubscriptionEditorID()
	if preview.Unchanged && !preview.RuntimeChanged || ref == "" || previewCtx.Err() != nil || !e.authorized() {
		hooks.Cancel(e.binding(), preview.Token)
		if preview.Unchanged && !preview.RuntimeChanged {
			e.setResult(a.message.RequestID, "noop")
		}
		return
	}
	e.ref, e.expiresAt, e.preview = ref, time.Now().Unix()+subscriptionEditorTTL, preview
	e.setResult(a.message.RequestID, "preview")
}

func (e *fleetSubscriptionEditor) receiptPath() string {
	return filepath.Join(filepath.Dir(e.path), subscriptionEditorReceipt)
}

func (e *fleetSubscriptionEditor) claimConfirm(message subscriptionEditMessage, allowed bool) (subscriptionEditReceipt, func()) {
	if !allowed {
		return subscriptionEditReceipt{}, nil
	}
	path := e.receiptPath()
	unlock, err := lockQualityReceipt(path + ".lock")
	if err != nil {
		return subscriptionEditReceipt{}, nil
	}
	previous, ok := readSubscriptionEditReceipt(path)
	if !ok || previous.IssuedAt > message.IssuedAt || !e.authorized() || time.Now().Unix() >= message.ExpiresAt ||
		e.ownsReceipt(previous) && previous.needsInspection() ||
		previous.Epoch == message.Epoch && previous.Sequence >= message.Sequence {
		unlock()
		return subscriptionEditReceipt{}, nil
	}
	receipt := subscriptionEditReceipt{RouterID: e.pair.RouterID, OperatorBotID: e.pair.OperatorBotID,
		OperatorUserID: e.pair.EditorUserID, Epoch: message.Epoch, RequestID: message.RequestID,
		Sequence: message.Sequence, IssuedAt: message.IssuedAt, State: "accepted"}
	data, err := json.Marshal(receipt)
	if err != nil || writeProtectedAuthority(path, data) != nil {
		unlock()
		return subscriptionEditReceipt{}, nil
	}
	return receipt, unlock
}

func readSubscriptionEditReceipt(path string) (subscriptionEditReceipt, bool) {
	var receipt subscriptionEditReceipt
	data, state := readProtectedAuthority(path)
	if state != "configured" {
		return receipt, state == "unconfigured"
	}
	if _, err := DecodeObject(data, "routerId", "operatorBotId", "operatorUserId", "epoch", "requestId", "sequence", "issuedAt", "state"); err != nil {
		return receipt, false
	}
	if json.Unmarshal(data, &receipt) != nil || !fleetID.MatchString(receipt.RouterID) ||
		receipt.OperatorBotID <= 0 || receipt.OperatorUserID <= 0 || !fleetQualityEpoch.MatchString(receipt.Epoch) ||
		!fleetQualityEpoch.MatchString(receipt.RequestID) || receipt.Sequence < 1 || receipt.Sequence >= 1<<53 || receipt.IssuedAt <= 0 {
		return receipt, false
	}
	switch receipt.State {
	case "accepted", "saved", "failed", "inspection-required", "reconciled":
		return receipt, true
	default:
		return receipt, false
	}
}

func (receipt subscriptionEditReceipt) needsInspection() bool {
	return receipt.State == "accepted" || receipt.State == "inspection-required"
}

// The receipt lock must remain held by the caller through this write.
func writeSubscriptionEditorOutcome(path string, receipt subscriptionEditReceipt, state string) bool {
	current, ok := readSubscriptionEditReceipt(path)
	if !ok || current != receipt || !current.needsInspection() {
		return false
	}
	receipt.State = state
	data, err := json.Marshal(receipt)
	return err == nil && writeProtectedAuthority(path, data) == nil
}

func (e *fleetSubscriptionEditor) recoveryReport() (*subscriptionEditRecovery, bool) {
	unlock, err := lockQualityReceipt(e.receiptPath() + ".lock")
	if err == nil {
		defer unlock()
	}
	receipt, ok := readSubscriptionEditReceipt(e.receiptPath())
	if !ok || receipt.RequestID != "" && !e.ownsReceipt(receipt) {
		return nil, false
	}
	if receipt.RequestID == "" {
		return nil, err == nil
	}
	return &subscriptionEditRecovery{receipt.RequestID, receipt.Epoch, receipt.Sequence, receipt.State}, err == nil
}

func (e *fleetSubscriptionEditor) ownsReceipt(receipt subscriptionEditReceipt) bool {
	return receipt.RouterID == e.pair.RouterID && receipt.OperatorBotID == e.pair.OperatorBotID &&
		receipt.OperatorUserID == e.pair.EditorUserID
}

func (e *fleetSubscriptionEditor) previousConfirmationSettled() bool {
	receipt, ok := readSubscriptionEditReceipt(e.receiptPath())
	return ok && (!e.ownsReceipt(receipt) || !receipt.needsInspection())
}

func (r *fleetReviewer) sendSubscriptionEditorReport(ctx context.Context, value fleetAuthority, hooks *FleetSubscriptionEditorHooks, transport *telegram) time.Duration {
	if r.editor == nil || r.epoch == "" || ctx.Err() != nil || !hooks.ready() {
		return 0
	}
	e := r.editor
	rows, err := hooks.List()
	if err != nil || len(rows) > nodes.MaxSubscriptions {
		return 0
	}
	inventory := make([][3]any, 0, len(rows))
	for _, row := range rows {
		inventory = append(inventory, [3]any{row.ID, row.Name, row.HasFallback})
	}
	report := struct {
		RouterID       string                    `json:"routerId"`
		ObservedAt     int64                     `json:"observedAt"`
		Epoch          string                    `json:"epoch"`
		Fingerprint    string                    `json:"fingerprint"`
		Subscriptions  [][3]any                  `json:"subscriptions"`
		Result         any                       `json:"result,omitempty"`
		Recovery       *subscriptionEditRecovery `json:"recovery,omitempty"`
		ReceiptChecked bool                      `json:"receiptChecked,omitempty"`
	}{RouterID: value.RouterID, ObservedAt: time.Now().Unix(), Epoch: e.epoch, Fingerprint: e.fingerprint, Subscriptions: inventory}
	report.Recovery, report.ReceiptChecked = e.recoveryReport()
	if result := e.getResult(); result.RequestID != "" {
		report.Result = result
		if result.State == "preview" {
			report.Result = subscriptionEditPreviewReport{result, e.ref, e.expiresAt, e.preview.Added, e.preview.Updated, e.preview.Removed, e.preview.RuntimeChanged}
		}
	}
	data, err := json.Marshal(report)
	if len(data)+len(subscriptionEditReportPrefix) > fleetLimit {
		for i := range inventory {
			inventory[i][1] = ""
		}
		data, err = json.Marshal(report)
	}
	if err != nil || len(data)+len(subscriptionEditReportPrefix) > fleetLimit {
		return 0
	}
	reply, err := transport.postMessage(ctx, value.BotToken, telegramMessage{ChatID: value.OperatorBotID, Text: subscriptionEditReportPrefix + string(data)})
	if err == nil || reply.Parameters.RetryAfter <= 0 {
		return 0
	}
	return time.Duration(min(reply.Parameters.RetryAfter, 24*60*60)) * time.Second
}
