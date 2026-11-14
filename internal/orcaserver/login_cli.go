package orcaserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	errNoWorktree  = errors.New("orca host has no worktree to open a terminal in")
	errProbeFailed = errors.New("orca host command did not return a result")
)

const (
	terminalPollInterval = 500 * time.Millisecond
	terminalCloseTimeout = 10 * time.Second
)

type termRead struct {
	Status string
	Lines  []string
	Cursor string
}

type hostCLI interface {
	openTerminal(ctx context.Context, code, title string) (string, error)
	sendTerminal(ctx context.Context, code, handle, text string, interrupt bool) error
	readTerminal(ctx context.Context, code, handle, cursor string) (termRead, error)
	closeTerminal(code, handle string)
	runOnHost(ctx context.Context, code, command string) ([]byte, error)
}

type cliEnvelope struct {
	OK     *bool           `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Checker) call(ctx context.Context, code string, args ...string) (json.RawMessage, error) {
	res, err := c.run(ctx, code, args...)
	if err != nil {
		return nil, err
	}
	if res.timedOut {
		return nil, fmt.Errorf("orca %s timed out", args[0])
	}
	var env cliEnvelope
	if jerr := json.Unmarshal(res.stdout, &env); jerr != nil || env.OK == nil {
		if res.runErr != nil {
			return nil, fmt.Errorf("orca %s failed: %w", args[0], res.runErr)
		}
		return nil, fmt.Errorf("orca %s returned unreadable output", args[0])
	}
	if !*env.OK {
		return nil, fmt.Errorf("orca %s: %s", args[0], env.Error.Message)
	}
	return env.Result, nil
}

func (c *Checker) pickWorktree(ctx context.Context, code string) (string, error) {
	raw, err := c.call(ctx, code, "worktree", "list", "--json")
	if err != nil {
		return "", err
	}
	var out struct {
		Worktrees []struct {
			Path   string `json:"path"`
			IsMain bool   `json:"isMainWorktree"`
		} `json:"worktrees"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	pick := ""
	for _, w := range out.Worktrees {
		if w.Path == "" {
			continue
		}
		if pick == "" || w.IsMain {
			pick = w.Path
		}
	}
	if pick == "" {
		return "", errNoWorktree
	}
	return "path:" + pick, nil
}

func (c *Checker) openTerminal(ctx context.Context, code, title string) (string, error) {
	wt, err := c.pickWorktree(ctx, code)
	if err != nil {
		return "", err
	}
	raw, err := c.call(ctx, code, "terminal", "create", "--worktree", wt, "--title", title, "--json")
	if err != nil {
		return "", err
	}
	var out struct {
		Terminal struct {
			Handle string `json:"handle"`
		} `json:"terminal"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Terminal.Handle == "" {
		return "", errors.New("orca terminal create returned no handle")
	}
	return out.Terminal.Handle, nil
}

func (c *Checker) sendTerminal(ctx context.Context, code, handle, text string, interrupt bool) error {
	args := []string{"terminal", "send", "--terminal", handle}
	if interrupt {
		args = append(args, "--interrupt")
	} else {
		args = append(args, "--text", text, "--enter")
	}
	_, err := c.call(ctx, code, append(args, "--json")...)
	return err
}

func (c *Checker) readTerminal(ctx context.Context, code, handle, cursor string) (termRead, error) {
	args := []string{"terminal", "read", "--terminal", handle, "--json"}
	if cursor != "" {
		args = append(args, "--cursor", cursor)
	}
	raw, err := c.call(ctx, code, args...)
	if err != nil {
		return termRead{}, err
	}
	var out struct {
		Terminal struct {
			Status     string   `json:"status"`
			Tail       []string `json:"tail"`
			NextCursor string   `json:"nextCursor"`
		} `json:"terminal"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return termRead{}, err
	}
	return termRead{Status: out.Terminal.Status, Lines: out.Terminal.Tail, Cursor: out.Terminal.NextCursor}, nil
}

func (c *Checker) closeTerminal(code, handle string) {
	ctx, cancel := context.WithTimeout(context.Background(), terminalCloseTimeout)
	defer cancel()
	_, _ = c.call(ctx, code, "terminal", "close", "--terminal", handle, "--json")
}

func (c *Checker) runOnHost(ctx context.Context, code, command string) ([]byte, error) {
	handle, err := c.openTerminal(ctx, code, "goclaw-probe")
	if err != nil {
		return nil, err
	}
	defer c.closeTerminal(code, handle)
	if err := c.sendTerminal(ctx, code, handle, command, false); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(c.timeout())
	var text strings.Builder
	cursor := ""
	for {
		r, err := c.readTerminal(ctx, code, handle, cursor)
		if err != nil {
			return nil, err
		}
		if len(r.Lines) > 0 {
			text.WriteString(strings.Join(r.Lines, "\n"))
			text.WriteByte('\n')
		}
		cursor = r.Cursor
		if raw, ok := extractJSONResult(text.String()); ok {
			return raw, nil
		}
		if time.Now().After(deadline) {
			return nil, errProbeFailed
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(terminalPollInterval):
		}
	}
}
