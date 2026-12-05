// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//go:build !windows

package oauth

import (
	"encoding/binary"
	json "encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

// startLeaseTestBroker serves canned status replies on a unix socket under
// dataDir/run, with a valid capability file next to it.
func startLeaseTestBroker(t *testing.T, dataDir string) {
	t.Helper()
	run := filepath.Join(dataDir, "run")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "mcode-auth-lease-v1.cap"), []byte(strings.Repeat("A", 43)), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(run, "mcode-auth-lease-v1.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var prefix [4]byte
				if _, err := io.ReadFull(c, prefix[:]); err != nil {
					return
				}
				n := binary.BigEndian.Uint32(prefix[:])
				if n == 0 || n > 64*1024 {
					return
				}
				payload := make([]byte, n)
				if _, err := io.ReadFull(c, payload); err != nil {
					return
				}
				resp, _ := json.Marshal(map[string]any{
					"ok": true,
					"result": map[string]any{
						"status":      "authenticated",
						"generation":  3,
						"expiresAtMs": 9999999999999,
						"accessToken": "broker-token",
					},
				})
				frame := make([]byte, 4+len(resp))
				binary.BigEndian.PutUint32(frame, uint32(len(resp)))
				copy(frame[4:], resp)
				_, _ = c.Write(frame)
			}(conn)
		}
	}()
}

func TestHandleMinimaxLeaseConnect_CreatesLeaseConnection(t *testing.T) {
	database, cleanup := setupOAuthTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)
	handler := NewOAuthHandler(repo)

	dataDir, err := os.MkdirTemp("", "zrxlease")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dataDir) })
	startLeaseTestBroker(t, dataDir)

	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/oauth/minimax-code/lease-connect",
			strings.NewReader(`{"dataDir":"`+dataDir+`"}`))
		req.SetPathValue("provider", "minimax-code")
		rec := httptest.NewRecorder()
		handler.HandleMinimaxLeaseConnect(rec, req)
		return rec
	}

	rec := call()
	if rec.Code != http.StatusOK {
		t.Fatalf("connect status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK       bool   `json:"ok"`
		ID       string `json:"id"`
		Name     string `json:"name"`
		Existing bool   `json:"existing"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal connect response: %v", err)
	}
	if !out.OK || out.ID == "" || out.Existing {
		t.Fatalf("connect = %+v, want ok with a new id", out)
	}
	if out.Name != "MiniMax Desktop (Lease)" {
		t.Errorf("name = %q, want MiniMax Desktop (Lease)", out.Name)
	}

	// The stored row holds no tokens at all — the broker owns them.
	var authType, rawData string
	if err := database.QueryRow("SELECT authType, data FROM providerConnections WHERE id = ?", out.ID).Scan(&authType, &rawData); err != nil {
		t.Fatalf("read stored connection: %v", err)
	}
	if authType != "mcode-lease" {
		t.Errorf("authType = %q, want mcode-lease", authType)
	}
	if strings.Contains(rawData, "broker-token") || strings.Contains(rawData, "accessToken") || strings.Contains(rawData, "refreshToken") {
		t.Errorf("stored data must not carry tokens: %s", rawData)
	}
	if !strings.Contains(rawData, "mcodeDataDir") {
		t.Errorf("stored data must carry mcodeDataDir: %s", rawData)
	}

	// Second connect is idempotent: same id, existing=true, still one row.
	rec2 := call()
	var out2 struct {
		OK       bool   `json:"ok"`
		ID       string `json:"id"`
		Existing bool   `json:"existing"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &out2); err != nil {
		t.Fatalf("unmarshal second connect: %v", err)
	}
	if !out2.Existing || out2.ID != out.ID {
		t.Errorf("second connect = %+v, want existing=true with id %q", out2, out.ID)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM providerConnections WHERE provider = 'minimax-code'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("lease connections = %d, want 1", count)
	}
}
