// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package ipguard

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

func newTestStore(t *testing.T) (*Store, func()) {
	t.Helper()
	tmp, err := os.CreateTemp("", "ipguard_*.sqlite")
	if err != nil {
		t.Fatalf("temp file: %v", err)
	}
	tmp.Close()
	database, err := db.OpenDatabase(tmp.Name())
	if err != nil {
		os.Remove(tmp.Name())
		t.Fatalf("open database: %v", err)
	}
	if err := db.EnsureCoreSchema(database); err != nil {
		database.Close()
		os.Remove(tmp.Name())
		t.Fatalf("ensure schema: %v", err)
	}
	cleanup := func() {
		database.Close()
		os.Remove(tmp.Name())
		os.Remove(tmp.Name() + "-wal")
		os.Remove(tmp.Name() + "-shm")
	}
	return NewStore(db.NewRepo(database)), cleanup
}

func TestStoreBlockUnblock(t *testing.T) {
	s, cleanup := newTestStore(t)
	defer cleanup()

	if s.IsBlocked("203.0.113.7") {
		t.Fatal("IP must not be blocked before Block")
	}
	if err := s.Block("203.0.113.7", "spam", "operator"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if !s.IsBlocked("203.0.113.7") {
		t.Fatal("IP must be blocked after Block")
	}
	blocked := s.ListBlocked()
	if len(blocked) != 1 || blocked[0].IP != "203.0.113.7" || blocked[0].Reason != "spam" {
		t.Fatalf("ListBlocked = %+v, want one row for 203.0.113.7/spam", blocked)
	}
	// Re-blocking refreshes the reason instead of erroring.
	if err := s.Block("203.0.113.7", "abuse", "operator"); err != nil {
		t.Fatalf("re-Block: %v", err)
	}
	if got := s.ListBlocked(); len(got) != 1 || got[0].Reason != "abuse" {
		t.Fatalf("ListBlocked after re-Block = %+v", got)
	}
	// Unblock.
	ok, err := s.Unblock("203.0.113.7")
	if err != nil || !ok {
		t.Fatalf("Unblock = %v, %v; want true, nil", ok, err)
	}
	if s.IsBlocked("203.0.113.7") {
		t.Fatal("IP must not be blocked after Unblock")
	}
	ok, err = s.Unblock("203.0.113.7")
	if err != nil || ok {
		t.Fatalf("second Unblock = %v, %v; want false, nil", ok, err)
	}
}

func TestStorePersistsAcrossInstances(t *testing.T) {
	tmp, err := os.CreateTemp("", "ipguard_persist_*.sqlite")
	if err != nil {
		t.Fatalf("temp file: %v", err)
	}
	tmp.Close()
	defer func() {
		os.Remove(tmp.Name())
		os.Remove(tmp.Name() + "-wal")
		os.Remove(tmp.Name() + "-shm")
	}()
	open := func() (*Store, *db.Repo, func()) {
		database, err := db.OpenDatabase(tmp.Name())
		if err != nil {
			t.Fatalf("open database: %v", err)
		}
		if err := db.EnsureCoreSchema(database); err != nil {
			database.Close()
			t.Fatalf("ensure schema: %v", err)
		}
		return NewStore(db.NewRepo(database)), db.NewRepo(database), func() { database.Close() }
	}
	s1, _, close1 := open()
	if err := s1.Block("198.51.100.9", "spam", "operator"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	close1()
	s2, _, close2 := open()
	defer close2()
	if !s2.IsBlocked("198.51.100.9") {
		t.Fatal("block must survive a fresh store over the same database")
	}
}

func TestValidateBlockIP(t *testing.T) {
	for _, bad := range []string{"", "unknown", "not-an-ip", "127.0.0.1", "::1", "0.0.0.0", "203.0.113.0/24"} {
		if err := ValidateBlockIP(bad); err == nil {
			t.Errorf("ValidateBlockIP(%q) = nil, want error", bad)
		}
	}
	for _, good := range []string{"203.0.113.7", "198.51.100.9", "192.168.1.50", "2001:db8::1"} {
		if err := ValidateBlockIP(good); err != nil {
			t.Errorf("ValidateBlockIP(%q) = %v, want nil", good, err)
		}
	}
}

func TestStoreRecordRanking(t *testing.T) {
	s, cleanup := newTestStore(t)
	defer cleanup()

	s.Record("203.0.113.7", "sk-1234***abcd", 200)
	s.Record("203.0.113.7", "sk-1234***abcd", 429)
	s.Record("203.0.113.7", "sk-5678***efgh", 500)
	s.Record("198.51.100.9", "sk-1234***abcd", 200)
	s.Record("unknown", "sk-1234***abcd", 200)
	s.Record("", "sk-1234***abcd", 200)

	rank := s.Ranking(0)
	if len(rank) != 2 {
		t.Fatalf("Ranking = %d rows, want 2 (unknown/empty must not be tracked)", len(rank))
	}
	top := rank[0]
	if top.IP != "203.0.113.7" || top.Requests != 3 || top.Errors != 1 || top.RateLimited != 1 {
		t.Fatalf("top = %+v, want 203.0.113.7 with 3 requests, 1 error, 1 rate-limited", top)
	}
	if len(top.Keys) != 2 {
		t.Fatalf("top.Keys = %v, want the 2 masked keys", top.Keys)
	}
	if top.Blocked {
		t.Fatal("top must not be blocked yet")
	}
	if err := s.Block("203.0.113.7", "spam", "operator"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if got := s.Ranking(1); len(got) != 1 || !got[0].Blocked {
		t.Fatalf("Ranking after Block = %+v, want top row blocked", got)
	}
	if got := s.Ranking(1); len(got) != 1 {
		t.Fatalf("Ranking(1) = %d rows, want 1", len(got))
	}
}

func TestStoreMissingTableReadsEmpty(t *testing.T) {
	tmp, err := os.CreateTemp("", "ipguard_notable_*.sqlite")
	if err != nil {
		t.Fatalf("temp file: %v", err)
	}
	tmp.Close()
	defer func() {
		os.Remove(tmp.Name())
		os.Remove(tmp.Name() + "-wal")
		os.Remove(tmp.Name() + "-shm")
	}()
	database, err := db.OpenDatabase(tmp.Name())
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer database.Close()
	s := NewStore(db.NewRepo(database))
	if got := s.ListBlocked(); len(got) != 0 {
		t.Fatalf("ListBlocked without table = %v, want empty", got)
	}
	if s.IsBlocked("203.0.113.7") {
		t.Fatal("IsBlocked without table must be false")
	}
}

func TestMiddlewareBlocksAndRecords(t *testing.T) {
	s, cleanup := newTestStore(t)
	defer cleanup()
	if err := s.Block("203.0.113.7", "spam", "operator"); err != nil {
		t.Fatalf("Block: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := Middleware(s)(next)

	// Blocked IP: 403 with ip_blocked, handler never runs.
	req := httptest.NewRequest(http.MethodGet, "/v1/chat/completions", nil)
	req.RemoteAddr = "203.0.113.7:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("blocked status = %d, want 403", rec.Code)
	}
	if got := rec.Body.String(); got == "" || !strings.Contains(got, "ip_blocked") {
		t.Fatalf("blocked body = %q, want ip_blocked code", got)
	}

	// Unblocked IP: passes through, and the request is recorded.
	req2 := httptest.NewRequest(http.MethodGet, "/v1/chat/completions", nil)
	req2.RemoteAddr = "198.51.100.9:4321"
	req2.Header.Set("Authorization", "Bearer sk-1234567890abcdefgh")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Body.String() != "ok" {
		t.Fatalf("unblocked = %d %q, want 200 ok", rec2.Code, rec2.Body.String())
	}
	rank := s.Ranking(0)
	if len(rank) != 1 || rank[0].IP != "198.51.100.9" || rank[0].Requests != 1 {
		t.Fatalf("Ranking after pass-through = %+v, want one row for 198.51.100.9", rank)
	}
	if len(rank[0].Keys) != 1 || rank[0].Keys[0] == "sk-1234567890abcdefgh" {
		t.Fatalf("Ranking keys = %v, want one masked key, never the raw key", rank[0].Keys)
	}
}

func TestMiddlewareNilStorePassesThrough(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/chat/completions", nil)
	req.RemoteAddr = "203.0.113.7:1234"
	rec := httptest.NewRecorder()
	Middleware(nil)(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("nil-store middleware = %d, want 200", rec.Code)
	}
}
