// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

const syncedCatalogFixture = `{"object":"list","data":[
	{"id":"big-pickle","type":"chat","name":"Big Pickle"},
	{"id":"mimo-v2.6-flash-free","type":"chat","name":"MiMo-V2.6-Flash Free"},
	{"id":"deepseek-v4-flash-free","type":"chat","name":"DeepSeek V4 Flash Free"},
	{"id":"jev-1.13-free","type":"decision","name":"Jev 1.13 Free"},
	{"id":"claude-opus-5","type":"chat","name":"Claude Opus 5"},
	{"id":"text-embedding-3-small","type":"embedding","name":"Text Embedding 3 Small"},
	{"id":"","type":"chat","name":"Nameless"}
]}`

func TestParseOpencodeFreeCatalog(t *testing.T) {
	models, err := ParseOpencodeFreeCatalog([]byte(syncedCatalogFixture))
	if err != nil {
		t.Fatalf("ParseOpencodeFreeCatalog() error = %v", err)
	}
	got := make([]string, len(models))
	for i, m := range models {
		got[i] = m.ID
	}
	// Sorted by id: the paid model (no -free suffix, not a known free id),
	// the embedding model and the nameless row are out; the dead
	// deepseek-v4-flash-free is out even though it ends in -free.
	want := []string{"big-pickle", "jev-1.13-free", "mimo-v2.6-flash-free"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseOpencodeFreeCatalog() ids = %v, want %v", got, want)
	}
	byID := make(map[string]SyncedModel, len(models))
	for _, m := range models {
		byID[m.ID] = m
	}
	if byID["jev-1.13-free"].Kind != "decision" {
		t.Errorf("jev-1.13-free Kind = %q, want %q", byID["jev-1.13-free"].Kind, "decision")
	}
	if byID["big-pickle"].Name != "Big Pickle" {
		t.Errorf("big-pickle Name = %q, want %q", byID["big-pickle"].Name, "Big Pickle")
	}

	for _, tc := range []struct {
		name    string
		payload string
	}{
		{"missing data array", `{"object":"list"}`},
		{"invalid json", `{not json`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseOpencodeFreeCatalog([]byte(tc.payload)); err == nil {
				t.Errorf("ParseOpencodeFreeCatalog(%s) expected error, got nil", tc.name)
			}
		})
	}
}

func TestFetchOpencodeFreeCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(syncedCatalogFixture))
	}))
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	models, err := FetchOpencodeFreeCatalog(context.Background(), client, server.URL)
	if err != nil {
		t.Fatalf("FetchOpencodeFreeCatalog() error = %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("FetchOpencodeFreeCatalog() returned %d models, want 3", len(models))
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer failing.Close()
	if _, err := FetchOpencodeFreeCatalog(context.Background(), client, failing.URL); err == nil {
		t.Errorf("FetchOpencodeFreeCatalog() on 502 expected error, got nil")
	}
}

func TestSyncedModelsOverride(t *testing.T) {
	t.Cleanup(func() { ClearSyncedModels("opencode") })

	before := GetProviderModels("opencode")
	if len(before) == 0 {
		t.Fatalf("GetProviderModels(opencode) is empty before sync, want the shipped list")
	}

	synced := []SyncedModel{
		{ID: "big-pickle", Kind: "chat", Name: "Big Pickle"},
		{ID: "seaglass-alpha-free", Kind: "chat", Name: "Seaglass Alpha Free"},
	}
	SetSyncedModels("opencode", synced)

	for _, id := range []string{"opencode", "oc"} {
		got := GetProviderModels(id)
		want := []string{"big-pickle", "seaglass-alpha-free"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetProviderModels(%q) after sync = %v, want %v", id, got, want)
		}
	}

	effective := EffectiveProviderModels()
	if !reflect.DeepEqual(effective["opencode"], []string{"big-pickle", "seaglass-alpha-free"}) {
		t.Errorf("EffectiveProviderModels()[opencode] = %v, want synced ids", effective["opencode"])
	}
	if !reflect.DeepEqual(effective["oc"], []string{"big-pickle", "seaglass-alpha-free"}) {
		t.Errorf("EffectiveProviderModels()[oc] = %v, want synced ids", effective["oc"])
	}

	ClearSyncedModels("opencode")
	if got := GetProviderModels("opencode"); !reflect.DeepEqual(got, before) {
		t.Errorf("GetProviderModels(opencode) after clear = %v, want shipped %v", got, before)
	}
}

func TestLoadSyncedSnapshots(t *testing.T) {
	t.Cleanup(func() { ClearSyncedModels("opencode") })

	kv := map[string]string{
		"opencode": `{"provider":"opencode","models":[{"id":"big-pickle","kind":"chat","name":"Big Pickle"}],"syncedAt":"2026-12-03T00:00:00Z","source":"https://opencode.ai/zen/v1/models","fetcherType":"opencode-free"}`,
		"broken":   `{not json`,
		"empty":    `{"provider":"empty","models":[]}`,
	}
	if loaded := LoadSyncedSnapshots(kv); loaded != 1 {
		t.Errorf("LoadSyncedSnapshots() loaded = %d, want 1", loaded)
	}
	if got := SyncedModelIDs("opencode"); !reflect.DeepEqual(got, []string{"big-pickle"}) {
		t.Errorf("SyncedModelIDs(opencode) = %v, want [big-pickle]", got)
	}
}
