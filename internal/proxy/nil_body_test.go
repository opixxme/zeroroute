package proxy

import (
	"testing"

	"9routerx/proxy/internal/providers"
)

// BedrockRequestBody deletes `model`/`stream` and then pins
// `anthropic_version`. The JSON literal `null` unmarshals into a nil map
// without error, so that write panicked — on the Bedrock lane's request
// goroutine (bedrock.go:91).
func TestNilBodyDoesNotPanicBedrockRequestBody(t *testing.T) {
	cfgs := map[string]*providers.ProviderConfig{
		"nil-cfg": nil,
		"claude":  {Format: "claude"},
		"openai":  {Format: ""},
	}
	for cfgName, cfg := range cfgs {
		for _, body := range []string{"null", " null ", "\nnull\n"} {
			t.Run(cfgName+"/"+body, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("BedrockRequestBody PANIC on %q: %v", body, p)
					}
				}()
				if _, err := BedrockRequestBody([]byte(body), cfg); err == nil {
					t.Fatalf("BedrockRequestBody(%q) error = nil, want a parse error", body)
				}
			})
		}
	}
}
