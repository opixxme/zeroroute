package semanticcache

import (
	"strconv"
	"time"

	"zrouterx/proxy/internal/envcompat"
)

// NewLRUStoreWithBytes bounds response payloads as well as entry count and TTL.
// Payload byte accounting excludes keys and container overhead.
func NewLRUStoreWithBytes(maxEntries int, ttl time.Duration, maxBytes, maxEntryBytes int64) *LRUStore {
	store := NewLRUStore(maxEntries, ttl)
	if maxBytes > 0 {
		store.maxBytes = maxBytes
	}
	if maxEntryBytes > 0 {
		store.maxEntryBytes = maxEntryBytes
	}
	return store
}

func (s *LRUStore) enforceByteBudget() {
	for s.bytes > s.maxBytes && s.evictList.Len() > 0 {
		s.removeOldest()
	}
}

// Bytes reports retained response payload bytes.
func (s *LRUStore) Bytes() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.bytes
}

func applyByteBudgetEnv(cfg *Config) {
	for _, setting := range []struct {
		name   string
		target *int64
	}{
		{"ZROUTERX_SEMANTIC_CACHE_MAX_BYTES", &cfg.MaxBytes},
		{"ZROUTERX_SEMANTIC_CACHE_MAX_ENTRY_BYTES", &cfg.MaxEntryBytes},
	} {
		value, err := strconv.ParseInt(envcompat.Getenv(setting.name), 10, 64)
		if err == nil && value > 0 {
			*setting.target = value
		}
	}
}
