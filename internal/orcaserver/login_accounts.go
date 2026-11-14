package orcaserver

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
)

var (
	ErrAccountAgent = errors.New("only opencode and devin accounts can be removed")
	ErrAccountID    = errors.New("invalid account id")
	accountIDRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

type AgentAccounts struct {
	Accounts        json.RawMessage `json:"accounts"`
	ActiveAccountID json.RawMessage `json:"activeAccountId"`
	SignedIn        bool            `json:"signedIn"`
}

type AccountsResult struct {
	Agents     map[string]AgentAccounts   `json:"agents"`
	RateLimits map[string]json.RawMessage `json:"rateLimits"`
}

func (m *LoginManager) Accounts(ctx context.Context, pairingCode string) (AccountsResult, error) {
	raw, err := m.cli.runOnHost(ctx, pairingCode, "orca account list --json")
	if err != nil {
		return AccountsResult{}, err
	}
	var out struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return AccountsResult{}, err
	}
	res := AccountsResult{Agents: map[string]AgentAccounts{}, RateLimits: map[string]json.RawMessage{}}
	var limits map[string]json.RawMessage
	_ = json.Unmarshal(out.Result["rateLimits"], &limits)
	for agent := range loginAgents {
		if v, ok := limits[agent]; ok && string(v) != "null" {
			res.RateLimits[agent] = v
		}
	}
	for agent := range loginAgents {
		v, ok := out.Result[agent]
		if !ok {
			continue
		}
		var e struct {
			Accounts        json.RawMessage `json:"accounts"`
			ActiveAccountID json.RawMessage `json:"activeAccountId"`
		}
		if json.Unmarshal(v, &e) != nil {
			continue
		}
		res.Agents[agent] = AgentAccounts{Accounts: e.Accounts, ActiveAccountID: e.ActiveAccountID,
			SignedIn: accountCounts(raw)[agent] > 0}
	}
	return res, nil
}

func (m *LoginManager) RemoveAccount(ctx context.Context, pairingCode, agent, accountID string) error {
	if agent != "opencode" && agent != "devin" {
		return ErrAccountAgent
	}
	if !accountIDRe.MatchString(accountID) {
		return ErrAccountID
	}
	raw, err := m.cli.runOnHost(ctx, pairingCode, "orca account rm --agent "+agent+" --account "+accountID+" --json")
	if err != nil {
		return err
	}
	var env cliEnvelope
	if json.Unmarshal(raw, &env) != nil || env.OK == nil || !*env.OK {
		return errProbeFailed
	}
	return nil
}
