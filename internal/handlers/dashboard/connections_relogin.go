package dashboard

import (
	json "encoding/json/v2"
	"strings"
)

// preserveReloginProxyPool carries only the operator's pool binding across a
// credential replacement. Never restore old tokens, URLs, or failure state.
func preserveReloginProxyPool(existingData, incomingData string, explicitPool bool) string {
	if explicitPool {
		return incomingData
	}
	var previous map[string]any
	if json.Unmarshal([]byte(existingData), &previous) != nil {
		return incomingData
	}
	pool, _ := previous["proxyPoolId"].(string)
	if strings.TrimSpace(pool) == "" {
		return incomingData
	}
	var incoming map[string]any
	if json.Unmarshal([]byte(incomingData), &incoming) != nil || incoming == nil {
		return incomingData
	}
	if _, present := incoming["proxyPoolId"]; present {
		return incomingData
	}
	incoming["proxyPoolId"] = pool
	preserveReloginNestedPool(previous, incoming)
	encoded, err := json.Marshal(incoming)
	if err != nil {
		return incomingData
	}
	return string(encoded)
}

func preserveReloginNestedPool(previous, incoming map[string]any) {
	psd, _ := previous["providerSpecificData"].(map[string]any)
	pool, _ := psd["proxyPoolId"].(string)
	if strings.TrimSpace(pool) != "" {
		mergeMapField(incoming, "providerSpecificData", map[string]any{"proxyPoolId": pool})
	}
}
