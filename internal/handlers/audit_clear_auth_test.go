// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"9routerx/proxy/internal/db"

	"github.com/go-chi/chi/v5"
)

// TestDeleteAuditRequiresAdmin pins that the destructive audit clear route
// lives in the admin-only group: an anonymous caller must be rejected.
func TestDeleteAuditRequiresAdmin(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/audit", nil))
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("anonymous DELETE /api/audit status = %d, want 401/403", rec.Code)
	}
}
