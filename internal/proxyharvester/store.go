// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyharvester

// PoolStore is the seam between the daemon and the proxy-pool table. The
// daemon only ever lists what exists (for dedupe) and inserts the live
// survivors; it never edits or deletes a pool the operator already has.

import "context"

// ExistingPool is one pool the store already holds, reduced to the two
// fields dedupe needs: its URL(s) and the egress address it was probed
// from, if one was recorded.
type ExistingPool struct {
	URLs     []string
	EgressIP string
}

// NewPool is one live candidate to import: an ordinary http pool, active,
// with the egress address and country recorded so the next cycle can
// dedupe on them.
type NewPool struct {
	Name      string
	ProxyURL  string
	EgressIP  string
	Loc       string
	LatencyMs int64
}

// PoolStore persists harvested pools.
type PoolStore interface {
	// ListPools returns every pool the store holds, for dedupe.
	ListPools(ctx context.Context) ([]ExistingPool, error)
	// InsertPool stores one live candidate and returns its pool id.
	InsertPool(ctx context.Context, pool NewPool) (string, error)
}
