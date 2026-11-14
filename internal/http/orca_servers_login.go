package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/orcaserver"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

func (h *OrcaServersHandler) EnableLogin(ctx context.Context) {
	h.logins = orcaserver.NewLoginManager(h.checker, h.onLoginDone)
	h.logins.StartJanitor(ctx)
}

func (h *OrcaServersHandler) onLoginDone(ctx context.Context, _, serverID uuid.UUID) {
	ctx = context.WithoutCancel(ctx)
	srv, err := h.servers.GetWithSecret(ctx, serverID)
	if err != nil {
		slog.Warn("orca_servers.login_recheck_failed", "id", serverID, "error", err)
		return
	}
	if err := orcaserver.CheckAndStore(ctx, h.servers, h.checker, srv, true); err != nil {
		slog.Warn("orca_servers.login_recheck_failed", "id", serverID, "error", err)
	}
}

func (h *OrcaServersHandler) registerLoginRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/orca-servers/{id}/accounts", h.auth(h.handleAccounts))
	mux.HandleFunc("DELETE /v1/orca-servers/{id}/accounts/{agent}/{accountId}", h.auth(h.handleRemoveAccount))
	mux.HandleFunc("POST /v1/orca-servers/{id}/logins", h.auth(h.handleLoginStart))
	mux.HandleFunc("GET /v1/orca-servers/{id}/logins/{sid}", h.auth(h.handleLoginPoll))
	mux.HandleFunc("POST /v1/orca-servers/{id}/logins/{sid}/input", h.auth(h.handleLoginInput))
	mux.HandleFunc("DELETE /v1/orca-servers/{id}/logins/{sid}", h.auth(h.handleLoginCancel))
}

func (h *OrcaServersHandler) healthyServer(w http.ResponseWriter, r *http.Request) (*store.OrcaServer, bool) {
	id, ok := h.parseID(w, r)
	if !ok {
		return nil, false
	}
	srv, err := h.servers.GetWithSecret(r.Context(), id)
	if err != nil {
		h.writeStoreError(w, r, err, id.String())
		return nil, false
	}
	if srv.LastStatus != store.OrcaServerStatusHealthy {
		writeError(w, http.StatusConflict, protocol.ErrInvalidRequest,
			i18n.T(store.LocaleFromContext(r.Context()), i18n.MsgOrcaLoginHostUnavailable))
		return nil, false
	}
	return srv, true
}

func (h *OrcaServersHandler) writeLoginError(w http.ResponseWriter, r *http.Request, err error) {
	locale := store.LocaleFromContext(r.Context())
	switch {
	case errors.Is(err, orcaserver.ErrLoginNotFound):
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "login session", r.PathValue("sid")))
	case errors.Is(err, orcaserver.ErrLoginBusy):
		writeError(w, http.StatusConflict, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgOrcaLoginBusy))
	case errors.Is(err, orcaserver.ErrLoginNoHost):
		writeError(w, http.StatusConflict, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgOrcaLoginNoWorktree))
	case errors.Is(err, orcaserver.ErrLoginAgent), errors.Is(err, orcaserver.ErrLoginLabel),
		errors.Is(err, orcaserver.ErrLoginInput), errors.Is(err, orcaserver.ErrAccountAgent), errors.Is(err, orcaserver.ErrAccountID):
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidRequest, err.Error()))
	default:
		slog.Warn("orca_servers.login_failed", "error", err)
		writeError(w, http.StatusBadGateway, protocol.ErrInternal, i18n.T(locale, i18n.MsgOrcaLoginHostUnavailable))
	}
}

func (h *OrcaServersHandler) parseSession(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	sid, err := uuid.Parse(r.PathValue("sid"))
	if err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest,
			i18n.T(store.LocaleFromContext(r.Context()), i18n.MsgInvalidID, "login session"))
		return uuid.Nil, false
	}
	return sid, true
}

func (h *OrcaServersHandler) handleAccounts(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.healthyServer(w, r)
	if !ok {
		return
	}
	accounts, err := h.logins.Accounts(r.Context(), srv.PairingCode)
	if err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

func (h *OrcaServersHandler) handleRemoveAccount(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.healthyServer(w, r)
	if !ok {
		return
	}
	if err := h.logins.RemoveAccount(r.Context(), srv.PairingCode, r.PathValue("agent"), r.PathValue("accountId")); err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	h.onLoginDone(r.Context(), srv.TenantID, srv.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *OrcaServersHandler) handleLoginStart(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.healthyServer(w, r)
	if !ok {
		return
	}
	var req struct {
		Agent string `json:"agent"`
		Label string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, orcaServerBodyLimit)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest,
			i18n.T(store.LocaleFromContext(r.Context()), i18n.MsgInvalidRequest, err.Error()))
		return
	}
	view, err := h.logins.Start(r.Context(), srv.TenantID, srv.ID, srv.PairingCode, req.Agent, req.Label)
	if err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (h *OrcaServersHandler) handleLoginPoll(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.healthyServer(w, r)
	if !ok {
		return
	}
	sid, ok := h.parseSession(w, r)
	if !ok {
		return
	}
	view, err := h.logins.Poll(r.Context(), srv.TenantID, srv.ID, sid)
	if err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *OrcaServersHandler) handleLoginInput(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.healthyServer(w, r)
	if !ok {
		return
	}
	sid, ok := h.parseSession(w, r)
	if !ok {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, orcaServerBodyLimit)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest,
			i18n.T(store.LocaleFromContext(r.Context()), i18n.MsgInvalidRequest, "invalid body"))
		return
	}
	if err := h.logins.Input(r.Context(), srv.TenantID, srv.ID, sid, req.Text); err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *OrcaServersHandler) handleLoginCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	srv, err := h.servers.Get(r.Context(), id)
	if err != nil {
		h.writeStoreError(w, r, err, id.String())
		return
	}
	sid, ok := h.parseSession(w, r)
	if !ok {
		return
	}
	if err := h.logins.Cancel(r.Context(), srv.TenantID, srv.ID, sid); err != nil {
		h.writeLoginError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
