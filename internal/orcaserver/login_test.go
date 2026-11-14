package orcaserver

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeHost struct {
	mu       sync.Mutex
	accounts string
	reads    []string
	sent     []string
	closed   []string
	openErr  error
}

const (
	signedOutJSON = `{"ok":true,"result":{"claude":{"accounts":[],"activeAccountId":null}}}`
	signedInJSON  = `{"ok":true,"result":{"claude":{"accounts":[{"id":"a1"}],"activeAccountId":"a1"}}}`
)

func (f *fakeHost) openTerminal(context.Context, string, string) (string, error) {
	return "term_1", f.openErr
}

func (f *fakeHost) sendTerminal(_ context.Context, _, _, text string, interrupt bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interrupt {
		text = "<interrupt>"
	}
	f.sent = append(f.sent, text)
	return nil
}

func (f *fakeHost) readTerminal(context.Context, string, string, string) (termRead, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reads) == 0 {
		return termRead{Cursor: "n"}, nil
	}
	l := f.reads[0]
	f.reads = f.reads[1:]
	return termRead{Lines: strings.Split(l, "\n"), Cursor: "n"}, nil
}

func (f *fakeHost) closeTerminal(_, handle string) {
	f.mu.Lock()
	f.closed = append(f.closed, handle)
	f.mu.Unlock()
}

func (f *fakeHost) runOnHost(_ context.Context, _, cmd string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []byte(f.accounts), nil
}

func newTestManager(f *fakeHost) (*LoginManager, *time.Time, *int) {
	clock := time.Now()
	done := 0
	m := NewLoginManager(f, func(context.Context, uuid.UUID, uuid.UUID) { done++ })
	m.now = func() time.Time { return clock }
	return m, &clock, &done
}

func TestLoginFlowSucceedsWhenAccountAppears(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON, reads: []string{"visit: https://x.test/auth\nPaste code here if prompted >"}}
	m, clock, done := newTestManager(f)
	tenant, server := uuid.New(), uuid.New()
	v, err := m.Start(context.Background(), tenant, server, "code", "claude", "")
	if err != nil || v.State != StateStarting || f.sent[0] != "orca account add --agent claude" {
		t.Fatalf("start: %+v %v sent=%v", v, err, f.sent)
	}
	id := uuid.MustParse(v.SessionID)
	v, _ = m.Poll(context.Background(), tenant, server, id)
	if v.State != StateAwaitingInput || v.URL != "https://x.test/auth" || !v.PromptsInput {
		t.Fatalf("poll1: %+v", v)
	}
	f.accounts = signedInJSON
	*clock = clock.Add(loginProbeEvery + time.Second)
	v, _ = m.Poll(context.Background(), tenant, server, id)
	if v.State != StateSucceeded || *done != 1 || len(f.closed) != 1 {
		t.Fatalf("poll2: %+v done=%d closed=%v", v, *done, f.closed)
	}
}

func TestLoginLaunchFailure(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON, reads: []string{"Could not launch `codex`. (spawn codex ENOENT)"}}
	m, _, _ := newTestManager(f)
	tenant, server := uuid.New(), uuid.New()
	v, _ := m.Start(context.Background(), tenant, server, "code", "codex", "")
	v, _ = m.Poll(context.Background(), tenant, server, uuid.MustParse(v.SessionID))
	if v.State != StateFailed || v.Error == "" {
		t.Fatalf("got %+v", v)
	}
}

func TestLoginTenantIsolationAndBusy(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON}
	m, _, _ := newTestManager(f)
	tenant, server := uuid.New(), uuid.New()
	v, _ := m.Start(context.Background(), tenant, server, "code", "claude", "")
	id := uuid.MustParse(v.SessionID)
	if _, err := m.Poll(context.Background(), uuid.New(), server, id); !errors.Is(err, ErrLoginNotFound) {
		t.Fatalf("cross-tenant poll err = %v", err)
	}
	if err := m.Cancel(context.Background(), uuid.New(), server, id); !errors.Is(err, ErrLoginNotFound) {
		t.Fatalf("cross-tenant cancel err = %v", err)
	}
	if _, err := m.Start(context.Background(), tenant, server, "code", "claude", ""); !errors.Is(err, ErrLoginBusy) {
		t.Fatalf("second start err = %v", err)
	}
	if _, err := m.Start(context.Background(), tenant, server, "code", "claude; rm", ""); !errors.Is(err, ErrLoginAgent) {
		t.Fatalf("bad agent err = %v", err)
	}
	if _, err := m.Start(context.Background(), tenant, uuid.New(), "code", "claude", "a b"); !errors.Is(err, ErrLoginLabel) {
		t.Fatalf("bad label err = %v", err)
	}
}

func TestLoginInputValidationAndCancel(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON, reads: []string{"Paste code here if prompted >"}}
	m, _, _ := newTestManager(f)
	ctx := context.Background()
	tenant, server := uuid.New(), uuid.New()
	v, _ := m.Start(ctx, tenant, server, "code", "claude", "")
	id := uuid.MustParse(v.SessionID)
	if err := m.Input(ctx, tenant, server, id, "abc"); !errors.Is(err, ErrLoginInput) {
		t.Fatalf("input before prompt err = %v", err)
	}
	v, _ = m.Poll(ctx, tenant, server, id)
	if v.State != StateAwaitingInput {
		t.Fatalf("state = %s", v.State)
	}
	for _, bad := range []string{"", "a\nb", "a\x03b", strings.Repeat("x", maxLoginInput+1)} {
		if err := m.Input(ctx, tenant, server, id, bad); !errors.Is(err, ErrLoginInput) {
			t.Fatalf("input %q err = %v", bad[:min(len(bad), 5)], err)
		}
	}
	if err := m.Input(ctx, tenant, server, id, "s3cret"); err != nil {
		t.Fatal(err)
	}
	f.reads = []string{"> s3cret"}
	v, _ = m.Poll(ctx, tenant, server, id)
	if strings.Contains(v.Tail, "s3cret") {
		t.Fatalf("pasted input echoed in tail: %q", v.Tail)
	}
	if err := m.Cancel(ctx, tenant, server, id); err != nil {
		t.Fatal(err)
	}
	if len(f.closed) != 1 || f.sent[len(f.sent)-1] != "<interrupt>" {
		t.Fatalf("closed=%v sent=%v", f.closed, f.sent)
	}
	if _, err := m.Poll(ctx, tenant, server, id); !errors.Is(err, ErrLoginNotFound) {
		t.Fatalf("poll after cancel err = %v", err)
	}
}

func TestLoginRetryAfterFailure(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON, reads: []string{"Could not launch `claude`"}}
	m, _, _ := newTestManager(f)
	ctx := context.Background()
	tenant, server := uuid.New(), uuid.New()
	v, _ := m.Start(ctx, tenant, server, "code", "claude", "")
	v, _ = m.Poll(ctx, tenant, server, uuid.MustParse(v.SessionID))
	if v.State != StateFailed || len(f.closed) != 1 {
		t.Fatalf("state=%s closed=%v", v.State, f.closed)
	}
	if _, err := m.Start(ctx, tenant, server, "code", "claude", ""); err != nil {
		t.Fatalf("retry after failure err = %v", err)
	}
}

func TestLoginSweepClosesExpired(t *testing.T) {
	f := &fakeHost{accounts: signedOutJSON}
	m, clock, _ := newTestManager(f)
	if _, err := m.Start(context.Background(), uuid.New(), uuid.New(), "code", "claude", ""); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(loginTTL + time.Second)
	m.Sweep()
	if len(f.closed) != 1 {
		t.Fatalf("closed = %v", f.closed)
	}
}

func TestRemoveAccountValidates(t *testing.T) {
	f := &fakeHost{accounts: `{"ok":true,"result":{}}`}
	m, _, _ := newTestManager(f)
	ctx := context.Background()
	if err := m.RemoveAccount(ctx, "c", "claude", "a1"); !errors.Is(err, ErrAccountAgent) {
		t.Fatalf("err = %v", err)
	}
	if err := m.RemoveAccount(ctx, "c", "devin", "a1; ls"); !errors.Is(err, ErrAccountID) {
		t.Fatalf("err = %v", err)
	}
	if err := m.RemoveAccount(ctx, "c", "devin", "a1"); err != nil {
		t.Fatal(err)
	}
}

func TestAccountsIncludesRateLimitsForKnownAgents(t *testing.T) {
	f := &fakeHost{accounts: `{"ok":true,"result":{"claude":{"accounts":[{"id":"a1"}]},"codex":{"accounts":[]},"rateLimits":{"claude":{"status":"ok","session":{"usedPercent":33}},"codex":null,"gemini":{"status":"ok"}}}}`}
	m, _, _ := newTestManager(f)
	res, err := m.Accounts(context.Background(), "code")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.RateLimits) != 1 || !strings.Contains(string(res.RateLimits["claude"]), "33") {
		t.Fatalf("rateLimits = %v", res.RateLimits)
	}
	if !res.Agents["claude"].SignedIn || res.Agents["codex"].SignedIn {
		t.Fatalf("agents = %+v", res.Agents)
	}
}
