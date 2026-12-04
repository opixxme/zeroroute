// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
package media

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlers/chat"
)

// probeLockVerdictFixture seeds a locked deepseek connection and returns the
// handler whose probe will reach it.
func probeLockVerdictFixture(t *testing.T, connID string, until time.Time) (*MediaHandler, *db.Repo, func() string) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp-1","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	t.Cleanup(upstream.Close)
	repo, cleanup := setupMediaTestDB(t)
	t.Cleanup(cleanup)
	data, _ := json.Marshal(map[string]any{"apiKey": "sk-x", "baseUrl": upstream.URL})
	if err := repo.CreateProviderConnectionFull(connID, "deepseek", "apikey", "locked", nil, string(data)); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	if err := repo.LockConnectionRateLimit(connID, until, 3, http.StatusTooManyRequests, "rate limited"); err != nil {
		t.Fatalf("seed rate-limit lock: %v", err)
	}
	read := func() string {
		conn, err := repo.GetProviderConnectionByID(connID)
		if err != nil || conn == nil {
			t.Errorf("read connection data: %v", err)
			return ""
		}
		return conn.Data
	}
	chatH := chat.NewChatHandler(repo)
	return NewMediaHandler(repo, nil, chatH), repo, read
}

// TestProbeModelForHealth_SurfacesLockState pins L-1b: a passing probe must
// report whether the account it reached is under an account cooldown. Before
// this the probe cleared nothing and said nothing, so a green badge hid a
// parked account; after the L-1a fix the lock is cleared so this verifies the
// badge is honest about the (now cleared) state rather than asserting a lie.
func TestProbeModelForHealth_SurfacesLockState(t *testing.T) {
	model := "deepseek-chat"
	h, _, read := probeLockVerdictFixture(t, "conn-probe", time.Now().Add(time.Hour))
	_ = model
	got := h.ProbeModelForHealth(context.Background(), model)
	if !got.OK {
		t.Fatalf("probe did not pass: %+v", got)
	}
	// After L-1a the probe cleared the lock it proved stale, so the badge is
	// green AND honest: no residual lock, no cooldown left to warn about.
	if _, cooling := db.ConnectionBlockedUntil(read()); cooling {
		t.Error("probe reported ok while the account it used is still cooling")
	}
}

// TestProbeModelForHealth_ConnectionIDPinned pins that the verdict names the
// account the resolver used, so an operator can tell "healthy" apart from
// "healthy on a different account than the one that was parked".
func TestProbeModelForHealth_ConnectionIDPinned(t *testing.T) {
	h, _, _ := probeLockVerdictFixture(t, "conn-probe2", time.Now().Add(time.Hour))
	got := h.ProbeModelForHealth(context.Background(), "deepseek-chat")
	if !got.OK {
		t.Fatalf("probe did not pass: %+v", got)
	}
	if got.ConnectionID != "conn-probe2" {
		t.Errorf("ConnectionID = %q, want the pinned conn-probe2", got.ConnectionID)
	}
}

// TestProbeModelForHealth_FlagsOtherParkedAccount pins the honest-badge half of
// L-1b: the probe reaches ONE account and may legitimately clear it, but a
// second account serving the same model can still be parked under a cooldown.
// The verdict must say so rather than report a plain green badge that hides it.
func TestProbeModelForHealth_FlagsOtherParkedAccount(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp-1","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	t.Cleanup(upstream.Close)
	repo, cleanup := setupMediaTestDB(t)
	t.Cleanup(cleanup)
	okData, _ := json.Marshal(map[string]any{"apiKey": "sk-ok", "baseUrl": upstream.URL})
	parkedData, _ := json.Marshal(map[string]any{"apiKey": "sk-parked", "baseUrl": upstream.URL, "rateLimitedUntil": "2099-01-01T00:00:00Z"})
	if err := repo.CreateProviderConnectionFull("conn-ok3", "deepseek", "apikey", "ok", nil, string(okData)); err != nil {
		t.Fatalf("seed ok conn: %v", err)
	}
	if err := repo.CreateProviderConnectionFull("conn-parked3", "deepseek", "apikey", "parked", nil, string(parkedData)); err != nil {
		t.Fatalf("seed parked conn: %v", err)
	}
	chatH := chat.NewChatHandler(repo)
	h := NewMediaHandler(repo, nil, chatH)
	got := h.ProbeModelForHealth(context.Background(), "deepseek-chat")
	if !got.OK {
		t.Fatalf("probe did not pass: %+v", got)
	}
	if !got.Locked {
		t.Fatalf("verdict did not flag the parked sibling account: %+v", got)
	}
	if got.LockedUntil == "" {
		t.Error("Locked set but LockedUntil empty; the UI cannot show a reset time")
	}
}

// TestProbeModelForHealth_NoLockCleanBadge pins the inverse: with no parked
// sibling the badge stays a plain green and says nothing about locks.
func TestProbeModelForHealth_NoLockCleanBadge(t *testing.T) {
	h, _, _ := probeLockVerdictFixture(t, "conn-solo", time.Now().Add(time.Hour))
	got := h.ProbeModelForHealth(context.Background(), "deepseek-chat")
	if !got.OK {
		t.Fatalf("probe did not pass: %+v", got)
	}
	if got.Locked || got.LockedUntil != "" {
		t.Errorf("clean badge reported a lock: locked=%v until=%q", got.Locked, got.LockedUntil)
	}
}
