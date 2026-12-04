// ZRouterX — ported from upstream 9routerX (https://github.com/yanstd888/9routerx)
package media

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"zrouterx/proxy/internal/handlers/chat"
)

// TestProbeModelForHealth_DisabledPinIsNotAttempted pins P-2: a probe pinned to
// a disabled connection is refused on purpose (a ping exists to start THAT
// account's window, never redirected to another account). Before this fix the
// refusal reached the dashboard as a plain error with latencyMs ~0, so the
// operator read "model dead". It is "not tested": the verdict must say so in a
// note rather than paint the row red.
func TestProbeModelForHealth_DisabledPinIsNotAttempted(t *testing.T) {
	repo, cleanup := setupMediaTestDB(t)
	t.Cleanup(cleanup)
	data, _ := json.Marshal(map[string]any{"apiKey": "sk-x", "baseUrl": "http://127.0.0.1:1"})
	if err := repo.CreateProviderConnectionFull("conn-off", "deepseek", "apikey", "off", nil, string(data)); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	// isActive=0 is what the dashboard toggle writes; that is the "disabled"
	// verdict the probe must honour instead of redirecting.
	if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET isActive = 0 WHERE id = 'conn-off'`); err != nil {
		t.Fatalf("disable connection: %v", err)
	}
	chatH := chat.NewChatHandler(repo)
	h := NewMediaHandler(repo, nil, chatH)
	got := h.probeModel(newProbeRequest(t), "deepseek/deepseek-chat", "")
	if got.OK {
		t.Fatalf("probe of a disabled pinned account reported ok: %+v", got)
	}
	if got.Note == "" {
		t.Fatalf("a not-attempted refusal produced no note: %+v", got)
	}
	if got.Error != "" {
		t.Errorf("a not-attempted refusal was painted as an error (%q); it should be a note so the row is not read as dead", got.Error)
	}
}

func newProbeRequest(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/api/models/test", nil)
	if err != nil {
		t.Fatalf("new probe request: %v", err)
	}
	return req
}
