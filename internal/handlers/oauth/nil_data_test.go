package oauth

import (
	"path/filepath"
	"testing"

	"9routerx/proxy/internal/db"
	"9routerx/proxy/internal/models"
)

// Regression for the nil-map class in updateConnectionFreebuffModel (freebuff_session.go).
// It unmarshals the connection's stored `data` column into a map, then writes
// freebuffModel/assignedModel into it. A `data` column holding the JSON literal `null`
// unmarshals without error and leaves the map nil, so the write panicked with
// "assignment to entry in nil map". The existing code already fell back to an empty map on
// an unmarshal ERROR; the guard extends that to the `null` case (unmarshal succeeds, map nil).
//
// updateConnectionFreebuffModel ignores the DB write error (`_ = repo.UpdateConnectionData`),
// so a real repo over a tableless temp DB exercises the guard cleanly: without the fix it
// panics at the map write (before any DB call); with the fix the missing-table DB error is
// ignored and the call returns.
func TestNilDataDoesNotPanicUpdateConnectionFreebuffModel(t *testing.T) {
	sqlDB, err := db.OpenDatabase(filepath.Join(t.TempDir(), "oauth-nil.sqlite"))
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	defer sqlDB.Close()
	repo := db.NewRepo(sqlDB)

	for _, model := range []string{"some-model", ""} {
		model := model
		t.Run("model="+model, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("updateConnectionFreebuffModel PANIC on conn.Data=\"null\" model=%q: %v", model, p)
				}
			}()
			updateConnectionFreebuffModel(repo, &models.ProviderConnection{ID: "c1", Data: "null"}, model)
		})
	}
}
