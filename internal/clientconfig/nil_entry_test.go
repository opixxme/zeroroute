package clientconfig

import (
	"encoding/json"
	"testing"
)

// droidRenumber decodes each array entry into a map to replace its `index`.
// The JSON literal `null` decodes into a nil map without error, so the
// `m["index"] = idx` write below panicked. Client config entries are built
// from upstream-supplied JSON, so this is a remote 500 on the config path.
func TestNilEntryDoesNotPanicRenumber(t *testing.T) {
	for _, raw := range []string{"null", " null ", "\nnull\n"} {
		t.Run(raw, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("droidRenumber PANIC on entry %q: %v", raw, p)
				}
			}()
			got := droidRenumber(json.RawMessage(raw), []json.RawMessage{json.RawMessage(raw)})
			if got == "" {
				t.Fatalf("droidRenumber(%q) = empty, want the entry preserved", raw)
			}
		})
	}
}
