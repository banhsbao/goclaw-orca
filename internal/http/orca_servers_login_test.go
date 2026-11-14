package http

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/orcaserver"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func installLoginFakeOrca(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\ncase \"$1 $2\" in\n" +
		"\"worktree list\") echo '{\"ok\":true,\"result\":{\"worktrees\":[{\"path\":\"/w\",\"isMainWorktree\":true}]}}' ;;\n" +
		"\"terminal create\") echo '{\"ok\":true,\"result\":{\"terminal\":{\"handle\":\"term_x\"}}}' ;;\n" +
		"\"terminal send\") echo '{\"ok\":true,\"result\":{}}' ;;\n" +
		"\"terminal close\") echo '{\"ok\":true,\"result\":{}}' ;;\n" +
		"\"terminal read\") echo '{\"ok\":true,\"result\":{\"terminal\":{\"status\":\"running\",\"tail\":[\"{\\\"ok\\\":true,\\\"result\\\":{\\\"claude\\\":{\\\"accounts\\\":[]}}}\",\"visit: https://x.test/auth\"],\"nextCursor\":\"1\"}}}' ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(dir, "orca"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

func newLoginTestMux(t *testing.T) (*http.ServeMux, *memOrcaStore, string) {
	t.Helper()
	installLoginFakeOrca(t)
	InitGatewayToken(orcaTestToken)
	t.Cleanup(func() { InitGatewayToken("") })
	ms := newMemOrcaStore()
	h := NewOrcaServersHandler(ms, oauthAdminTS{}, orcaserver.NewChecker())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.EnableLogin(ctx)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	id := orcaCreate(t, mux, "prod")
	ms.rows[uuid.MustParse(id)].LastStatus = store.OrcaServerStatusHealthy
	return mux, ms, id
}

func TestOrcaLoginStartPollCancel(t *testing.T) {
	mux, _, id := newLoginTestMux(t)
	base := "/v1/orca-servers/" + id + "/logins"
	rec := orcaDo(mux, "POST", base, `{"agent":"claude"}`, nil)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	var view struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &view)

	if rec := orcaDo(mux, "POST", base, `{"agent":"claude"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("second start: %d", rec.Code)
	}
	rec = orcaDo(mux, "GET", base+"/"+view.SessionID, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"url":"https://x.test/auth"`) {
		t.Fatalf("poll: %d %s", rec.Code, rec.Body)
	}
	if rec := orcaDo(mux, "POST", base+"/"+view.SessionID+"/input", `{"text":"abc"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("input: %d %s", rec.Code, rec.Body)
	}
	if rec := orcaDo(mux, "DELETE", base+"/"+view.SessionID, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d", rec.Code)
	}
	if rec := orcaDo(mux, "GET", base+"/"+view.SessionID, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("poll after cancel: %d", rec.Code)
	}
}

func TestOrcaLoginRejectsBadAgentAndUnhealthyServer(t *testing.T) {
	mux, ms, id := newLoginTestMux(t)
	base := "/v1/orca-servers/" + id + "/logins"
	if rec := orcaDo(mux, "POST", base, `{"agent":"bash"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad agent: %d", rec.Code)
	}
	if rec := orcaDo(mux, "DELETE", "/v1/orca-servers/"+id+"/accounts/claude/a1", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("rm claude: %d", rec.Code)
	}
	ms.rows[uuid.MustParse(id)].LastStatus = store.OrcaServerStatusError
	if rec := orcaDo(mux, "POST", base, `{"agent":"claude"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("unhealthy: %d", rec.Code)
	}
	if rec := orcaDo(mux, "GET", "/v1/orca-servers/"+id+"/accounts", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("accounts unhealthy: %d", rec.Code)
	}
}
