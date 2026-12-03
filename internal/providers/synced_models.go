// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/pricing"
)

// SyncedModelsKVScope is the kv scope the dashboard stores per-provider
// catalog sync snapshots under, keyed by canonical provider id.
const SyncedModelsKVScope = "syncedModels"

// SyncedModel is one model a catalog sync recorded for a provider. Kind is
// the upstream catalog's own type ("chat", "decision", …) verbatim, so the
// dashboard can keep filtering non-chat rows out of the chat lists the same
// way it does for the built-in catalog — a "decision" row stays a systemone
// row, it just stops being advertised as a chat model.
type SyncedModel struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"`
	Name string `json:"name,omitempty"`
}

// SyncedSnapshot is the stored result of one catalog sync for one provider.
type SyncedSnapshot struct {
	Provider    string        `json:"provider"`
	Models      []SyncedModel `json:"models"`
	SyncedAt    string        `json:"syncedAt"`
	Source      string        `json:"source"`
	FetcherType string        `json:"fetcherType,omitempty"`
}

var (
	syncedModelsMu sync.RWMutex
	syncedModels   = map[string][]SyncedModel{}
)

// SetSyncedModels installs a synced model list as the provider's effective
// catalog. It replaces the shipped list for every reader of
// GetProviderModels until cleared or the process restarts (the dashboard
// reloads the stored snapshots from kv at boot).
func SetSyncedModels(provider string, models []SyncedModel) {
	canon := ResolveAlias(provider)
	if canon == "" {
		canon = provider
	}
	cp := make([]SyncedModel, len(models))
	copy(cp, models)
	syncedModelsMu.Lock()
	syncedModels[canon] = cp
	syncedModelsMu.Unlock()
}

// GetSyncedModels returns the synced list for a provider (alias or id), or
// nil when the provider was never synced. The returned slice is a copy.
func GetSyncedModels(provider string) []SyncedModel {
	canon := ResolveAlias(provider)
	if canon == "" {
		canon = provider
	}
	syncedModelsMu.RLock()
	defer syncedModelsMu.RUnlock()
	if m, ok := syncedModels[canon]; ok {
		cp := make([]SyncedModel, len(m))
		copy(cp, m)
		return cp
	}
	return nil
}

// SyncedModelIDs returns just the ids of a provider's synced list.
func SyncedModelIDs(provider string) []string {
	synced := GetSyncedModels(provider)
	ids := make([]string, len(synced))
	for i, m := range synced {
		ids[i] = m.ID
	}
	return ids
}

// ClearSyncedModels drops a provider's synced list, restoring its shipped
// catalog. Used by the dashboard's clear-sync action and by tests.
func ClearSyncedModels(provider string) {
	canon := ResolveAlias(provider)
	if canon == "" {
		canon = provider
	}
	syncedModelsMu.Lock()
	delete(syncedModels, canon)
	syncedModelsMu.Unlock()
}

// SyncedModelProviders returns the canonical ids that currently have a synced
// list, sorted for stable output.
func SyncedModelProviders() []string {
	syncedModelsMu.RLock()
	defer syncedModelsMu.RUnlock()
	out := make([]string, 0, len(syncedModels))
	for provider := range syncedModels {
		out = append(out, provider)
	}
	sort.Strings(out)
	return out
}

// LoadSyncedSnapshots installs every snapshot in a kv scope dump (key =
// canonical provider id, value = SyncedSnapshot JSON) into the in-memory
// store. Rows that do not parse are skipped, never fatal: a corrupt row must
// not keep the gateway from booting. Returns how many snapshots loaded.
func LoadSyncedSnapshots(kv map[string]string) int {
	loaded := 0
	for key, raw := range kv {
		var snap SyncedSnapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil || len(snap.Models) == 0 {
			continue
		}
		provider := snap.Provider
		if provider == "" {
			provider = key
		}
		SetSyncedModels(provider, snap.Models)
		loaded++
	}
	return loaded
}

// ParseSyncedSnapshot decodes one stored snapshot.
func ParseSyncedSnapshot(data []byte) (SyncedSnapshot, error) {
	var snap SyncedSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return SyncedSnapshot{}, err
	}
	return snap, nil
}

// deadOpencodeFreeModels are ids the Zen listing advertised before that the
// chat endpoint refuses anyway (see the opencode block in freemodels.go): a
// sync that re-added them would advertise a model that answers 400/500.
var deadOpencodeFreeModels = map[string]bool{
	"deepseek-v4-flash-free": true,
}

// ParseOpencodeFreeCatalog parses an opencode.ai/zen/v1/models payload and
// returns the free models in it, using the same rule the dashboard's
// "Suggested free models" filter uses: an id ending in "-free", plus the
// zero-priced ids without that suffix (pricing.KnownFreeModels), minus the
// ids the chat endpoint refuses. The catalog's own type is kept as Kind so
// non-chat rows (a "decision" model) stay distinguishable downstream.
func ParseOpencodeFreeCatalog(data []byte) ([]SyncedModel, error) {
	var payload struct {
		Data []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse opencode catalog: %w", err)
	}
	if payload.Data == nil {
		return nil, fmt.Errorf("parse opencode catalog: missing data array")
	}
	seen := make(map[string]bool, len(payload.Data))
	out := make([]SyncedModel, 0, len(payload.Data))
	for _, m := range payload.Data {
		if m.ID == "" || seen[m.ID] || deadOpencodeFreeModels[m.ID] {
			continue
		}
		free := strings.HasSuffix(m.ID, "-free")
		if !free {
			for _, known := range pricing.KnownFreeModels {
				if m.ID == known {
					free = true
					break
				}
			}
		}
		if !free {
			continue
		}
		seen[m.ID] = true
		name := m.Name
		if name == "" {
			name = m.ID
		}
		out = append(out, SyncedModel{ID: m.ID, Kind: m.Type, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// FetchOpencodeFreeCatalog GETs an opencode.ai/zen/v1/models catalog and
// returns the free models in it. The caller supplies the client (timeout
// included) so tests can point it at a stub instead of the network.
func FetchOpencodeFreeCatalog(ctx context.Context, client *http.Client, url string) ([]SyncedModel, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create catalog request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("catalog request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog request failed: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("read catalog body: %w", err)
	}
	return ParseOpencodeFreeCatalog(body)
}
