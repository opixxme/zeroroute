// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package semanticcache

import (
	"bytes"
	"context"
	"testing"
	"time"
)

// TestLRUStoreByteBudget pins the byte-budget contract: an oversized single
// entry is refused, and the store evicts least-recently-used entries until the
// total stays within MaxBytes.
func TestLRUStoreByteBudget(t *testing.T) {
	ctx := context.Background()
	s := NewLRUStoreWithBytes(10, time.Hour, 100, 40)
	put := func(key string, n int) error {
		return s.Put(ctx, key, Entry{ResponseBody: bytes.Repeat([]byte("x"), n)})
	}
	if err := put("too-big", 101); err == nil {
		t.Fatal("single entry over MaxBytes must be rejected")
	}
	for _, k := range []string{"a", "b", "c"} {
		if err := put(k, 40); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
	}
	if _, ok := s.Get(ctx, "a"); ok {
		t.Fatal("oldest entry should have been evicted by byte budget")
	}
	if _, ok := s.Get(ctx, "c"); !ok {
		t.Fatal("most recent entry must survive")
	}
	if s.Bytes() > 100 {
		t.Fatalf("store bytes = %d, want <= 100", s.Bytes())
	}
}

func TestLRUStoreMaxEntryBytesOverride(t *testing.T) {
	s := NewLRUStoreWithBytes(10, time.Hour, 1<<20, 512<<10)
	entry := Entry{ResponseBody: bytes.Repeat([]byte("x"), 513<<10)}
	if err := s.Put(context.Background(), "big", entry); err == nil {
		t.Fatal("entry over MaxEntryBytes must be rejected")
	}
}
