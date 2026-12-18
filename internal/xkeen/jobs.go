package xkeen

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/popiposter/xkeen-control/internal/authority"
	"github.com/popiposter/xkeen-control/internal/validationbudget"
)

const maxJobOutput = 256 << 10

var ErrJob = errors.New("native job unavailable")

// JobView is a PRIVATE session-bound console response, not a status projection.
// Completed means process exit, never verified tunnel health.
type JobView struct {
	ID                 string `json:"id"`
	Action             string `json:"action"`
	State              string `json:"state"`
	Interactive        bool   `json:"interactive"`
	ExitCode           *int   `json:"exitCode,omitempty"`
	Output             string `json:"output"` // base64 preserves partial UTF-8/ANSI bytes
	Cursor             int64  `json:"cursor"`
	Truncated          bool   `json:"truncated"`
	ConfigurationState string `json:"configurationState,omitempty"`
}

type nativeJob struct {
	id, owner, action, state string
	interactive              bool
	output                   []byte
	base                     int64
	exit                     *int
	terminal                 *os.File
	command                  *exec.Cmd
	cancel                   context.CancelFunc
	lastActivity             time.Time
	configEditor             *ConfigEditor
	configurationState       string
}

// Jobs retains just one bounded job. Closing a browser never cancels its process.
// Lease is shared with config/node actions; it excludes panel actions only.
type Jobs struct {
	Binary          string
	Lease           *authority.Lease
	mu              sync.Mutex
	job             *nativeJob
	idleTimeout     time.Duration
	receiptPath     string
	startTerminal   func(*exec.Cmd, bool) (*os.File, error)
	checkInstalled  bool
	inspectRecovery func(context.Context) error
	rciProbe        func(context.Context) RCIStatus
	// Runs with the same panel lease after native exit/readback. It may sync own
	// derived data, but must never replay a native command or change its exit state.
	AfterCommand func(context.Context, string)
}

func NewJobs(binary string, lease *authority.Lease) *Jobs {
	if binary == "" {
		binary = "/opt/sbin/xkeen"
	}
	if lease == nil {
		lease = authority.NewLease()
	}
	return &Jobs{Binary: binary, Lease: lease, idleTimeout: 10 * time.Minute, startTerminal: startNativeTerminal}
}

func (m *Jobs) Start(owner string, r CommandRequest) (JobView, error) {
	return m.start(owner, r, nil, "", nil)
}

// ApplyConfigs invokes exactly the same native Restart as the command card.
// Only config bookkeeping/readback is added; native scripts stay unmodified.
func (m *Jobs) ApplyConfigs(owner string, editor *ConfigEditor, baseline string) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease {
		return JobView{}, ErrConfig
	}
	return m.start(owner, CommandRequest{Action: "restart"}, editor, baseline, nil)
}

// ApplyConfigsChecked runs the same native Apply with a final policy check
// under the job lease, immediately before starting the native command.
func (m *Jobs) ApplyConfigsChecked(owner string, editor *ConfigEditor, baseline string, check func(context.Context) error) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease || check == nil {
		return JobView{}, ErrConfig
	}
	return m.startWithPolicy(owner, CommandRequest{Action: "restart"}, editor, baseline, nil, check)
}

func (m *Jobs) StartConfigured(owner string, request CommandRequest, editor *ConfigEditor, baseline string) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease || request.Action != "start" && request.Action != "restart" {
		return JobView{}, ErrConfig
	}
	return m.start(owner, request, editor, baseline, nil)
}

// PrepareSetupDNSExemption is fixed preparation while native is independently
// confirmed stopped by the root-only setup callback. Stock -ape restarts only a
// running core; any unexpected process afterwards is fenced by setup, not
// followed by another start. The complete candidate has already been staged.
func (m *Jobs) PrepareSetupDNSExemption(stoppedPolicyCheck func(context.Context) error) (JobView, error) {
	if stoppedPolicyCheck == nil {
		return JobView{}, ErrConfig
	}
	return m.startWithPolicy("initial-setup", CommandRequest{Action: "excluded-ports-add", Parameter: "53"}, nil, "", nil, stoppedPolicyCheck)
}

// StartSetupConfigs is the alternative when port 53 is already excluded. Both
// choices retain exactly one deliberate config activation and the same owner.
func (m *Jobs) StartSetupConfigs(editor *ConfigEditor, baseline string, policyCheck func(context.Context) error) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease || policyCheck == nil {
		return JobView{}, ErrConfig
	}
	return m.startWithPolicy("initial-setup", CommandRequest{Action: "start"}, editor, baseline, nil, policyCheck)
}

// Remote jobs have a fixed owner so authenticated local operators can inspect
// their private console. Telegram itself never reads or answers native output.
const remoteJobOwner = "telegram-control"

func (m *Jobs) StartRemote(action string, editor *ConfigEditor) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease {
		return JobView{}, ErrConfig
	}
	switch action {
	case "start", "stop", "restart", "update-xkeen", "update-xray", "update-geodata":
	default:
		return JobView{}, ErrCommand
	}
	return m.start(remoteJobOwner, CommandRequest{Action: action}, nil, "", editor)
}

// MaintenanceJobOwner owns the nightly maintenance geodata update. Like a
// remote job, its console is readable by authenticated local operators.
const MaintenanceJobOwner = "nightly-maintenance"

// StartMaintenance runs the one native command the nightly window owns: the
// geodata update, which restarts Xray. A pending config refuses it.
func (m *Jobs) StartMaintenance(action string, editor *ConfigEditor) (JobView, error) {
	if editor == nil || editor.Lease != m.Lease {
		return JobView{}, ErrConfig
	}
	if action != "update-geodata" {
		return JobView{}, ErrCommand
	}
	return m.start(MaintenanceJobOwner, CommandRequest{Action: action}, nil, "", editor)
}

func jobOwnerAllowed(job *nativeJob, owner string) bool {
	return owner != "" && (job.owner == "" || job.owner == owner || job.owner == remoteJobOwner || job.owner == MaintenanceJobOwner)
}

func (m *Jobs) start(owner string, r CommandRequest, editor *ConfigEditor, baseline string, unchanged *ConfigEditor) (JobView, error) {
	return m.startWithPolicy(owner, r, editor, baseline, unchanged, nil)
}

func (m *Jobs) startWithPolicy(owner string, r CommandRequest, editor *ConfigEditor, baseline string, unchanged *ConfigEditor, policyCheck func(context.Context) error) (JobView, error) {
	if owner == "" {
		return JobView{}, ErrJob
	}
	spec, args, err := commandArguments(r)
	if err != nil {
		return JobView{}, err
	}
	if spec.Action == "rci-recover" {
		if !m.supportsRCI() || (m.checkInstalled && !m.supportsFlag("-h")) {
			return JobView{}, ErrCommand
		}
	} else if m.checkInstalled && !m.supportsFlag(spec.flag) {
		return JobView{}, ErrCommand
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && (m.job.state == "running" || m.job.state == "unknown") {
		return JobView{}, authority.ErrBusy
	}
	release, err := m.Lease.TryAcquire()
	if err != nil {
		return JobView{}, err
	}
	if spec.Action == "rci-recover" || (spec.Interactive && m.checkInstalled && m.supportsRCI()) {
		// Only explicit recovery may invoke native automatic token generation.
		access := m.RCI(context.Background()).Access
		if (spec.Action == "rci-recover" && access != "required") || (spec.Interactive && access != "ready") {
			release()
			return JobView{}, ErrCommand
		}
	}
	if unchanged != nil {
		ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
		workspace, readErr := unchanged.Workspace(ctx)
		done()
		if readErr != nil || workspace.Pending != nil {
			release()
			return JobView{}, ErrConfig
		}
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		release()
		return JobView{}, ErrJob
	}
	j := &nativeJob{id: hex.EncodeToString(id), owner: owner, action: r.Action, state: "running", interactive: spec.Interactive, lastActivity: time.Now()}
	j.configEditor = editor
	if m.saveReceipt(j) != nil {
		j.state = "unknown"
		m.job = j
		m.Lease.Block()
		release()
		return JobView{}, ErrJob
	}
	if editor != nil {
		prepareCtx, prepareCancel := context.WithTimeout(context.Background(), editor.validationTimeout()+validationbudget.PreparationMargin)
		err := editor.beginApply(prepareCtx, baseline, j.id)
		prepareCancel()
		if err != nil {
			j.state = "failed"
			m.job = j
			if m.saveReceipt(j) != nil {
				j.state = "unknown"
				m.Lease.Block()
			}
			release()
			return JobView{}, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), spec.limit)
	command := exec.Command(m.Binary, args...)
	for _, e := range withEntwarePath(os.Environ()) {
		if !strings.HasPrefix(e, "XKEEN_FOREGROUND=") && !strings.HasPrefix(e, "XKEEN_GATE_") && !strings.HasPrefix(e, "TERM=") {
			command.Env = append(command.Env, e)
		}
	}
	command.Env = append(command.Env, "XKEEN_FOREGROUND=1", "TERM=xterm-256color")
	if policyCheck != nil {
		checkErr := policyCheck(ctx)
		if checkErr == nil && editor != nil {
			checkErr = editor.verifyPreparedApply(ctx, baseline, j.id)
		}
		if checkErr != nil {
			cancel()
			j.state = "failed"
			m.job = j
			if editor != nil {
				j.configurationState = editor.finishApply(context.Background(), j.id, "failed")
			}
			if m.saveReceipt(j) != nil {
				j.state = "unknown"
				m.Lease.Block()
			}
			release()
			return JobView{}, ErrJob
		}
	}
	terminal, err := m.startTerminal(command, spec.Interactive || spec.Action == "rci-recover")
	if err != nil {
		cancel()
		// Terminal setup can fail after exec has already started native work.
		// Never turn that into a safely replayable startup refusal.
		j.state = "unknown"
		if editor != nil {
			readCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
			j.configurationState = editor.finishApply(readCtx, j.id, "unknown")
			done()
		}
		m.job = j
		_ = m.saveReceipt(j)
		m.Lease.Block()
		release()
		return JobView{}, ErrJob
	}
	j.terminal, j.command, j.cancel = terminal, command, cancel
	m.job = j
	if j.interactive {
		go m.watchIdle(ctx, j)
	}
	go m.run(ctx, j, release)
	return m.view(j, 0), nil
}

// Viewing or polling the console does not keep an unanswered native prompt alive.
// Only actual process output or successfully delivered input counts as activity.
func (m *Jobs) watchIdle(ctx context.Context, j *nativeJob) {
	timer := time.NewTimer(m.idleTimeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			m.mu.Lock()
			remaining := m.idleTimeout - time.Since(j.lastActivity)
			m.mu.Unlock()
			if remaining <= 0 {
				j.cancel()
				return
			}
			timer.Reset(remaining)
		}
	}
}

func (m *Jobs) run(ctx context.Context, j *nativeJob, release func()) {
	defer release()
	defer j.cancel()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		buf := make([]byte, 4096)
		var filter consoleFilter
		for {
			n, err := j.terminal.Read(buf)
			if n > 0 && j.action != "rci-recover" {
				safe := filter.clean(buf[:n])
				m.mu.Lock()
				j.lastActivity = time.Now()
				j.output = append(j.output, safe...)
				if len(j.output) > maxJobOutput {
					drop := len(j.output) - maxJobOutput
					j.output = append([]byte(nil), j.output[drop:]...)
					j.base += int64(drop)
				}
				m.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- j.command.Wait() }()
	state := "completed"
	var err error
	select {
	case err = <-done:
		if ctx.Err() != nil {
			state = "unknown"
		} else if err != nil {
			state = "failed"
		}
	case <-ctx.Done():
		state = "unknown"
		killNativeTerminal(j.command)
		select {
		case err = <-done:
		case <-time.After(time.Second):
		}
	}
	// A background native child may inherit the terminal. Never wait indefinitely
	// for its output, and never kill it just to collect console bytes.
	select {
	case <-drained:
	case <-time.After(100 * time.Millisecond):
	}
	_ = j.terminal.Close()
	if j.action == "rci-recover" && state == "completed" && m.RCI(ctx).Access != "ready" {
		state = "failed"
	}
	configurationState := ""
	if j.configEditor != nil {
		readCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		configurationState = j.configEditor.finishApply(readCtx, j.id, state)
		done()
	}
	if state == "unknown" {
		// Preserve the same shared panel fence as an unknown node activation.
		// Only independent recovery/readback may reopen panel mutations.
		m.Lease.Block()
	}
	if state == "completed" && (j.configEditor == nil || configurationState == "applied") && m.AfterCommand != nil {
		readCtx, done := context.WithTimeout(context.Background(), 40*time.Second)
		m.AfterCommand(readCtx, j.action)
		done()
	}
	m.mu.Lock()
	j.state = state
	j.configurationState = configurationState
	if m.saveReceipt(j) != nil {
		j.state = "unknown"
		state = "unknown"
		m.Lease.Block()
	}
	if state != "unknown" {
		code := 0
		if err != nil {
			code = -1
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			}
		}
		j.exit = &code
	}
	m.mu.Unlock()
}

func (m *Jobs) view(j *nativeJob, cursor int64) JobView {
	end := j.base + int64(len(j.output))
	truncated := cursor < j.base
	if cursor < j.base {
		cursor = j.base
	}
	if cursor > end {
		cursor = end
	}
	n := end - cursor
	if n > 32768 {
		n = 32768
	}
	start := cursor - j.base
	return JobView{ID: j.id, Action: j.action, State: j.state, Interactive: j.interactive, ExitCode: j.exit, Output: base64.StdEncoding.EncodeToString(j.output[start : start+n]), Cursor: cursor + n, Truncated: truncated, ConfigurationState: j.configurationState}
}
func (m *Jobs) Read(owner, id string, cursor int64) (JobView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || !jobOwnerAllowed(m.job, owner) || id != "" && m.job.id != id || cursor < 0 {
		return JobView{}, ErrJob
	}
	return m.view(m.job, cursor), nil
}
func (m *Jobs) Input(owner, id, data string) error {
	if len(data) == 0 || len(data) > 4096 {
		return ErrJob
	}
	m.mu.Lock()
	j := m.job
	if j == nil || !jobOwnerAllowed(j, owner) || j.id != id || j.state != "running" || !j.interactive {
		m.mu.Unlock()
		return ErrJob
	}
	terminal := j.terminal
	m.mu.Unlock()
	if terminal.SetWriteDeadline(time.Now().Add(time.Second)) != nil {
		return ErrJob
	}
	_, err := io.WriteString(terminal, data)
	if err != nil {
		return ErrJob
	}
	m.mu.Lock()
	j.lastActivity = time.Now()
	m.mu.Unlock()
	return nil
}
func (m *Jobs) Resize(owner, id string, cols, rows uint16) error {
	if cols < 20 || cols > 300 || rows < 5 || rows > 100 {
		return ErrJob
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.job
	if j == nil || !jobOwnerAllowed(j, owner) || j.id != id || j.state != "running" || !j.interactive {
		return ErrJob
	}
	return resizeNativeTerminal(j.terminal, cols, rows)
}
func (m *Jobs) Cancel(owner, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.job
	if j == nil || !jobOwnerAllowed(j, owner) || j.id != id || j.state != "running" {
		return ErrJob
	}
	j.cancel()
	return nil
}

// ResolveInspection acknowledges an inspected unknown result, not command success.
// It never runs/retries XKeen and cannot clear another operation's retained intent.
func (m *Jobs) ResolveInspection(ctx context.Context, owner, id string) (JobView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.job
	if j == nil || !jobOwnerAllowed(j, owner) || j.id != id || j.state != "unknown" || m.inspectRecovery == nil {
		return JobView{}, ErrJob
	}
	release, err := m.Lease.AcquireForRecovery(ctx, time.Second)
	if err != nil {
		return JobView{}, err
	}
	defer release()
	if m.inspectRecovery(ctx) != nil {
		return JobView{}, ErrJob
	}
	j.state = "inspected"
	if m.saveReceipt(j) != nil {
		j.state = "unknown"
		return JobView{}, ErrJob
	}
	m.Lease.Unblock()
	return m.view(j, 0), nil
}
