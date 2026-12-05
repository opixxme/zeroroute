// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"testing"
)

func TestRecordAccountHealthOutcome_WindowAndCounts(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(database)

	connID := "test-health-conn-1"
	outcomes := []AccountHealthOutcome{
		AccountHealthSuccess, AccountHealthFailure, AccountHealthRetry,
		AccountHealthSuccess, AccountHealthFailure,
	}
	for _, o := range outcomes {
		if err := repo.RecordAccountHealthOutcome(connID, o); err != nil {
			t.Fatalf("RecordAccountHealthOutcome(%q) failed: %v", o, err)
		}
	}

	health, err := repo.GetAccountHealth([]string{connID})
	if err != nil {
		t.Fatalf("GetAccountHealth failed: %v", err)
	}
	h, ok := health[connID]
	if !ok {
		t.Fatalf("expected health for %q, got none", connID)
	}
	if len(h.Entries) != len(outcomes) {
		t.Errorf("entries = %d, want %d", len(h.Entries), len(outcomes))
	}
	if h.Success != 2 || h.Retry != 1 || h.Failure != 2 {
		t.Errorf("counts = %d/%d/%d (success/retry/failure), want 2/1/2", h.Success, h.Retry, h.Failure)
	}
	if h.UpdatedAt == 0 {
		t.Errorf("UpdatedAt = 0, want a unix timestamp")
	}
	for i, e := range h.Entries {
		if e.Outcome != outcomes[i] {
			t.Errorf("entries[%d].Outcome = %q, want %q", i, e.Outcome, outcomes[i])
		}
		if e.Timestamp == 0 {
			t.Errorf("entries[%d].Timestamp = 0, want a unix timestamp", i)
		}
	}
}

func TestRecordAccountHealthOutcome_TrimsToLast100(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(database)

	connID := "test-health-conn-trim"
	// 105 failures, then 5 successes: the window must hold the last 100
	// (95 failures + 5 successes), not the first 100.
	for i := 0; i < 105; i++ {
		if err := repo.RecordAccountHealthOutcome(connID, AccountHealthFailure); err != nil {
			t.Fatalf("RecordAccountHealthOutcome failure %d: %v", i, err)
		}
	}
	for i := 0; i < 5; i++ {
		if err := repo.RecordAccountHealthOutcome(connID, AccountHealthSuccess); err != nil {
			t.Fatalf("RecordAccountHealthOutcome success %d: %v", i, err)
		}
	}

	health, err := repo.GetAccountHealth([]string{connID})
	if err != nil {
		t.Fatalf("GetAccountHealth failed: %v", err)
	}
	h := health[connID]
	if len(h.Entries) != 100 {
		t.Fatalf("entries = %d, want 100", len(h.Entries))
	}
	if h.Failure != 95 || h.Success != 5 {
		t.Errorf("counts = %d/%d (failure/success), want 95/5", h.Failure, h.Success)
	}
	if h.Entries[0].Outcome != AccountHealthFailure || h.Entries[99].Outcome != AccountHealthSuccess {
		t.Errorf("window does not hold the last 100 outcomes")
	}
}

func TestRecordAccountHealthOutcome_RejectsBadInput(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(database)

	if err := repo.RecordAccountHealthOutcome("", AccountHealthSuccess); err == nil {
		t.Errorf("empty connection id must fail")
	}
	if err := repo.RecordAccountHealthOutcome("x", AccountHealthOutcome("bogus")); err == nil {
		t.Errorf("unknown outcome must fail")
	}
	if err := repo.RecordAccountHealthOutcome("x", AccountHealthSuccess); err != nil {
		t.Fatalf("valid record must not fail: %v", err)
	}
}

func TestGetAccountHealth_BatchSkipsMissingAndCorrupt(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(database)

	if err := repo.RecordAccountHealthOutcome("test-health-a", AccountHealthSuccess); err != nil {
		t.Fatalf("record a: %v", err)
	}
	if err := repo.RecordAccountHealthOutcome("test-health-b", AccountHealthFailure); err != nil {
		t.Fatalf("record b: %v", err)
	}
	// A corrupt row for a requested id must be skipped, not fatal.
	if err := repo.SetKV(accountHealthScope, "test-health-corrupt", "{not json"); err != nil {
		t.Fatalf("seed corrupt row: %v", err)
	}

	health, err := repo.GetAccountHealth([]string{"test-health-a", "test-health-b", "test-health-missing", "test-health-corrupt"})
	if err != nil {
		t.Fatalf("GetAccountHealth failed: %v", err)
	}
	if len(health) != 2 {
		t.Fatalf("health has %d entries, want 2", len(health))
	}
	if health["test-health-a"].Success != 1 {
		t.Errorf("a.Success = %d, want 1", health["test-health-a"].Success)
	}
	if health["test-health-b"].Failure != 1 {
		t.Errorf("b.Failure = %d, want 1", health["test-health-b"].Failure)
	}
}

func TestDeleteAccountHealth(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := NewRepo(database)

	connID := "test-health-del"
	if err := repo.RecordAccountHealthOutcome(connID, AccountHealthSuccess); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := repo.DeleteAccountHealth(connID); err != nil {
		t.Fatalf("DeleteAccountHealth failed: %v", err)
	}
	health, err := repo.GetAccountHealth([]string{connID})
	if err != nil {
		t.Fatalf("GetAccountHealth failed: %v", err)
	}
	if _, ok := health[connID]; ok {
		t.Errorf("health for %q still present after delete", connID)
	}
	// Deleting a missing row is a no-op, not an error.
	if err := repo.DeleteAccountHealth("test-health-never"); err != nil {
		t.Errorf("delete of a missing row must not fail: %v", err)
	}
}
