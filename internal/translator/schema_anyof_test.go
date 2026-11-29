// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package translator

import (
	"encoding/json/jsontext"
	"strings"
	"testing"
)

// Reproduces the Gemini 400 "Unknown name const": a nullable property
// declared as anyOf with a const branch. Flattening re-injects const.
func TestCleanParametersSchema_anyOfConst(t *testing.T) {
	schema := jsontext.Value(`{
		"type": "object",
		"properties": {
			"value": {"anyOf": [{"type": "string", "const": "A"}, {"type": "null"}]}
		}
	}`)
	out := CleanParametersSchema(schema)
	if strings.Contains(string(out), "const") {
		t.Fatalf("const survived anyOf flatten:\n%s", string(out))
	}
}

func TestCleanParametersSchema_oneOfConst(t *testing.T) {
	schema := jsontext.Value(`{
		"type": "object",
		"properties": {
			"value": {"oneOf": [{"type": "string", "const": "X"}, {"type": "null"}]}
		}
	}`)
	out := CleanParametersSchema(schema)
	if strings.Contains(string(out), "const") {
		t.Fatalf("const survived oneOf flatten:\n%s", string(out))
	}
}
