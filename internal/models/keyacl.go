// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package models

import (
	"encoding/json"
	"fmt"
	"strings"
)

// keyacl.go holds the VansRouter ACL shapes ported onto apiKeys:
// allowedProviders, allowedCombos and allowedKinds. All three columns store
// a JSON array of names; "" means unrestricted — the same "empty is not set"
// convention the permissions and ipWhitelist columns use — so a key written
// before the columns existed keeps working. A stored "[]" means nothing is
// allowed, which is the operator's explicit choice, not an accident of the
// migration. A stored value that fails to parse fails OPEN: the dashboard
// refuses malformed values at write time, so one that got here can only come
// from a restore or a hand edit, and a typo must not brick the key.

// KeyServiceKind names one kind of work a key may be allowed to do. The set
// is the one VansRouter enforces at its handlers (chat.js "llm",
// embeddings.js "embedding", imageGeneration.js "image", tts.js "tts",
// videoGeneration.js "video", systemone.js "systemone", fetch.js
// "webFetch"); "stt" covers audio transcriptions, and "web" covers the
// search/scrape/fetch lanes.
type KeyServiceKind string

const (
	// KeyServiceLLM covers the completion surfaces: /chat/completions,
	// /messages, /responses and /api/chat.
	KeyServiceLLM KeyServiceKind = "llm"
	// KeyServiceEmbedding covers /embeddings and /rerank.
	KeyServiceEmbedding KeyServiceKind = "embedding"
	// KeyServiceImage covers /images/*.
	KeyServiceImage KeyServiceKind = "image"
	// KeyServiceTTS covers /audio/speech.
	KeyServiceTTS KeyServiceKind = "tts"
	// KeyServiceSTT covers /audio/transcriptions and /audio/translations.
	KeyServiceSTT KeyServiceKind = "stt"
	// KeyServiceVideo covers /videos/*.
	KeyServiceVideo KeyServiceKind = "video"
	// KeyServiceWeb covers /search, /scrape and /web/fetch.
	KeyServiceWeb KeyServiceKind = "web"
	// KeyServiceSystemOne covers /systemone.
	KeyServiceSystemOne KeyServiceKind = "systemone"
)

// keyServiceKinds is the canonical set, used to validate an allowedKinds
// list at the boundary instead of discovering a typo mid-request.
var keyServiceKinds = map[KeyServiceKind]bool{
	KeyServiceLLM:       true,
	KeyServiceEmbedding: true,
	KeyServiceImage:     true,
	KeyServiceTTS:       true,
	KeyServiceSTT:       true,
	KeyServiceVideo:     true,
	KeyServiceWeb:       true,
	KeyServiceSystemOne: true,
}

// IsValidKeyServiceKind reports whether name is one of the known kinds.
func IsValidKeyServiceKind(name string) bool {
	return keyServiceKinds[KeyServiceKind(name)]
}

// KeyServiceKinds lists every known kind, for dashboards that render the
// choices.
func KeyServiceKinds() []KeyServiceKind {
	return []KeyServiceKind{
		KeyServiceLLM, KeyServiceEmbedding, KeyServiceImage, KeyServiceTTS,
		KeyServiceSTT, KeyServiceVideo, KeyServiceWeb, KeyServiceSystemOne,
	}
}

// ServiceKindForPath maps an engine request path onto the service kind its
// allowedKinds list is written against. The second return is false for paths
// that belong to no kind — the model catalog, files and batches are not
// kind-gated, and neither is any infra endpoint. An unmapped path is never
// kind-gated: a restriction that names no kind for the path has nothing to
// refuse.
func ServiceKindForPath(path string) (KeyServiceKind, bool) {
	p := path
	// Versioned and /api-prefixed aliases mount the same handlers, so the
	// kind follows the handler, not the prefix — the same stripping
	// EndpointFamilyForPath applies.
	for _, prefix := range []string{"/v1/", "/api/v1/", "/api/"} {
		if strings.HasPrefix(p, prefix) {
			p = strings.TrimPrefix(p, prefix)
			break
		}
	}
	p = strings.TrimPrefix(p, "/")
	switch {
	case p == "chat/completions" || p == "chat" ||
		p == "messages" || strings.HasPrefix(p, "messages/") ||
		p == "responses" || strings.HasPrefix(p, "responses/"):
		return KeyServiceLLM, true
	case p == "embeddings" || p == "rerank":
		return KeyServiceEmbedding, true
	case strings.HasPrefix(p, "images/"):
		return KeyServiceImage, true
	case p == "audio/speech":
		return KeyServiceTTS, true
	case p == "audio/transcriptions" || p == "audio/translations":
		return KeyServiceSTT, true
	case strings.HasPrefix(p, "videos/"):
		return KeyServiceVideo, true
	case p == "search" || p == "scrape" || p == "web/fetch":
		return KeyServiceWeb, true
	case p == "systemone":
		return KeyServiceSystemOne, true
	}
	return "", false
}

// ParseAllowedList parses one stored allowed-* column: a JSON array of
// names. "" parses to nil, which callers read as "unrestricted". A value
// that is not a JSON array of strings is an error, not a silent empty list.
func ParseAllowedList(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	var items []string
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse allowed list: %w", err)
	}
	return items, nil
}

// HasAllowedProviders reports whether the key carries a provider restriction
// at all. A nil key has none.
func HasAllowedProviders(key *APIKey) bool {
	return key != nil && strings.TrimSpace(key.AllowedProviders) != ""
}

// HasAllowedCombos reports whether the key carries a combo restriction.
func HasAllowedCombos(key *APIKey) bool {
	return key != nil && strings.TrimSpace(key.AllowedCombos) != ""
}

// HasAllowedKinds reports whether the key carries a service-kind restriction.
func HasAllowedKinds(key *APIKey) bool {
	return key != nil && strings.TrimSpace(key.AllowedKinds) != ""
}

// IsProviderAllowed reports whether any of the candidate provider spellings
// is on the key's allowedProviders list. A key with no list allows every
// provider; an empty list allows none. Candidates are spellings of the same
// provider — the resolved id, its alias, the node prefix the client used —
// so the caller, which knows the resolution, supplies them all and this
// function stays a pure membership test. An unparsable stored list fails
// open: a typo must not lock the key out of every provider at once.
func IsProviderAllowed(key *APIKey, candidates ...string) bool {
	if !HasAllowedProviders(key) {
		return true
	}
	allowed, err := ParseAllowedList(key.AllowedProviders)
	if err != nil {
		return true
	}
	if len(allowed) == 0 {
		return false
	}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		for _, name := range allowed {
			if name == candidate {
				return true
			}
		}
	}
	return false
}

// IsComboAllowed reports whether the combo name is on the key's allowedCombos
// list. A "combo/" prefix on the requested name is stripped first, so both
// spellings of a combo match. A key with no list allows every combo; an
// empty list allows none. An unparsable stored list fails open.
func IsComboAllowed(key *APIKey, comboName string) bool {
	if !HasAllowedCombos(key) {
		return true
	}
	allowed, err := ParseAllowedList(key.AllowedCombos)
	if err != nil {
		return true
	}
	if len(allowed) == 0 {
		return false
	}
	name := strings.TrimSpace(strings.TrimPrefix(comboName, "combo/"))
	for _, entry := range allowed {
		if entry == name {
			return true
		}
	}
	return false
}

// IsKindAllowed reports whether the service kind is on the key's allowedKinds
// list. A key with no list allows every kind; an empty list allows none. An
// unparsable stored list fails open.
func IsKindAllowed(key *APIKey, kind KeyServiceKind) bool {
	if !HasAllowedKinds(key) {
		return true
	}
	allowed, err := ParseAllowedList(key.AllowedKinds)
	if err != nil {
		return true
	}
	if len(allowed) == 0 {
		return false
	}
	for _, name := range allowed {
		if KeyServiceKind(name) == kind {
			return true
		}
	}
	return false
}
