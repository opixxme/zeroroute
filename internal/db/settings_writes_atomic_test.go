// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// The settings read-merge-write cycle must hold SQLite's write lock, not just
// the in-process mutex: a writer in another process can otherwise commit
// between the read and the write and get its keys overwritten.
func TestUpdateSettingsWaitsForOtherProcessWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.sqlite")
	database, err := OpenDatabase(path)
	if err != nil {
		t.Fatalf("OpenDatabase: %v", err)
	}
	defer func() { _ = database.Close() }()
	if _, err := database.Exec(`CREATE TABLE settings (id INTEGER PRIMARY KEY CHECK (id = 1), data TEXT NOT NULL)`); err != nil {
		t.Fatalf("create settings: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO settings (id, data) VALUES (1, '{"gatewayKey":"keep"}')`); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	repo := NewRepo(database)

	// A second handle to the same file stands in for another process.
	other, err := OpenDatabase(path)
	if err != nil {
		t.Fatalf("OpenDatabase (other process): %v", err)
	}
	defer func() { _ = other.Close() }()
	ctx := context.Background()
	conn, err := other.Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("BEGIN IMMEDIATE: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE settings SET data = '{"gatewayKey":"keep","otherProcessKey":"written"}' WHERE id = 1`); err != nil {
		t.Fatalf("other process write: %v", err)
	}

	mergeEntered := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- repo.updateSettings(func(existing map[string]any) error {
			close(mergeEntered)
			existing["cliKey"] = "set"
			return nil
		})
	}()

	select {
	case <-mergeEntered:
		t.Error("merge ran while another process held the write lock")
	case <-time.After(200 * time.Millisecond):
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		t.Fatalf("commit other process write: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("updateSettings: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("updateSettings did not finish after the other process committed")
	}

	stored, err := repo.GetSettingsRaw()
	if err != nil {
		t.Fatalf("GetSettingsRaw: %v", err)
	}
	for key, want := range map[string]any{
		"gatewayKey":      "keep",
		"otherProcessKey": "written",
		"cliKey":          "set",
	} {
		if stored[key] != want {
			t.Fatalf("%s = %#v, want %#v (stored %#v)", key, stored[key], want, stored)
		}
	}
}
