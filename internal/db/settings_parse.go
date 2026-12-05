// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	json "encoding/json/v2"
	"zrouterx/proxy/internal/handlerutil"
)

// parseSettings parses the settings row. The bool is false when the blob is
// not readable.
//
// The row is one JSON blob with one section per feature, so the work is split
// into one function per section: a single function with sixty conditionals
// hides the field a section forgot to read.
func parseSettings(rawData string) (*SettingsData, bool) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(rawData), &raw); err != nil {
		return nil, false
	}

	s := DefaultSettings()
	applyRTKSettings(s, raw)
	applyPromptSettings(s, raw)
	applyLoopGuardHintSettings(s, raw)
	applyAntigravitySonnetZeroAutoDisableSettings(s, raw)
	applyOpenCodeEgressSettings(s, raw)
	applyTokenSaverExclusions(s, raw)
	applyHeadroomSettings(s, raw)
	applyCacheSettings(s, raw)
	applyObservabilitySettings(s, raw)
	applyFallbackSettings(s, raw)
	applyComboStrategies(s, raw)
	applyProviderStrategies(s, raw)
	applyProviderThinking(s, raw)
	applyCapacityAdapters(s, raw)
	applyProviderOverrides(s, raw)
	applySeatAttemptBudget(s, raw)
	applyDispatchGuardSettings(s, raw)
	applyWebExecSettings(s, raw)
	applyHiddenModelsSettings(s, raw)
	return s, true
}

// applyHiddenModelsSettings reads the FASE 10.3 global model hide list. The
// value is carried verbatim (the chat filter parses the JSON array itself, so
// one malformed write hides nothing rather than failing the read); absent or
// wrongly typed means "" — hide nothing.
func applyHiddenModelsSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["hiddenModels"].(string); ok {
		s.HiddenModels = v
	}
}

// applyWebExecSettings reads the FASE 10.0 web-executor session-pool switches.
// Absent or wrongly typed means the default: the executors are grey-zone ToS
// surface and ship OFF, so a hand-edited settings blob must never widen them
// by accident. The rate ceiling only takes a positive value; the default (20)
// covers everything else.
func applyWebExecSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["webExecDeepSeekEnabled"].(bool); ok {
		s.WebExecDeepSeekEnabled = v
	}
	if v, ok := raw["webExecGeminiEnabled"].(bool); ok {
		s.WebExecGeminiEnabled = v
	}
	if v, ok := raw["webExecChatGPTEnabled"].(bool); ok {
		s.WebExecChatGPTEnabled = v
	}
	if v, ok := raw["webExecMuseEnabled"].(bool); ok {
		s.WebExecMuseEnabled = v
	}
	if v, ok := raw["webExecMaxReqPerMin"].(float64); ok && v > 0 {
		s.WebExecMaxReqPerMin = int(v)
	}
}

// applyDispatchGuardSettings reads the SSRF dispatch-guard opt-in. Absent or
// wrongly typed means the default (false): a hand-edited settings blob must
// never widen the dispatch guard by accident.
func applyDispatchGuardSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["allowPrivateProviderURLs"].(bool); ok {
		s.AllowPrivateProviderURLs = v
	}
}

func applySeatAttemptBudget(s *SettingsData, raw map[string]any) {
	if sab, ok := raw["seatAttemptBudgetMs"].(float64); ok && sab >= 0 {
		s.SeatAttemptBudgetMs = int(sab)
	}
}

func applyRTKSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["rtkEnabled"].(bool); ok {
		s.RTKEnabled = v
	}
	if v := handlerutil.GetString(raw, "rtkMode"); v != "" {
		s.RTKMode = v
	}
	if v := handlerutil.GetString(raw, "rtkIntensity"); v != "" {
		s.RTKIntensity = v
	}
	if v, ok := raw["rtkMaxLines"].(float64); ok && v > 0 {
		s.RTKMaxLines = int(v)
	}
	if v, ok := raw["rtkMaxChars"].(float64); ok && v > 0 {
		s.RTKMaxChars = int(v)
	}
	if v, ok := raw["rtkDeduplicate"].(bool); ok {
		s.RTKDeduplicate = v
	}
	if cats, ok := raw["rtkCategories"].(map[string]any); ok {
		s.RTKCategories = make(map[string]bool, len(cats))
		for k, cv := range cats {
			if b, ok := cv.(bool); ok {
				s.RTKCategories[k] = b
			}
		}
	}
	if filts, ok := raw["rtkFilters"].(map[string]any); ok {
		s.RTKFilters = make(map[string]bool, len(filts))
		for k, fv := range filts {
			if b, ok := fv.(bool); ok {
				s.RTKFilters[k] = b
			}
		}
	}
	if v := handlerutil.GetString(raw, "rtkRawRetention"); v != "" {
		s.RTKRawRetention = v
	}
}

// applyTokenSaverExclusions reads the per-provider prompt-injection exclusion
// list. Trial/free providers reject prompt-inflated bodies (Verboo:
// free_tokens_request_too_large), so their names are listed here and every
// injection and RTK compression skips them. Absent means empty (exclude
// nothing); non-array values are ignored so a hand-edited blob cannot widen
// the list by accident.
func applyTokenSaverExclusions(s *SettingsData, raw map[string]any) {
	items, ok := raw["tokenSaverProviderExclusions"].([]any)
	if !ok {
		return
	}
	list := make([]string, 0, len(items))
	for _, item := range items {
		if name, ok := item.(string); ok && name != "" {
			list = append(list, name)
		}
	}
	s.TokenSaverProviderExclusions = list
}

func applyPromptSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["cavemanEnabled"].(bool); ok {
		s.CavemanEnabled = v
	}
	if v := handlerutil.GetString(raw, "cavemanMode"); v != "" {
		s.CavemanMode = v
	}
	if lvl := handlerutil.GetString(raw, "cavemanLevel"); lvl != "" {
		s.CavemanLevel = lvl
	}
	if v, ok := raw["cavemanAutoClarity"].(bool); ok {
		s.CavemanAutoClarity = v
	}
	if v := handlerutil.GetString(raw, "cavemanLanguage"); v != "" {
		s.CavemanLanguage = v
	}
	if v, ok := raw["cavemanInputMode"].(bool); ok {
		s.CavemanInputMode = v
	}
	if v := handlerutil.GetString(raw, "cavemanPreserveKeywords"); v != "" {
		s.CavemanPreserveKeywords = v
	}
	if v, ok := raw["ponytailEnabled"].(bool); ok {
		s.PonytailEnabled = v
	}
	if lvl := handlerutil.GetString(raw, "ponytailLevel"); lvl != "" {
		s.PonytailLevel = lvl
	}
	if v, ok := raw["adhdEnabled"].(bool); ok {
		s.ADHDEnabled = v
	}
	if lvl := handlerutil.GetString(raw, "adhdLevel"); lvl != "" {
		s.ADHDLevel = lvl
	}
	if lvl := handlerutil.GetString(raw, "antislopLevel"); lvl != "" {
		s.AntislopLevel = lvl
	}
	if v, ok := raw["systemPromptEnabled"].(bool); ok {
		s.SystemPromptEnabled = v
	}
	if v := handlerutil.GetString(raw, "systemPromptPrefix"); v != "" {
		s.SystemPromptPrefix = v
	}
	if v := handlerutil.GetString(raw, "systemPromptSuffix"); v != "" {
		s.SystemPromptSuffix = v
	}
	// Custom prompt (port of VansRouter's TokenSaver custom prompt): the
	// operator's own instruction, independent of Caveman/Ponytail. The text
	// is only read when non-empty — an empty write leaves the stored text
	// alone, and the toggle decides whether it is injected at all.
	if v, ok := raw["customPromptEnabled"].(bool); ok {
		s.CustomPromptEnabled = v
	}
	if v := handlerutil.GetString(raw, "customPrompt"); v != "" {
		s.CustomPrompt = v
	}
}

// applyLoopGuardHintSettings reads the request-side loop-guard hint switch.
// Absent or wrongly typed means off: a hand-edited settings blob must never
// arm a new injection by accident.
func applyLoopGuardHintSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["loopGuardHintEnabled"].(bool); ok {
		s.LoopGuardHintEnabled = v
	}
}

// applyOpenCodeEgressSettings reads the OpenCode egress lane. Only the exact
// "warp" value arms the WARP container; "none", "" and anything else parse
// back to "none", so a hand-edited settings blob must never arm a new egress
// by accident.
func applyOpenCodeEgressSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["opencodeEgressMode"].(string); ok && v == "warp" {
		s.OpenCodeEgressMode = "warp"
		return
	}
	s.OpenCodeEgressMode = "none"
}

// applyAntigravitySonnetZeroAutoDisableSettings reads the Sonnet 4.6
// auto-disable switch. Absent or wrongly typed means off: a hand-edited
// settings blob must never auto-disable an account on its own.
func applyAntigravitySonnetZeroAutoDisableSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["antigravitySonnetZeroAutoDisable"].(bool); ok {
		s.AntigravitySonnetZeroAutoDisable = v
	}
}

func applyHeadroomSettings(s *SettingsData, raw map[string]any) {
	if v := handlerutil.GetString(raw, "headroomUrl"); v != "" {
		s.HeadroomUrl = v
	}
	if v, ok := raw["headroomEnabled"].(bool); ok {
		s.HeadroomEnabled = v
	}
	if v, ok := raw["headroomCodeAware"].(bool); ok {
		s.HeadroomCodeAware = v
	}
	if v, ok := raw["headroomKompress"].(bool); ok {
		s.HeadroomKompress = v
	}
	if v, ok := raw["headroomTimeoutMs"].(float64); ok && v > 0 {
		s.HeadroomTimeoutMs = int(v)
	}
}

func applyCacheSettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["semanticCacheEnabled"].(bool); ok {
		s.SemanticCacheEnabled = v
	}
	if v, ok := raw["semanticCacheTTL"].(float64); ok && v > 0 {
		s.SemanticCacheTTL = int(v)
	}
	if v, ok := raw["semanticCacheMaxEntries"].(float64); ok && v > 0 {
		s.SemanticCacheMaxEntries = int(v)
	}
	if v, ok := raw["autoUpdate"].(bool); ok {
		s.AutoUpdate = v
	}
	// Absent means the default (ON): an install that has never written the key
	// still checks for releases. Only an explicit false turns the check off.
	if v, ok := raw["updateCheckEnabled"].(bool); ok {
		s.UpdateCheckEnabled = v
	}
}

func applyObservabilitySettings(s *SettingsData, raw map[string]any) {
	if v, ok := raw["enableObservability"].(bool); ok {
		s.EnableObservability = v
	}
	if v := handlerutil.GetString(raw, "observabilityMode"); v != "" {
		s.ObservabilityMode = v
	}
	if v := settingsInt(raw["retentionDays"]); v >= 0 && raw["retentionDays"] != nil {
		s.RetentionDays = v
	}
	if v := settingsInt(raw["maxRequestRecords"]); v > 0 {
		s.MaxRequestRecords = v
	}
	// The ledger window. Explicit 0 means "keep forever" and is the default, so
	// the value is only taken when the key is actually present — a missing key
	// must not read as an instruction to prune at zero days.
	if _, present := raw["usageHistoryRetentionDays"]; present {
		s.UsageHistoryRetentionDays = settingsInt(raw["usageHistoryRetentionDays"])
	}
}

func applyFallbackSettings(s *SettingsData, raw map[string]any) {
	if fs := handlerutil.GetString(raw, "fallbackStrategy"); fs != "" {
		s.FallbackStrategy = fs
	}
	if v, ok := raw["stickyRoundRobinLimit"].(float64); ok && v > 0 {
		s.StickyRoundRobinLimit = int(v)
	}
	if v, ok := raw["forceFallback"].(bool); ok {
		s.ForceFallback = v
	}
	if cs := handlerutil.GetString(raw, "comboStrategy"); cs != "" {
		s.ComboStrategy = cs
	}
	if v, ok := raw["comboStickyRoundRobinLimit"].(float64); ok && v > 0 {
		s.ComboStickyRoundRobinLimit = int(v)
	}
}
