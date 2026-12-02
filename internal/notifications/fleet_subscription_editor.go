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

type fleetSubscriptionEditor struct {
	path, fingerprint, epoch string
	pair                     fleetAuthority
	key                      *rsa.PrivateKey
	hooks                    *FleetSubscriptionEditorHooks
	assembly                 subscriptionEditAssembly
	confirm                  *subscriptionEditMessage
	latestIssuedAt           int64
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
		message.IssuedAt <= now-subscriptionEditorTTL || message.IssuedAt > now+5 ||
		message.IssuedAt > update.Message.Date+5 || message.ExpiresAt <= now || message.ExpiresAt > message.IssuedAt+subscriptionEditorTTL {
		return message, false
	}
	fields := []string{"routerId", "action", "requestId", "epoch", "expiresAt", "issuedAt"}
	switch message.Action {
	case "preview":
		fields = append(fields, "part", "parts", "payload")
		length := len(message.Payload)
		if message.Part < 1 || message.Part > message.Parts || message.Parts > 2 ||
			length > subscriptionEditorChunk || !subscriptionCiphertext.MatchString(message.Payload) ||
			(message.Parts == 2 && message.Part == 1 && length != subscriptionEditorChunk) {
			return message, false
		}
	case "confirm":
		fields = append(fields, "ref", "acceptMissing")
		if !fleetQualityEpoch.MatchString(message.Ref) {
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
			e.expiresAt == message.ExpiresAt && (e.preview.Removed == 0 || message.AcceptMissing) {
			e.confirm = &message
		}
		return
	}
	if message.IssuedAt < e.latestIssuedAt || message.RequestID == result.RequestID {
		return
	}
	a := &e.assembly
	if a.message.RequestID != message.RequestID {
		if a.message.RequestID != "" && a.message.IssuedAt > message.IssuedAt && a.message.ExpiresAt > now {
			return
		}
		*a = subscriptionEditAssembly{message: message}
		a.message.Payload = ""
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
		if allowed && confirm.ExpiresAt > now && e.authorized() && e.claimConfirm(confirm) {
			preview := e.preview
			e.preview = nodes.SubscriptionEditorPreview{}
			e.ref, e.expiresAt = "", 0
			e.setResult(confirm.RequestID, "accepted")
			go func() {
				err := hooks.Apply(ctx, e.binding(), preview, confirm.AcceptMissing, e.authorized)
				hooks.Cancel(e.binding(), preview.Token)
				state := "saved"
				if err != nil {
					state = "failed"
					if errors.Is(err, nodes.ErrNodeRecoveryRequired) || errors.Is(err, nodes.ErrRollbackFailed) || ctx.Err() != nil {
						state = "inspection-required"
					}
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
	e.latestIssuedAt = a.message.IssuedAt
	e.clearPreview()
	e.setResult(a.message.RequestID, "refused")
	if !allowed || !e.authorized() {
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

func (e *fleetSubscriptionEditor) claimConfirm(message subscriptionEditMessage) bool {
	path := filepath.Join(filepath.Dir(e.path), subscriptionEditorReceipt)
	unlock, err := lockQualityReceipt(path + ".lock")
	if err != nil {
		return false
	}
	defer unlock()
	receipt, ok := readFleetQualityReceipt(path)
	if !ok || receipt.IssuedAt >= message.IssuedAt || !e.authorized() {
		return false
	}
	data, err := json.Marshal(fleetQualityReceipt{RouterID: e.pair.RouterID, OperatorBotID: e.pair.OperatorBotID, IssuedAt: message.IssuedAt})
	return err == nil && writeProtectedAuthority(path, data) == nil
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
		RouterID      string   `json:"routerId"`
		ObservedAt    int64    `json:"observedAt"`
		Epoch         string   `json:"epoch"`
		Fingerprint   string   `json:"fingerprint"`
		Subscriptions [][3]any `json:"subscriptions"`
		Result        any      `json:"result,omitempty"`
	}{value.RouterID, time.Now().Unix(), e.epoch, e.fingerprint, inventory, nil}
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
