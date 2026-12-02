package dashboard

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/vault"
)

func TestConnectionEditVaultRoundTrip(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	if err := db.EnsureAdditiveColumns(repo.RawDB()); err != nil {
		t.Fatal(err)
	}
	v, err := vault.New([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	repo.SetVault(v)
	const id = "edit-roundtrip"
	if err := repo.CreateProviderConnection(id, "openai", "apikey", "Account", "fixture-old-key"); err != nil {
		t.Fatal(err)
	}
	router := setupTestRouter(repo)
	for _, body := range []string{
		`{"apiKey":"fixture-new-key","name":"Rotated"}`,
		`{"name":"Renamed without replacing key"}`,
		`{"apiKey":"   "}`,
	} {
		req := httptest.NewRequest(http.MethodPut, "/api/connections/"+id, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("edit status = %d", rec.Code)
		}
		if data := readConnectionData(t, repo, id); data["apiKey"] != "fixture-new-key" {
			t.Fatal("saved key did not survive hydrated read after edit")
		}
		var raw string
		if err := repo.RawDB().QueryRow("SELECT data FROM providerConnections WHERE id = ?", id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "fixture-new-key") {
			t.Fatal("saved key is plaintext at rest")
		}
	}
}

// The media connection form submits the legacy key spelling.
func TestCreateConnectionAcceptsMediaKey(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	req := httptest.NewRequest(http.MethodPost, "/api/connections", bytes.NewBufferString(
		`{"id":"media-key-regression","provider":"openai","authType":"apikey","name":"Media","key":"fixture-media-key"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}
	if data := readConnectionData(t, repo, "media-key-regression"); data["apiKey"] != "fixture-media-key" {
		t.Fatal("media form key was discarded on create")
	}
}
