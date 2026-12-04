// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import "golang.org/x/sync/singleflight"

// promptMissFlight deduplicates simultaneous exact-prompt-cache misses. Only
// non-streaming requests reach this path: a streamed answer cannot be replayed
// to a second waiter, and the chat handler gates on !reqBody.Stream before it
// ever looks at the cache.
type promptMissFlight struct {
	group singleflight.Group
}

// Do runs upstream once per key for all callers overlapping in time. A
// singleflight result is shared by reference; callers that write it must not
// mutate the returned slice.
func (d *promptMissFlight) Do(key string, upstream func() ([]byte, error)) ([]byte, error, bool) {
	v, err, shared := d.group.Do(key, func() (any, error) {
		return upstream()
	})
	body, _ := v.([]byte)
	return body, err, shared
}
