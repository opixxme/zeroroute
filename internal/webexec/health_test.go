// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package webexec

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/sessionvault"
)

// setupHealthTestDB builds a Repo over a throwaway SQLite file with the
// tables the health pass touches: providerConnections, webexecSessions,
// notifications, and settings.
func setupHealthTestDB(t *testing.T) *db.Repo {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "test_webexec_health_*.sqlite")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	tmpFile.Close()
	database, err := db.OpenDatabase(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("OpenDatabase: %v", err)
	}
	t.Cleanup(func() {
		database.Close()
		os.Remove(tmpFile.Name())
	})
	for _, schema := range []string{
		`CREATE TABLE providerConnections (
			id TEXT PRIMARY KEY,
			provider TEXT NOT NULL,
			authType TEXT NOT NULL,
			name TEXT,
			email TEXT,
			priority INTEGER,
			isActive INTEGER DEFAULT 1,
			data TEXT NOT NULL,
			lastUsedAt TEXT,
			consecutiveUseCount INTEGER DEFAULT 0,
			createdAt TEXT NOT NULL,
			updatedAt TEXT NOT NULL,
			disabledReason TEXT DEFAULT '',
			disabledAt TEXT DEFAULT ''
		)`,
		`CREATE TABLE webexecSessions (
			provider TEXT NOT NULL,
			accountID TEXT NOT NULL,
			sessionData TEXT NOT NULL,
			createdAt TEXT NOT NULL,
			lastValidated TEXT DEFAULT '',
			PRIMARY KEY (provider, accountID)
		)`,
		`CREATE TABLE notifications (
			id TEXT PRIMARY KEY,
			at TEXT NOT NULL,
			dedupeKey TEXT DEFAULT '',
			type TEXT NOT NULL,
			severity TEXT NOT NULL,
			title TEXT NOT NULL,
			body TEXT DEFAULT '',
			readAt TEXT DEFAULT '',
			ackAt TEXT DEFAULT ''
		)`,
		`CREATE TABLE settings (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			data TEXT NOT NULL
		)`,
	} {
		if _, err := database.Exec(schema); err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	return db.NewRepo(database)
}

// insertConnection adds one provider connection row to the test repo.
func insertConnection(t *testing.T, repo *db.Repo, id, provider string, isActive int, data string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := repo.RawDB().Exec(
		`INSERT INTO providerConnections
		 (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt)
		 VALUES (?, ?, 'cookie', ?, 1, ?, ?, ?, ?)`,
		id, provider, id, isActive, data, now, now,
	); err != nil {
		t.Fatalf("insert connection %s: %v", id, err)
	}
}

// notificationCount counts the session-expired notifications for one account.
func notificationCount(t *testing.T, repo *db.Repo, provider, accountID string) int {
	t.Helper()
	var n int
	if err := repo.RawDB().QueryRow(
		`SELECT COUNT(*) FROM notifications WHERE dedupeKey = ?`,
		SessionExpiredDedupeKey(provider, accountID),
	).Scan(&n); err != nil {
		t.Fatalf("count notifications: %v", err)
	}
	return n
}

func TestConnectionHasStoredCredential(t *testing.T) {
	tests := []struct {
		name string
		data string
		want bool
	}{
		{name: "empty data", data: "", want: false},
		{name: "empty object", data: `{}`, want: false},
		{name: "apiKey at top level", data: `{"apiKey":"__Secure-1PSID=fake"}`, want: true},
		{name: "whitespace-only apiKey", data: `{"apiKey":"   "}`, want: false},
		{name: "cookie at top level", data: `{"cookie":"sessionKey=fake"}`, want: true},
		{name: "sessionKey in providerSpecificData", data: `{"providerSpecificData":{"sessionKey":"fake"}}`, want: true},
		{name: "deepSeekCookie in providerSpecificData", data: `{"providerSpecificData":{"deepSeekCookie":"fake"}}`, want: true},
		{name: "accessToken in providerSpecificData", data: `{"providerSpecificData":{"accessToken":"fake"}}`, want: true},
		{name: "providerSpecificData without a credential", data: `{"providerSpecificData":{"stealth":true}}`, want: false},
		{name: "malformed JSON", data: `{not json`, want: false},
		{name: "non-string apiKey", data: `{"apiKey":42}`, want: false},
		{name: "unrelated fields only", data: `{"baseUrl":"https://example.invalid","enabledModels":["auto"]}`, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := connectionHasStoredCredential(tt.data); got != tt.want {
				t.Fatalf("connectionHasStoredCredential(%s) = %v, want %v", tt.data, got, tt.want)
			}
		})
	}
}

func TestCheckProviderCountsConnections(t *testing.T) {
	repo := setupHealthTestDB(t)
	// Two gemini-web accounts with no stored credential anywhere — the
	// shape of the VM database — and no vault rows at all.
	insertConnection(t, repo, "conn-r", ProviderGemini, 1, `{"providerSpecificData":{}}`)
	insertConnection(t, repo, "conn-z", ProviderGemini, 1, `{"providerSpecificData":{}}`)
	runner := NewHealthRunner(repo, nil)

	result := runner.CheckProvider(context.Background(), ProviderGemini)

	if result.Accounts != 2 {
		t.Fatalf("Accounts = %d, want 2 (the provider's connections)", result.Accounts)
	}
	if result.OK {
		t.Fatalf("OK = true, want false: both accounts have no credential")
	}
	if len(result.Failures) != 2 {
		t.Fatalf("Failures = %d, want 2", len(result.Failures))
	}
	for _, f := range result.Failures {
		if !strings.Contains(f.Error, "no stored session credential") {
			t.Errorf("failure for %q = %q, want the missing-credential reason", f.AccountID, f.Error)
		}
		if notificationCount(t, repo, ProviderGemini, f.AccountID) != 1 {
			t.Errorf("account %q has no deduped session-expired notification", f.AccountID)
		}
	}
	if !runner.Pool.CooldownActive(ProviderGemini) {
		t.Fatalf("provider must be cooling down after the failed check")
	}
	if got := BuildStatus(ProviderGemini, &db.SettingsData{WebExecGeminiEnabled: true}, runner.Pool).SessionValid; got {
		t.Fatalf("SessionValid = true, want false after the failed pass")
	}
}

func TestCheckProviderConnectionWithCredentialPasses(t *testing.T) {
	repo := setupHealthTestDB(t)
	insertConnection(t, repo, "conn-ok", ProviderGemini, 1, `{"apiKey":"__Secure-1PSID=fake-cookie"}`)
	runner := NewHealthRunner(repo, nil)

	result := runner.CheckProvider(context.Background(), ProviderGemini)

	if result.Accounts != 1 || !result.OK || len(result.Failures) != 0 {
		t.Fatalf("result = %+v, want 1 account passing", result)
	}
	// The pool verdict is what the card label reads: a passing check makes
	// the session valid, a failing one leaves it unverified.
	st := BuildStatus(ProviderGemini, &db.SettingsData{WebExecGeminiEnabled: true}, runner.Pool)
	if !st.SessionValid {
		t.Fatalf("SessionValid = false, want true after the passing check")
	}
}

func TestCheckProviderVaultOnlyEntriesStillCounted(t *testing.T) {
	repo := setupHealthTestDB(t)
	store := sessionvault.New(repo)
	if err := store.Store(context.Background(), ProviderDeepSeek, "acc-1", "cookie=ok"); err != nil {
		t.Fatalf("Store: %v", err)
	}
	runner := NewHealthRunner(repo, nil) // default presence validator

	result := runner.CheckProvider(context.Background(), ProviderDeepSeek)

	if result.Accounts != 1 || !result.OK || len(result.Failures) != 0 {
		t.Fatalf("result = %+v, want the vault-only account counted and passing", result)
	}
	entries, err := store.ListByProvider(context.Background(), ProviderDeepSeek)
	if err != nil || len(entries) != 1 || entries[0].LastValidated == "" {
		t.Fatalf("lastValidated must be stamped for the vault account, entries = %+v (err %v)", entries, err)
	}
}

func TestCheckProviderUnionDedupesSharedAccount(t *testing.T) {
	repo := setupHealthTestDB(t)
	// The same account id in both sources is one account, checked once
	// against the connection's credential.
	insertConnection(t, repo, "acc-1", ProviderDeepSeek, 1, `{"apiKey":"cookie=fake"}`)
	store := sessionvault.New(repo)
	if err := store.Store(context.Background(), ProviderDeepSeek, "acc-1", "cookie=stale"); err != nil {
		t.Fatalf("Store: %v", err)
	}
	runner := NewHealthRunner(repo, nil)

	result := runner.CheckProvider(context.Background(), ProviderDeepSeek)

	if result.Accounts != 1 || !result.OK {
		t.Fatalf("result = %+v, want the shared account counted once and passing", result)
	}
}

func TestCheckProviderSkipsInactiveConnections(t *testing.T) {
	repo := setupHealthTestDB(t)
	insertConnection(t, repo, "conn-off", ProviderGemini, 0, `{"apiKey":"__Secure-1PSID=fake"}`)
	runner := NewHealthRunner(repo, nil)

	result := runner.CheckProvider(context.Background(), ProviderGemini)

	if result.Accounts != 0 || !result.OK {
		t.Fatalf("result = %+v, want 0 accounts: an inactive connection is not a live account", result)
	}
}

func TestCheckProviderUnknownProvider(t *testing.T) {
	repo := setupHealthTestDB(t)
	insertConnection(t, repo, "conn-ok", ProviderGemini, 1, `{"apiKey":"__Secure-1PSID=fake"}`)
	runner := NewHealthRunner(repo, nil)

	result := runner.CheckProvider(context.Background(), "no-such-provider")

	if result.Accounts != 0 || !result.OK {
		t.Fatalf("result = %+v, want 0 accounts for an unknown provider", result)
	}
}

func TestCheckProviderCustomValidatorStillRuns(t *testing.T) {
	repo := setupHealthTestDB(t)
	// A credential-less connection fails on presence alone: the injected
	// probe must not run for an account that has nothing to probe.
	probeCalled := false
	probe := func(_ context.Context, _, _ string) error {
		probeCalled = true
		return errors.New("probe: session expired")
	}
	insertConnection(t, repo, "conn-bare", ProviderGemini, 1, `{"providerSpecificData":{}}`)
	runner := NewHealthRunner(repo, probe)

	result := runner.CheckProvider(context.Background(), ProviderGemini)
	if result.Accounts != 1 || len(result.Failures) != 1 {
		t.Fatalf("result = %+v, want 1 failing account", result)
	}
	if probeCalled {
		t.Fatalf("the probe ran for a credential-less account; presence must fail first")
	}
	if !strings.Contains(result.Failures[0].Error, "no stored session credential") {
		t.Fatalf("failure = %q, want the missing-credential reason", result.Failures[0].Error)
	}

	// With a credential stored, the same probe does run and its verdict stands.
	insertConnection(t, repo, "conn-keyed", ProviderGemini, 1, `{"apiKey":"__Secure-1PSID=fake"}`)
	result = runner.CheckProvider(context.Background(), ProviderGemini)
	if result.Accounts != 2 || len(result.Failures) != 2 {
		t.Fatalf("result = %+v, want both accounts failing", result)
	}
	if !probeCalled {
		t.Fatalf("the probe never ran for the credentialed account")
	}
}

func TestCheckAllUsesConnections(t *testing.T) {
	repo := setupHealthTestDB(t)
	if _, err := repo.RawDB().Exec(
		`INSERT INTO settings (id, data) VALUES (1, ?)`,
		`{"webExecGeminiEnabled":true}`,
	); err != nil {
		t.Fatalf("insert settings: %v", err)
	}
	// Gemini enabled with one credential-less account; deepseek disabled
	// with a credentialed one that the pass must not touch.
	insertConnection(t, repo, "conn-g", ProviderGemini, 1, `{"providerSpecificData":{}}`)
	insertConnection(t, repo, "conn-d", ProviderDeepSeek, 1, `{"apiKey":"cookie=fake"}`)
	runner := NewHealthRunner(repo, nil)

	runner.CheckAll(context.Background())

	if !runner.Pool.CooldownActive(ProviderGemini) {
		t.Fatalf("gemini-web must be cooling down: the 15-minute job checks its connections too")
	}
	if notificationCount(t, repo, ProviderGemini, "conn-g") != 1 {
		t.Fatalf("the job must raise the session-expired notification for the gemini account")
	}
	if runner.Pool.CooldownActive(ProviderDeepSeek) {
		t.Fatalf("deepseek-web is disabled, so the job must not check it")
	}
}
