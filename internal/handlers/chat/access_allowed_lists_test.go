// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/models"
)

// access_allowed_lists_test.go covers the VansRouter ACL lists
// (allowedProviders / allowedCombos) on the dispatch gate: a key restricted
// to one provider is refused on every other provider with 403
// provider_not_allowed, a key restricted to one combo is refused on every
// other combo with 403 combo_not_allowed, and a key with no lists behaves
// exactly as before.

func setupAllowedListsTestDB(t *testing.T) *ChatHandler {
	t.Helper()
	_, repo, _ := setupFailClosedTestDB(t)
	if err := repo.CreateCombo("c-gretonger", "Gretonger", "combo", `["openai/gpt-4o"]`, "fallback"); err != nil {
		t.Fatalf("CreateCombo Gretonger: %v", err)
	}
	if err := repo.CreateCombo("c-progaming", "Progaming", "combo", `["anthropic/claude-sonnet"]`, "fallback"); err != nil {
		t.Fatalf("CreateCombo Progaming: %v", err)
	}
	return NewChatHandler(repo)
}

func TestCheckModelAccessAllowedLists(t *testing.T) {
	h := setupAllowedListsTestDB(t)

	t.Run("no lists allow everything", func(t *testing.T) {
		key := &models.APIKey{ID: "k-open"}
		for _, model := range []string{"openai/gpt-4o", "anthropic/claude-sonnet", "Gretonger"} {
			if err := h.checkModelAccess(key, model); err != nil {
				t.Errorf("checkModelAccess(%q) = %v, want nil", model, err)
			}
		}
	})

	t.Run("provider list allows its provider only", func(t *testing.T) {
		key := &models.APIKey{ID: "k-prov", AllowedProviders: `["openai"]`}
		if err := h.checkModelAccess(key, "openai/gpt-4o"); err != nil {
			t.Errorf("checkModelAccess(openai/gpt-4o) = %v, want nil", err)
		}
		err := h.checkModelAccess(key, "anthropic/claude-sonnet")
		if err == nil || !IsProviderNotAllowed(err) {
			t.Fatalf("checkModelAccess(anthropic/...) = %v, want ErrProviderNotAllowed", err)
		}
		rec := httptest.NewRecorder()
		writeModelAccessError(rec, err)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if env := decodeErrorEnvelope(t, rec.Body.Bytes()); env.Error.Code != "provider_not_allowed" {
			t.Fatalf("error.code = %q, want provider_not_allowed", env.Error.Code)
		}
	})

	t.Run("provider alias spellings match", func(t *testing.T) {
		// "ag" resolves to antigravity, so a list naming the alias allows it.
		key := &models.APIKey{ID: "k-alias", AllowedProviders: `["ag"]`}
		if err := h.checkModelAccess(key, "ag/gemini-3.1-flash-image"); err != nil {
			t.Errorf("checkModelAccess(ag/...) = %v, want nil (alias spelling)", err)
		}
	})

	t.Run("combo list allows its combo only", func(t *testing.T) {
		key := &models.APIKey{ID: "k-combo", AllowedCombos: `["Gretonger"]`}
		if err := h.checkModelAccess(key, "Gretonger"); err != nil {
			t.Errorf("checkModelAccess(Gretonger) = %v, want nil", err)
		}
		err := h.checkModelAccess(key, "Progaming")
		if err == nil || !IsComboNotAllowed(err) {
			t.Fatalf("checkModelAccess(Progaming) = %v, want ErrComboNotAllowed", err)
		}
		rec := httptest.NewRecorder()
		writeModelAccessError(rec, err)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if env := decodeErrorEnvelope(t, rec.Body.Bytes()); env.Error.Code != "combo_not_allowed" {
			t.Fatalf("error.code = %q, want combo_not_allowed", env.Error.Code)
		}
	})

	t.Run("combo list does not gate provider models", func(t *testing.T) {
		key := &models.APIKey{ID: "k-combo2", AllowedCombos: `["Gretonger"]`}
		if err := h.checkModelAccess(key, "openai/gpt-4o"); err != nil {
			t.Errorf("checkModelAccess(openai/gpt-4o) = %v, want nil (combo list is not a provider list)", err)
		}
	})

	t.Run("provider list does not gate combos", func(t *testing.T) {
		key := &models.APIKey{ID: "k-prov2", AllowedProviders: `["openai"]`}
		if err := h.checkModelAccess(key, "Gretonger"); err != nil {
			t.Errorf("checkModelAccess(Gretonger) = %v, want nil (provider list is not a combo list)", err)
		}
	})

	t.Run("empty provider list allows nothing", func(t *testing.T) {
		key := &models.APIKey{ID: "k-none", AllowedProviders: `[]`}
		if err := h.checkModelAccess(key, "openai/gpt-4o"); !IsProviderNotAllowed(err) {
			t.Errorf("checkModelAccess() = %v, want ErrProviderNotAllowed", err)
		}
	})
}

func TestFilterModelsByAllowedLists(t *testing.T) {
	h := setupAllowedListsTestDB(t)
	entries := []ModelInfoObject{
		{ID: "gpt-4o", OwnedBy: "openai"},
		{ID: "claude-sonnet", OwnedBy: "anthropic"},
		{ID: "Gretonger", OwnedBy: "combo"},
		{ID: "Progaming", OwnedBy: "combo"},
	}

	t.Run("no lists keep the listing", func(t *testing.T) {
		if got := h.filterModelsByAllowedLists(&models.APIKey{ID: "k-open"}, entries); len(got) != 4 {
			t.Errorf("len = %d, want 4", len(got))
		}
	})
	t.Run("provider list narrows provider entries only", func(t *testing.T) {
		// VansRouter checks each axis independently: a combo entry is gated
		// by the combo list alone, so a provider-only restriction leaves
		// combos visible — exactly as dispatch lets the same key call them.
		got := h.filterModelsByAllowedLists(&models.APIKey{ID: "k-prov", AllowedProviders: `["openai"]`}, entries)
		want := map[string]bool{"gpt-4o": true, "Gretonger": true, "Progaming": true}
		if len(got) != 3 {
			t.Fatalf("got %v, want gpt-4o + both combos", got)
		}
		for _, m := range got {
			if !want[m.ID] {
				t.Errorf("got %q, want only gpt-4o + combos", m.ID)
			}
		}
	})
	t.Run("combo list narrows combo entries only", func(t *testing.T) {
		// Mirror image: a combo-only restriction leaves provider entries
		// visible, as dispatch lets the same key call them.
		got := h.filterModelsByAllowedLists(&models.APIKey{ID: "k-combo", AllowedCombos: `["Gretonger"]`}, entries)
		want := map[string]bool{"gpt-4o": true, "claude-sonnet": true, "Gretonger": true}
		if len(got) != 3 {
			t.Fatalf("got %v, want both providers + Gretonger", got)
		}
		for _, m := range got {
			if !want[m.ID] {
				t.Errorf("got %q, want only providers + Gretonger", m.ID)
			}
		}
	})
}
