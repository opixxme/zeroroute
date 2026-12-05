// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package models

import "testing"

func TestServiceKindForPath(t *testing.T) {
	tests := []struct {
		path string
		kind KeyServiceKind
		ok   bool
	}{
		{"/v1/chat/completions", KeyServiceLLM, true},
		{"/v1/messages", KeyServiceLLM, true},
		{"/v1/responses", KeyServiceLLM, true},
		{"/api/chat", KeyServiceLLM, true},
		{"/v1/embeddings", KeyServiceEmbedding, true},
		{"/v1/rerank", KeyServiceEmbedding, true},
		{"/v1/images/generations", KeyServiceImage, true},
		{"/v1/audio/speech", KeyServiceTTS, true},
		{"/v1/audio/transcriptions", KeyServiceSTT, true},
		{"/v1/videos/generations", KeyServiceVideo, true},
		{"/v1/search", KeyServiceWeb, true},
		{"/v1/web/fetch", KeyServiceWeb, true},
		{"/v1/systemone", KeyServiceSystemOne, true},
		{"/v1/models", "", false},
		{"/v1/files", "", false},
		{"/v1/batches", "", false},
		{"/health", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			kind, ok := ServiceKindForPath(tt.path)
			if kind != tt.kind || ok != tt.ok {
				t.Errorf("ServiceKindForPath(%q) = (%q, %v), want (%q, %v)", tt.path, kind, ok, tt.kind, tt.ok)
			}
		})
	}
}

func TestParseAllowedList(t *testing.T) {
	if list, err := ParseAllowedList(""); err != nil || list != nil {
		t.Errorf("ParseAllowedList(%q) = %v, %v, want nil, nil", "", list, err)
	}
	list, err := ParseAllowedList(`["openai","gonka"]`)
	if err != nil || len(list) != 2 || list[0] != "openai" || list[1] != "gonka" {
		t.Errorf("ParseAllowedList() = %v, %v, want [openai gonka], nil", list, err)
	}
	if _, err := ParseAllowedList(`{"a":1}`); err == nil {
		t.Errorf("ParseAllowedList(object) should error")
	}
	if _, err := ParseAllowedList(`not json`); err == nil {
		t.Errorf("ParseAllowedList(garbage) should error")
	}
}

func TestIsProviderAllowed(t *testing.T) {
	open := &APIKey{}
	if !IsProviderAllowed(open, "openai") {
		t.Errorf("key without a list should allow every provider")
	}
	none := &APIKey{AllowedProviders: "[]"}
	if IsProviderAllowed(none, "openai") {
		t.Errorf("key with an empty list should allow no provider")
	}
	key := &APIKey{AllowedProviders: `["gonka","openai"]`}
	if !IsProviderAllowed(key, "gonka") {
		t.Errorf("listed provider should be allowed")
	}
	if IsProviderAllowed(key, "anthropic") {
		t.Errorf("unlisted provider should be denied")
	}
	if !IsProviderAllowed(key, "other-id", "openai") {
		t.Errorf("any matching candidate should allow")
	}
	broken := &APIKey{AllowedProviders: `{"a":1}`}
	if !IsProviderAllowed(broken, "openai") {
		t.Errorf("unparsable list should fail open")
	}
}

func TestIsComboAllowed(t *testing.T) {
	open := &APIKey{}
	if !IsComboAllowed(open, "Gretonger") {
		t.Errorf("key without a list should allow every combo")
	}
	key := &APIKey{AllowedCombos: `["Gretonger"]`}
	if !IsComboAllowed(key, "Gretonger") || !IsComboAllowed(key, "combo/Gretonger") {
		t.Errorf("listed combo should be allowed in both spellings")
	}
	if IsComboAllowed(key, "Progaming") {
		t.Errorf("unlisted combo should be denied")
	}
	none := &APIKey{AllowedCombos: "[]"}
	if IsComboAllowed(none, "Gretonger") {
		t.Errorf("key with an empty list should allow no combo")
	}
}

func TestIsKindAllowed(t *testing.T) {
	open := &APIKey{}
	if !IsKindAllowed(open, KeyServiceImage) {
		t.Errorf("key without a list should allow every kind")
	}
	key := &APIKey{AllowedKinds: `["llm"]`}
	if !IsKindAllowed(key, KeyServiceLLM) {
		t.Errorf("listed kind should be allowed")
	}
	if IsKindAllowed(key, KeyServiceImage) {
		t.Errorf("unlisted kind should be denied")
	}
	if !IsValidKeyServiceKind("llm") || IsValidKeyServiceKind("teleport") {
		t.Errorf("IsValidKeyServiceKind should accept llm and reject teleport")
	}
}
