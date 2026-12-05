// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	json "encoding/json/v2"
	"fmt"
	"sync"
	"time"
)

// AccountHealthOutcome is one recorded call outcome for the per-account
// health monitor (port of n9router's account-health squares): success is a
// first-try success, retry is a success after an earlier candidate failed in
// the same request, failure is a failed attempt attributed to the account.
type AccountHealthOutcome string

const (
	AccountHealthSuccess AccountHealthOutcome = "success"
	AccountHealthRetry   AccountHealthOutcome = "retry"
	AccountHealthFailure AccountHealthOutcome = "failure"
)

// accountHealthMaxEntries caps the stored history per connection at the last
// 100 calls (n9router's window). Counts always describe the stored window,
// never the account's lifetime.
const accountHealthMaxEntries = 100

// accountHealthScope is the kv scope holding one row per connection that has
// recorded health. The row key is the connection id; the value is the
// AccountHealth JSON below. It survives restarts (the kv table is the
// gateway's durable store), which is the ZRouterX equivalent of n9router's
// account-health.json.
const accountHealthScope = "accountHealth"

// AccountHealthEntry is one recorded call: unix seconds + outcome.
type AccountHealthEntry struct {
	Timestamp int64                `json:"t"`
	Outcome   AccountHealthOutcome `json:"o"`
}

// AccountHealth is the stored per-connection health window.
type AccountHealth struct {
	Entries   []AccountHealthEntry `json:"entries"`
	Success   int                  `json:"success"`
	Retry     int                  `json:"retry"`
	Failure   int                  `json:"failure"`
	UpdatedAt int64                `json:"updatedAt"`
}

// accountHealthMu serializes the read-modify-write of a health row: without
// it two concurrent attempts on the same account could read the same window
// and drop each other's outcome. One gateway-wide mutex is enough — each
// record is one indexed point-read plus one upsert, ~1ms, and the chat lanes
// already serialize heavier writes behind similar locks.
var accountHealthMu sync.Mutex

// RecordAccountHealthOutcome appends one outcome to the connection's window,
// trimming to the last accountHealthMaxEntries. Counts are recomputed from
// the stored window so they can never drift from it.
func (r *Repo) RecordAccountHealthOutcome(connID string, outcome AccountHealthOutcome) error {
	if r == nil || r.db == nil || connID == "" {
		return fmt.Errorf("record account health: nil repo or empty id")
	}
	switch outcome {
	case AccountHealthSuccess, AccountHealthRetry, AccountHealthFailure:
	default:
		return fmt.Errorf("record account health %s: unknown outcome %q", connID, outcome)
	}

	accountHealthMu.Lock()
	defer accountHealthMu.Unlock()

	health, err := r.getAccountHealthLocked(connID)
	if err != nil {
		return err
	}
	health.Entries = append(health.Entries, AccountHealthEntry{Timestamp: time.Now().Unix(), Outcome: outcome})
	if excess := len(health.Entries) - accountHealthMaxEntries; excess > 0 {
		health.Entries = append([]AccountHealthEntry(nil), health.Entries[excess:]...)
	}
	health.Success, health.Retry, health.Failure = 0, 0, 0
	for _, e := range health.Entries {
		switch e.Outcome {
		case AccountHealthSuccess:
			health.Success++
		case AccountHealthRetry:
			health.Retry++
		case AccountHealthFailure:
			health.Failure++
		}
	}
	health.UpdatedAt = time.Now().Unix()

	raw, err := json.Marshal(health)
	if err != nil {
		return fmt.Errorf("record account health %s: marshal: %w", connID, err)
	}
	if err := r.SetKV(accountHealthScope, connID, string(raw)); err != nil {
		return fmt.Errorf("record account health %s: %w", connID, err)
	}
	return nil
}

// getAccountHealthLocked reads one connection's stored health. Callers must
// hold accountHealthMu. A missing or corrupt row reads as an empty window:
// the next record overwrites it, and a corrupt row must never fail the
// request that observed the outcome.
func (r *Repo) getAccountHealthLocked(connID string) (AccountHealth, error) {
	var health AccountHealth
	raw, ok, err := r.GetKV(accountHealthScope, connID)
	if err != nil {
		return health, fmt.Errorf("get account health %s: %w", connID, err)
	}
	if !ok || raw == "" {
		return health, nil
	}
	if err := json.Unmarshal([]byte(raw), &health); err != nil {
		return AccountHealth{}, nil
	}
	if len(health.Entries) > accountHealthMaxEntries {
		health.Entries = health.Entries[len(health.Entries)-accountHealthMaxEntries:]
	}
	return health, nil
}

// GetAccountHealth returns the stored health for the requested connection ids
// in a single scope read — never one query per row. Ids without a stored
// window are absent from the result; a corrupt row is skipped, not fatal.
func (r *Repo) GetAccountHealth(connIDs []string) (map[string]AccountHealth, error) {
	result := make(map[string]AccountHealth, len(connIDs))
	if r == nil || r.db == nil || len(connIDs) == 0 {
		return result, nil
	}
	want := make(map[string]struct{}, len(connIDs))
	for _, id := range connIDs {
		if id != "" {
			want[id] = struct{}{}
		}
	}
	if len(want) == 0 {
		return result, nil
	}
	scope, err := r.GetKVScope(accountHealthScope)
	if err != nil {
		return nil, fmt.Errorf("get account health: %w", err)
	}
	for id, raw := range scope {
		if _, ok := want[id]; !ok || raw == "" {
			continue
		}
		var health AccountHealth
		if err := json.Unmarshal([]byte(raw), &health); err != nil {
			continue
		}
		result[id] = health
	}
	return result, nil
}

// DeleteAccountHealth drops the stored window for a connection. Called from
// the connection-delete path so a deleted account leaves no stale row.
func (r *Repo) DeleteAccountHealth(connID string) error {
	if r == nil || r.db == nil || connID == "" {
		return nil
	}
	_, err := r.db.Exec(`DELETE FROM kv WHERE scope = ? AND key = ?`, accountHealthScope, connID)
	if err != nil {
		return fmt.Errorf("delete account health %s: %w", connID, err)
	}
	return nil
}
