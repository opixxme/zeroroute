// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

// comboVersionConflicts reports whether a combo edit is blocked by an
// optimistic-lock mismatch (A11). `provided` is the updatedAt the editor sent;
// `current` is the row's updatedAt at write time. An empty provided version
// means the client did not opt into optimistic locking, so the edit saves
// directly (the historical default). A stale version returns true and the
// handler answers 409 instead of silently overwriting a concurrent edit.
func comboVersionConflicts(provided, current string) bool {
	if provided == "" {
		return false
	}
	return provided != current
}
