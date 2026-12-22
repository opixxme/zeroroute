// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateConnectionRejectsLoopbackBaseURL(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	rec := postConnection(t, router, `{
		"provider": "clinepass",
		"authType": "apikey",
		"name": "Local endpoint",
		"providerSpecificData": {"baseUrl": "http://127.0.0.1:9"}
	}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/connections with loopback baseUrl = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}

	connections, err := repo.GetProviderConnections("clinepass", false)
	if err != nil {
		t.Fatalf("list connections: %v", err)
	}
	if len(connections) != 0 {
		t.Fatalf("loopback connection was stored: %d row(s)", len(connections))
	}
}

func TestUpdateConnectionRejectsLoopbackBaseURL(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	const connectionID = "conn-test-update-loopback"
	if err := repo.CreateProviderConnection(connectionID, "clinepass", "apikey", "Cline Conn", "test-key"); err != nil {
		t.Fatalf("create connection: %v", err)
	}
	initialData := `{"providerSpecificData":{"baseUrl":"https://api.example.com"}}`
	if err := repo.UpdateConnectionData(connectionID, initialData); err != nil {
		t.Fatalf("initialize connection data: %v", err)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/connections/"+connectionID, bytes.NewBufferString(`{"providerSpecificData":{"baseUrl":"http://127.0.0.1:9"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.10:1234"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT /api/connections/%s with loopback baseUrl = %d, want 400 (%s)", connectionID, rec.Code, rec.Body.String())
	}
	connection, err := repo.GetProviderConnectionByID(connectionID)
	if err != nil {
		t.Fatalf("reload connection: %v", err)
	}
	if connection.Data != initialData {
		t.Fatalf("rejected update changed stored data: got %s, want %s", connection.Data, initialData)
	}
}
