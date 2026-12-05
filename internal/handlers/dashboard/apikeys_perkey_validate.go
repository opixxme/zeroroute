// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"encoding/json"
	"fmt"

	"zrouterx/proxy/internal/models"
)

// apikeys_perkey_validate.go validates the serenhope per-key governance fields
// (port(serenhope)) before HandleUpdateApiKey writes them. The middleware that
// enforces these fields per request parses them again on the read side, so a
// value the dashboard would refuse never reaches a live key row.

// maxAPIKeySystemPromptLen bounds the per-key system prompt. The prompt rides
// into every request the key sends, so an unbounded one would both bloat the
// row and inflate every upstream payload; 256 KiB leaves room for the largest
// known prompt asset (the anti-slop ultra level is ~130 KB) while capping a
// pasted accident.
const maxAPIKeySystemPromptLen = 256 * 1024

// validateAPIKeyIPWhitelist accepts "" or a list of IP literals and CIDR
// ranges, in either the JSON-array shape the dashboard sends or the
// comma-separated shape a restore from upstream carries. ParseIPWhitelist is
// the same parser the middleware runs per request, so a value accepted here
// cannot fail there.
func validateAPIKeyIPWhitelist(raw string) error {
	if _, err := models.ParseIPWhitelist(raw); err != nil {
		return fmt.Errorf("ipWhitelist: %w", err)
	}
	return nil
}

// validateAPIKeySystemPrompt accepts any prompt up to the size cap. Unlike the
// other fields the prompt is stored verbatim — leading and trailing
// whitespace can be deliberate prompt content, so it is not trimmed.
func validateAPIKeySystemPrompt(prompt string) error {
	if len(prompt) > maxAPIKeySystemPromptLen {
		return fmt.Errorf("systemPrompt: too long (%d bytes, max %d)", len(prompt), maxAPIKeySystemPromptLen)
	}
	return nil
}

// validateAPIKeyPermissions accepts "" or a JSON object of endpoint
// permissions with known family names only. A typo that parsed to "allow
// nothing" would look like a working key until the client hit the one
// endpoint the operator meant to allow, so unknown names are refused here
// rather than ignored by the middleware.
func validateAPIKeyPermissions(raw string) error {
	if raw == "" {
		return nil
	}
	if !json.Valid([]byte(raw)) {
		return fmt.Errorf("permissions: must be a JSON object")
	}
	if _, err := models.ParseKeyPermissions(raw); err != nil {
		return fmt.Errorf("permissions: %w", err)
	}
	return nil
}

// validateAPIKeyAllowedList accepts "" or a JSON array of names for one
// VansRouter ACL list (allowedProviders / allowedCombos / allowedKinds).
// When kinds is true every entry must name a known service kind, so a typo
// cannot silently lock the key out of the kind the operator meant to allow
// — the same reason validateAPIKeyPermissions refuses unknown families.
// Provider and combo names are free strings: a custom node prefix or a
// combo name cannot be checked against a registry at write time.
func validateAPIKeyAllowedList(field, raw string, kinds bool) error {
	if raw == "" {
		return nil
	}
	list, err := models.ParseAllowedList(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	if kinds {
		for _, name := range list {
			if !models.IsValidKeyServiceKind(name) {
				return fmt.Errorf("%s: unknown service kind %q", field, name)
			}
		}
	}
	return nil
}
