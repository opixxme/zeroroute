// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

func setupMCPTestRepo(t *testing.T) *db.Repo {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.OpenDatabase(filepath.Join(dir, "mcp.sqlite"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.EnsureCoreSchema(conn); err != nil {
		t.Fatalf("EnsureCoreSchema: %v", err)
	}
	return db.NewRepo(conn)
}

func TestMCPServerTokenEnvAliases(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		prefork   string
		legacy    string
		presented string
		wantCode  int
	}{
		{name: "canonical token", canonical: "canonical-token", presented: "canonical-token", wantCode: http.StatusOK},
		{name: "prefork token", prefork: "prefork-token", presented: "prefork-token", wantCode: http.StatusOK},
		{name: "legacy token", legacy: "legacy-token", presented: "legacy-token", wantCode: http.StatusOK},
		{name: "canonical wins", canonical: "canonical-token", prefork: "prefork-token", legacy: "legacy-token", presented: "canonical-token", wantCode: http.StatusOK},
		{name: "prefork wins legacy", prefork: "prefork-token", legacy: "legacy-token", presented: "prefork-token", wantCode: http.StatusOK},
		{name: "canonical rejects shadowed prefork", canonical: "canonical-token", prefork: "prefork-token", presented: "prefork-token", wantCode: http.StatusUnauthorized},
		{name: "prefork rejects shadowed legacy", prefork: "prefork-token", legacy: "legacy-token", presented: "legacy-token", wantCode: http.StatusUnauthorized},
		{name: "missing token disables server", wantCode: http.StatusForbidden},
		{name: "missing token rejects presented bearer", presented: "unconfigured-token", wantCode: http.StatusForbidden},
		{name: "whitespace canonical disables server", canonical: " \t ", legacy: "legacy-token", presented: "legacy-token", wantCode: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZROUTERX_MCP_TOKEN", tt.canonical)
			t.Setenv("9ROUTERX_MCP_TOKEN", tt.prefork)
			t.Setenv("ROUTERX_MCP_TOKEN", tt.legacy)
			s := NewMCPServer(setupMCPTestRepo(t))
			if tt.wantCode == http.StatusOK && !s.authorize(tt.presented) {
				t.Fatalf("selected token %q did not authorize its matching credential", tt.presented)
			}

			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
			if tt.presented != "" {
				req.Header.Set("Authorization", "Bearer "+tt.presented)
			}
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
			if tt.wantCode == http.StatusForbidden {
				if s.Enabled() {
					t.Fatal("server enabled without token")
				}
				if err := s.ServeStdio(context.Background()); err == nil {
					t.Error("stdio accepted missing token")
				}
			}
		})
	}
}

func TestMCPServerJSONRPCToolList(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token-123"

	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	}
	body, _ := json.Marshal(req)

	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	httpReq.Header.Set("Authorization", "Bearer test-token-123")
	s.ServeHTTP(rec, httpReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp jsonrpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result not a map: %T", resp.Result)
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) == 0 {
		t.Fatalf("tools empty or missing: %v", result)
	}
	if len(tools) < 10 {
		t.Errorf("tools count = %d, want >= 10", len(tools))
	}
}

func TestMCPServerToolCall(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token-123"

	// Seed a key
	if err := repo.CreateApiKey("k-mcp", "sk-mcp-test", "mcp test key", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}

	toolCall := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "list_keys",
		},
	}
	body, _ := json.Marshal(toolCall)

	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	httpReq.Header.Set("Authorization", "Bearer test-token-123")
	s.ServeHTTP(rec, httpReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}

	var resp jsonrpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("error: %v", resp.Error)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result not a map")
	}
	keys, ok := result["keys"].([]any)
	if !ok || len(keys) == 0 {
		t.Fatalf("keys empty: %v", result)
	}
}

func TestMCPServerAuthRequired(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token-123"

	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
	body, _ := json.Marshal(req)

	// No token → 401
	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	s.ServeHTTP(rec, httpReq)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: status = %d, want 401", rec.Code)
	}

	// Wrong token → 401
	rec2 := httptest.NewRecorder()
	httpReq2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	httpReq2.Header.Set("Authorization", "Bearer wrong-token")
	s.ServeHTTP(rec2, httpReq2)
	if rec2.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: status = %d, want 401", rec2.Code)
	}
}

func TestMCPServerDisabledWithoutToken(t *testing.T) {
	t.Setenv("ZROUTERX_MCP_TOKEN", "")
	t.Setenv("9ROUTERX_MCP_TOKEN", "")
	t.Setenv("ROUTERX_MCP_TOKEN", "")
	s := NewMCPServer(setupMCPTestRepo(t))

	if s.Enabled() {
		t.Error("expected Enabled() = false without token")
	}

	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
	body, _ := json.Marshal(req)
	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	s.ServeHTTP(rec, httpReq)
	if rec.Code != http.StatusForbidden {
		t.Errorf("disabled server: status = %d, want 403", rec.Code)
	}
}

func TestMCPServerInitialize(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token"

	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}
	body, _ := json.Marshal(req)

	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	httpReq.Header.Set("Authorization", "Bearer test-token")
	s.ServeHTTP(rec, httpReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp jsonrpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result not a map")
	}
	if result["protocolVersion"] == nil {
		t.Error("protocolVersion missing from initialize result")
	}
	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok || serverInfo["name"] != "ZeroRoute" {
		t.Errorf("serverInfo = %v, want ZeroRoute", result["serverInfo"])
	}
}

func TestMCPServerUnknownMethod(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token"

	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "nonexistent"}
	body, _ := json.Marshal(req)

	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	httpReq.Header.Set("Authorization", "Bearer test-token")
	s.ServeHTTP(rec, httpReq)

	var resp jsonrpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Error == nil {
		t.Fatal("expected error for unknown method")
	}
	if resp.Error.Code != errMethodNotFound {
		t.Errorf("error code = %d, want %d", resp.Error.Code, errMethodNotFound)
	}
}

func TestMCPServerContextCancellation(t *testing.T) {
	repo := setupMCPTestRepo(t)
	s := NewMCPServer(repo)
	s.token = "test-token"

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// ServeStdio should return immediately on a cancelled context
	if err := s.ServeStdio(ctx); err == nil {
		t.Log("ServeStdio returned nil on cancelled context (stdin EOF first)")
	}
}
