package orcaserver

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	loginTTL          = 10 * time.Minute
	loginProbeEvery   = 4 * time.Second
	maxLoginInput     = 2 << 10
	maxLoginRawBytes  = 32 << 10
	loginJanitorEvery = time.Minute
)

var (
	ErrLoginAgent    = errors.New("unsupported agent")
	ErrLoginLabel    = errors.New("invalid label")
	ErrLoginBusy     = errors.New("a login is already in progress for this agent")
	ErrLoginNotFound = errors.New("login session not found")
	ErrLoginInput    = errors.New("invalid input")
	ErrLoginNoHost   = errNoWorktree

	loginAgents = map[string]bool{"claude": true, "codex": true, "opencode": true, "devin": true}
	labelRe     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
)

type LoginView struct {
	SessionID    string `json:"sessionId"`
	Agent        string `json:"agent"`
	State        string `json:"state"`
	URL          string `json:"url,omitempty"`
	Code         string `json:"code,omitempty"`
	PromptsInput bool   `json:"promptsInput"`
	Tail         string `json:"tail"`
	Error        string `json:"error,omitempty"`
	Command      string `json:"command"`
}

type loginSession struct {
	id        uuid.UUID
	tenantID  uuid.UUID
	serverID  uuid.UUID
	agent     string
	command   string
	code      string
	handle    string
	cursor    string
	raw       string
	state     string
	errMsg    string
	baseline  map[string]int
	created   time.Time
	sent      []string
	polling   bool
	lastProbe time.Time
	mu        sync.Mutex
}

type LoginManager struct {
	cli      hostCLI
	onDone   func(ctx context.Context, tenantID, serverID uuid.UUID)
	mu       sync.Mutex
	sessions map[uuid.UUID]*loginSession
	now      func() time.Time
}

func NewLoginManager(cli hostCLI, onDone func(ctx context.Context, tenantID, serverID uuid.UUID)) *LoginManager {
	return &LoginManager{cli: cli, onDone: onDone, sessions: map[uuid.UUID]*loginSession{}, now: time.Now}
}

func (m *LoginManager) StartJanitor(ctx context.Context) {
	go func() {
		t := time.NewTicker(loginJanitorEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				m.Sweep()
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (m *LoginManager) Sweep() {
	m.mu.Lock()
	var dead []*loginSession
	for id, s := range m.sessions {
		if m.now().Sub(s.created) > loginTTL {
			dead = append(dead, s)
			delete(m.sessions, id)
		}
	}
	m.mu.Unlock()
	for _, s := range dead {
		m.cli.closeTerminal(s.code, s.handle)
	}
}

func accountCounts(raw []byte) map[string]int {
	var out struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	counts := map[string]int{}
	if json.Unmarshal(raw, &out) != nil {
		return counts
	}
	for agent, v := range out.Result {
		var e accountEntry
		if json.Unmarshal(v, &e) != nil || e.Accounts == nil {
			continue
		}
		n := len(*e.Accounts)
		if e.SystemDefault != nil && e.SystemDefault.HasAuth != nil && *e.SystemDefault.HasAuth {
			n++
		}
		counts[agent] = n
	}
	return counts
}

func (s *loginSession) finished() bool {
	return s.state == StateSucceeded || s.state == StateFailed || s.state == StateExpired
}

func (m *LoginManager) Start(ctx context.Context, tenantID, serverID uuid.UUID, pairingCode, agent, label string) (LoginView, error) {
	if !loginAgents[agent] {
		return LoginView{}, ErrLoginAgent
	}
	if label != "" && !labelRe.MatchString(label) {
		return LoginView{}, ErrLoginLabel
	}
	s := &loginSession{id: uuid.New(), tenantID: tenantID, serverID: serverID, agent: agent, code: pairingCode,
		state: StateStarting, created: m.now(), baseline: map[string]int{}}
	s.command = "orca account add --agent " + agent
	if label != "" {
		s.command += " --label " + label
	}

	m.mu.Lock()
	var stale []*loginSession
	for id, o := range m.sessions {
		if o.tenantID != tenantID || o.serverID != serverID || o.agent != agent {
			continue
		}
		o.mu.Lock()
		done := o.finished() || m.now().Sub(o.created) > loginTTL
		o.mu.Unlock()
		if !done {
			m.mu.Unlock()
			return LoginView{}, ErrLoginBusy
		}
		stale = append(stale, o)
		delete(m.sessions, id)
	}
	m.sessions[s.id] = s
	m.mu.Unlock()
	for _, o := range stale {
		m.cli.closeTerminal(o.code, o.handle)
	}

	fail := func(err error) (LoginView, error) {
		m.mu.Lock()
		delete(m.sessions, s.id)
		m.mu.Unlock()
		return LoginView{}, err
	}
	raw, err := m.cli.runOnHost(ctx, pairingCode, "orca account list --json")
	if err != nil {
		return fail(err)
	}
	s.baseline = accountCounts(raw)
	handle, err := m.cli.openTerminal(ctx, pairingCode, "goclaw-login-"+s.id.String()[:8])
	if err != nil {
		return fail(err)
	}
	if err := m.cli.sendTerminal(ctx, pairingCode, handle, s.command, false); err != nil {
		m.cli.closeTerminal(pairingCode, handle)
		return fail(err)
	}
	s.mu.Lock()
	s.handle = handle
	v := s.view()
	s.mu.Unlock()
	return v, nil
}

func (m *LoginManager) get(tenantID, serverID, id uuid.UUID) (*loginSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || s.tenantID != tenantID || s.serverID != serverID {
		return nil, ErrLoginNotFound
	}
	return s, nil
}

func (s *loginSession) view() LoginView {
	raw := s.raw
	for _, in := range s.sent {
		raw = strings.ReplaceAll(raw, in, "[input]")
	}
	p := parseLoginOutput(raw)
	return LoginView{SessionID: s.id.String(), Agent: s.agent, State: s.state, URL: p.URL, Code: p.Code,
		PromptsInput: s.state == StateAwaitingInput, Tail: redactTail(raw), Error: s.errMsg, Command: s.command}
}

func (m *LoginManager) Poll(ctx context.Context, tenantID, serverID, id uuid.UUID) (LoginView, error) {
	s, err := m.get(tenantID, serverID, id)
	if err != nil {
		return LoginView{}, err
	}
	s.mu.Lock()
	if s.finished() || s.handle == "" || s.polling {
		v := s.view()
		s.mu.Unlock()
		return v, nil
	}
	if m.now().Sub(s.created) > loginTTL {
		s.state = StateExpired
		code, handle := s.code, s.handle
		v := s.view()
		s.mu.Unlock()
		m.cli.closeTerminal(code, handle)
		return v, nil
	}
	s.polling = true
	code, handle, cursor := s.code, s.handle, s.cursor
	s.mu.Unlock()

	r, err := m.cli.readTerminal(ctx, code, handle, cursor)

	s.mu.Lock()
	if err != nil {
		s.polling = false
		s.mu.Unlock()
		return LoginView{}, err
	}
	s.cursor = r.Cursor
	if len(r.Lines) > 0 {
		s.raw += strings.Join(r.Lines, "\n") + "\n"
		if len(s.raw) > maxLoginRawBytes {
			s.raw = strings.ToValidUTF8(s.raw[len(s.raw)-maxLoginRawBytes:], "")
		}
	}
	p := parseLoginOutput(s.raw)
	switch {
	case p.LaunchError || (p.Exited && p.ExitFailed):
		s.state = StateFailed
		s.errMsg = "agent login failed on the Orca host"
	case p.PromptsInput:
		s.state = StateAwaitingInput
	case p.URL != "" || p.Code != "":
		s.state = StateAwaitingBrowser
	}
	failed := s.state == StateFailed
	probe := !failed && m.now().Sub(s.lastProbe) >= loginProbeEvery
	if probe {
		s.lastProbe = m.now()
	}
	s.mu.Unlock()

	if failed {
		m.cli.closeTerminal(code, handle)
	}
	signedIn := probe && m.signedIn(ctx, s)

	s.mu.Lock()
	s.polling = false
	if signedIn && !s.finished() {
		s.state = StateSucceeded
	}
	done := signedIn && s.state == StateSucceeded
	v := s.view()
	s.mu.Unlock()
	if done {
		m.cli.closeTerminal(code, handle)
		if m.onDone != nil {
			m.onDone(ctx, s.tenantID, s.serverID)
		}
	}
	return v, nil
}

func (m *LoginManager) signedIn(ctx context.Context, s *loginSession) bool {
	raw, err := m.cli.runOnHost(ctx, s.code, "orca account list --json")
	if err != nil {
		return false
	}
	return accountCounts(raw)[s.agent] > s.baseline[s.agent]
}

func validLoginInput(text string) bool {
	if text == "" || len(text) > maxLoginInput {
		return false
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (m *LoginManager) Input(ctx context.Context, tenantID, serverID, id uuid.UUID, text string) error {
	if !validLoginInput(text) {
		return ErrLoginInput
	}
	s, err := m.get(tenantID, serverID, id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.state != StateAwaitingInput {
		s.mu.Unlock()
		return ErrLoginInput
	}
	s.sent = append(s.sent, text)
	code, handle := s.code, s.handle
	s.mu.Unlock()
	return m.cli.sendTerminal(ctx, code, handle, text, false)
}

func (m *LoginManager) Cancel(ctx context.Context, tenantID, serverID, id uuid.UUID) error {
	s, err := m.get(tenantID, serverID, id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	s.mu.Lock()
	code, handle, wasFinished := s.code, s.handle, s.finished()
	s.mu.Unlock()
	if handle == "" {
		return nil
	}
	if !wasFinished {
		_ = m.cli.sendTerminal(ctx, code, handle, "", true)
	}
	m.cli.closeTerminal(code, handle)
	return nil
}
