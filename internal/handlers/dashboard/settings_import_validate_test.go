// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"archive/zip"
	"bytes"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
)

// Restoring a file that is not a ZeroRoute database backup used to wipe every
// dashboard table first and restore zero rows — a pool.json (accounts +
// router keys, no backup collections) emptied a live gateway in one click.
// The import must refuse such a payload before the wipe, and a genuine
// backup — including one whose collections are all empty — must still pass.
func TestImportValidatesBackupFormat(t *testing.T) {
	tests := []struct {
		name      string
		payload   map[string]any
		wantCode  int
		wantBody  string
		wantWiped bool // whether the seeded connection is gone afterwards
	}{
		{
			name: "pool file with accounts and router keys",
			payload: map[string]any{
				"accounts": []any{map[string]any{"email": "a@example.invalid"}},
				"router":   map[string]any{"prefix": "dp"},
			},
			wantCode:  http.StatusBadRequest,
			wantBody:  "not a ZeroRoute database backup",
			wantWiped: false,
		},
		{
			name:      "empty object",
			payload:   map[string]any{},
			wantCode:  http.StatusBadRequest,
			wantBody:  "not a ZeroRoute database backup",
			wantWiped: false,
		},
		{
			name:      "settings only",
			payload:   map[string]any{"settings": map[string]any{"theme": "dark"}},
			wantCode:  http.StatusBadRequest,
			wantBody:  "not a ZeroRoute database backup",
			wantWiped: false,
		},
		{
			name: "collection is not an array",
			payload: map[string]any{
				"providerConnections": "not-an-array",
			},
			wantCode:  http.StatusBadRequest,
			wantBody:  "must be an array",
			wantWiped: false,
		},
		{
			name: "one empty collection is a backup",
			payload: map[string]any{
				"providerConnections": []any{},
			},
			wantCode:  http.StatusOK,
			wantWiped: true,
		},
		{
			name: "all collections empty is a backup",
			payload: map[string]any{
				"settings":            map[string]any{},
				"providerConnections": []any{},
				"providerNodes":       []any{},
				"proxyPools":          []any{},
				"apiKeys":             []any{},
				"combos":              []any{},
			},
			wantCode:  http.StatusOK,
			wantWiped: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authTestEnv(t)
			repo, cleanup := setupSettingsTestDB(t)
			defer cleanup()
			router := setupTestRouter(repo)
			seedImportConn(t, repo, "conn-seed")

			rec := postImportJSON(t, router, tt.payload, "")
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tt.wantCode, rec.Body.String())
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.wantBody)
			}
			if got := countImportConns(t, repo); tt.wantWiped && got != 0 {
				t.Errorf("seeded connection survived a valid import: %d rows, want 0", got)
			} else if !tt.wantWiped && got != 1 {
				t.Errorf("seeded connection was wiped by a rejected import: %d rows, want 1", got)
			}
			// A real import writes a snapshot next to the test database;
			// remove it so the suite does not litter the shared temp dir.
			removeReportedBackup(t, rec)
		})
	}
}

// The zip lane parses the JSON inside the archive, so it must be validated
// exactly like the plain JSON lane: a pool file zipped up is still a pool file.
func TestImportZipValidatesBackupFormat(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	seedImportConn(t, repo, "conn-seed")

	pool, _ := json.Marshal(map[string]any{
		"accounts": []any{map[string]any{"email": "a@example.invalid"}},
		"router":   map[string]any{"prefix": "dp"},
	})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("pool.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(pool); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(buf.Bytes()))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("zip pool import status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not a ZeroRoute database backup") {
		t.Errorf("zip pool import body %q does not name the problem", rec.Body.String())
	}
	if got := countImportConns(t, repo); got != 1 {
		t.Errorf("seeded connection was wiped by a rejected zip import: %d rows, want 1", got)
	}

	// And a genuine backup inside a zip still restores.
	backup, _ := json.Marshal(map[string]any{
		"providerConnections": []any{
			map[string]any{"id": "conn-new", "provider": "openai", "authType": "apikey", "name": "new", "isActive": true},
		},
		"providerNodes": []any{}, "proxyPools": []any{}, "apiKeys": []any{}, "combos": []any{},
	})
	buf.Reset()
	zw = zip.NewWriter(&buf)
	w, err = zw.Create("backup.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(backup); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(buf.Bytes()))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("zip backup import status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	removeReportedBackup(t, rec)
	if got := countImportConns(t, repo); got != 1 {
		t.Fatalf("live connections after zip backup import = %d, want 1", got)
	}
	var id string
	if err := repo.RawDB().QueryRow(`SELECT id FROM providerConnections`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != "conn-new" {
		t.Fatalf("live connection = %q, want %q", id, "conn-new")
	}
}

// A real import snapshots the live database before wiping it: the snapshot
// must hold the pre-restore rows, and the report must name its path so the
// dashboard can show the operator how to undo the restore.
func TestImportWritesPreRestoreBackup(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	seedImportConn(t, repo, "conn-old-1")
	seedImportConn(t, repo, "conn-old-2")

	rec := postImportJSON(t, router, map[string]any{
		"providerConnections": []any{
			map[string]any{"id": "conn-new", "provider": "openai", "authType": "apikey", "name": "new", "isActive": true},
		},
		"providerNodes": []any{}, "proxyPools": []any{}, "apiKeys": []any{}, "combos": []any{},
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	var report map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	backupPath, _ := report["preRestoreBackup"].(string)
	if backupPath == "" {
		t.Fatalf("report has no preRestoreBackup: %v", report)
	}
	defer os.Remove(backupPath)
	if !strings.HasPrefix(filepath.Base(backupPath), "pre-restore-") {
		t.Errorf("backup name %q does not carry the pre-restore- prefix", backupPath)
	}

	// The snapshot holds the rows the import replaced, not the new ones.
	backupDB, err := db.OpenDatabase(backupPath)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer backupDB.Close()
	var n int
	if err := backupDB.QueryRow(`SELECT COUNT(*) FROM providerConnections`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("backup connections = %d, want 2 (the pre-restore rows)", n)
	}
	if got := countImportConns(t, repo); got != 1 {
		t.Errorf("live connections after import = %d, want 1", got)
	}
}

// A dry run walks the same transaction and rolls it back, so it must write
// no snapshot either: there is nothing to roll back to.
func TestImportDryRunWritesNoBackup(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	seedImportConn(t, repo, "conn-seed")
	before := listPreRestoreBackups(t, repo)

	rec := postImportJSON(t, router, map[string]any{
		"providerConnections": []any{},
		"providerNodes":       []any{}, "proxyPools": []any{}, "apiKeys": []any{}, "combos": []any{},
	}, "?dryRun=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := listPreRestoreBackups(t, repo); len(got) != len(before) {
		t.Errorf("dry run wrote a pre-restore backup: %v", got)
	}
	if got := countImportConns(t, repo); got != 1 {
		t.Errorf("dry run changed live rows: %d, want 1", got)
	}
}

// When the snapshot cannot be written the import must fail before the wipe,
// not after: the operator keeps the database they had instead of losing it
// to a restore with no way back. The write is blocked here by occupying
// every snapshot name the helper could mint — the stamped base name and
// the -2..-99 suffixes, for the current second and the next two, so a
// second boundary crossed mid-test cannot let the write through under a
// different stamp — so VACUUM INTO has no free target file.
func TestImportBackupFailureAbortsBeforeWipe(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	seedImportConn(t, repo, "conn-seed")
	dbDir := filepath.Dir(importDBFilePath(t, repo))
	now := time.Now().UTC()
	blocked := make([]string, 0, 3*99)
	for s := 0; s < 3; s++ {
		stamp := now.Add(time.Duration(s) * time.Second).Format("20060102-150405")
		blocked = append(blocked, filepath.Join(dbDir, "pre-restore-"+stamp+".sqlite"))
		for i := 2; i < 100; i++ {
			blocked = append(blocked, filepath.Join(dbDir, fmt.Sprintf("pre-restore-%s-%d.sqlite", stamp, i)))
		}
	}
	for _, path := range blocked {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatalf("occupy snapshot path %s: %v", path, err)
		}
	}
	defer func() {
		for _, path := range blocked {
			os.Remove(path)
		}
	}()
	before := listPreRestoreBackups(t, repo)

	rec := postImportJSON(t, router, map[string]any{
		"providerConnections": []any{},
		"providerNodes":       []any{}, "proxyPools": []any{}, "apiKeys": []any{}, "combos": []any{},
	}, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blocked import status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "restore backup") {
		t.Errorf("blocked import body %q does not explain the backup failure", rec.Body.String())
	}
	if got := listPreRestoreBackups(t, repo); len(got) != len(before) {
		t.Errorf("failed backup left a snapshot behind: %v", got)
	}
	if got := countImportConns(t, repo); got != 1 {
		t.Errorf("seeded connection was wiped by a failed import: %d rows, want 1", got)
	}
}

func seedImportConn(t *testing.T, repo *db.Repo, id string) {
	t.Helper()
	now := "2026-12-05T00:00:00Z"
	if _, err := repo.RawDB().Exec(
		`INSERT INTO providerConnections
		 (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt)
		 VALUES (?, 'openai', 'apikey', ?, 1, 1, '{}', ?, ?)`,
		id, id, now, now,
	); err != nil {
		t.Fatalf("seed connection %s: %v", id, err)
	}
}

func countImportConns(t *testing.T, repo *db.Repo) int {
	t.Helper()
	var n int
	if err := repo.RawDB().QueryRow(`SELECT COUNT(*) FROM providerConnections`).Scan(&n); err != nil {
		t.Fatalf("count connections: %v", err)
	}
	return n
}

func importDBFilePath(t *testing.T, repo *db.Repo) string {
	t.Helper()
	var file string
	if err := repo.RawDB().QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file); err != nil {
		t.Fatalf("database file path: %v", err)
	}
	if file == "" {
		t.Fatal("test database is in-memory; a file database is required")
	}
	return file
}

func listPreRestoreBackups(t *testing.T, repo *db.Repo) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(importDBFilePath(t, repo)), "pre-restore-*.sqlite"))
	if err != nil {
		t.Fatalf("glob pre-restore backups: %v", err)
	}
	return matches
}

func postImportJSON(t *testing.T, router http.Handler, payload map[string]any, query string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/settings/database"+query, bytes.NewReader(body))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// removeReportedBackup deletes the pre-restore snapshot a real import
// reported, so the test suite does not litter the shared temp dir.
func removeReportedBackup(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var report map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		return
	}
	if path, _ := report["preRestoreBackup"].(string); path != "" {
		if err := os.Remove(path); err != nil {
			t.Logf("remove reported backup %s: %v", path, err)
		}
	}
}
