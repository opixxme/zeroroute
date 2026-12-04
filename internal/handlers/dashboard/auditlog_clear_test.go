// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"9routerx/proxy/internal/db"

	"github.com/go-chi/chi/v5"
)

// TestHandleClearAuditLogs pins the manual clear endpoint: all rows go by
// default, ?before=<RFC3339> clears only older rows, and a bad timestamp is a
// 400 rather than a silent no-op.
func TestHandleClearAuditLogs(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	seed := []db.AuditLogEntry{
		{Timestamp: "2026-01-01T10:00:00Z", Actor: "dashboard", Action: "old"},
		{Timestamp: "2026-02-01T10:00:00Z", Actor: "dashboard", Action: "new"},
	}
	for _, e := range seed {
		if err := repo.InsertAuditLog(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	r := chi.NewRouter()
	h := NewDashboardHandler(repo)
	r.Delete("/api/audit", h.HandleClearAuditLogs)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/audit?before=2026-01-15T00:00:00Z", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear before status = %d: %s", rec.Code, rec.Body.String())
	}
	entries, err := repo.ListAuditLogs(ctx, 100, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Action != "new" {
		t.Fatalf("after clear-before entries = %+v", entries)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/audit", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear all status = %d: %s", rec.Code, rec.Body.String())
	}
	entries, err = repo.ListAuditLogs(ctx, 100, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("after clear-all entries = %+v", entries)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/audit?before=not-a-time", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad timestamp status = %d, want 400", rec.Code)
	}
}
