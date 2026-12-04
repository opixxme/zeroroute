// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import (
	"testing"

	"zrouterx/proxy/internal/db"
)

// TestHandleModelsQFilter pins F11: a ?q= substring query narrows the catalog
// to models whose id contains the term, case-insensitively. The catalog is the
// full static list (?all=1) so the assertion does not depend on which
// connections exist in this test's database.
func TestHandleModelsQFilter(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	handler := NewChatHandler(db.NewRepo(database))

	all := fetchModels(t, handler, "?all=1")
	target := ""
	for _, id := range all.ids() {
		if len(id) >= 6 {
			target = id
			break
		}
	}
	if target == "" {
		t.Fatal("no model id long enough to substring-match")
	}

	// A prefix of the target id returns it...
	got := fetchModels(t, handler, "?all=1&q="+target[:4])
	if !containsID(got.ids(), target) {
		t.Errorf("q=%q did not return the matching model %q", target[:4], target)
	}
	// ...and a term that matches no id returns an empty list, not the catalog.
	none := fetchModels(t, handler, "?all=1&q=zzzno-such-model")
	if len(none.ids()) != 0 {
		t.Errorf("q=zzzno-such-model returned %d models, want none", len(none.ids()))
	}
}

// TestHandleModelsQFilterCaseInsensitive pins that q is matched without regard
// to case, so a client typing "Claude" or "claude" gets the same rows.
func TestHandleModelsQFilterCaseInsensitive(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	handler := NewChatHandler(db.NewRepo(database))

	all := fetchModels(t, handler, "?all=1")
	target := ""
	for _, id := range all.ids() {
		if len(id) >= 5 {
			target = id
			break
		}
	}
	if target == "" {
		t.Fatal("catalog too short to test")
	}
	lower := fetchModels(t, handler, "?all=1&q="+lowerFirst(target))
	upper := fetchModels(t, handler, "?all=1&q="+upperFirst(target))
	if !containsID(lower.ids(), target) || !containsID(upper.ids(), target) {
		t.Errorf("q filter not case-insensitive: lower has %v, upper has %v, target %q",
			containsID(lower.ids(), target), containsID(upper.ids(), target), target)
	}
}

// TestHandleModelsQFilterAbsentListsEverything pins the backwards-compat
// contract: with no ?q= the endpoint keeps returning the full catalog, so
// existing clients are unaffected.
func TestHandleModelsQFilterAbsentListsEverything(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	handler := NewChatHandler(db.NewRepo(database))

	all := fetchModels(t, handler, "?all=1")
	noQ := fetchModels(t, handler, "?all=1&q=")
	if len(all.ids()) != len(noQ.ids()) {
		t.Errorf("?all=1 returned %d models but ?all=1&q= returned %d, want equal",
			len(all.ids()), len(noQ.ids()))
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	if c := s[0]; c >= 'A' && c <= 'Z' {
		return string(c+32) + s[1:]
	}
	return s
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	if c := s[0]; c >= 'a' && c <= 'z' {
		return string(c-32) + s[1:]
	}
	return s
}
