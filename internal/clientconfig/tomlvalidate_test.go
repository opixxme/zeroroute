// ZRouterX — maintained by https://github.com/opixxme/zeroroute
package clientconfig

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
)

// Patch must validate the whole input, not just the value being edited. These
// cases cover the namespace and scalar semantics that the syntax parser alone
// does not enforce, including scopes that must remain independent.
func TestPatchTOMLInputSemantics(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"duplicate decoded key", "a = 1\n\"\\u0061\" = 2\n", true},
		{"duplicate decoded table", "[a]\nx = 1\n[\"\\u0061\"]\ny = 2\n", true},
		{"scalar as table", "a = 1\n[a.b]\nx = 2\n", true},
		{"table as scalar", "a.b = 1\na = 2\n", true},
		{"duplicate dotted leaf", "a.b = 1\na.b = 2\n", true},
		{"dotted table cannot be declared", "a.b = 1\n[a]\nc = 2\n", true},
		{"dotted child cannot be declared", "[a]\nb.c = 1\n[a.b]\nd = 2\n", true},
		{"dotted table freezes on header change", "a.b.c = 1\n[a.d]\nx = 1\n[a.b]\ny = 2\n", true},
		{"dotted key cannot extend explicit table", "[a.b]\nx = 1\n[a]\nb.y = 2\n", true},
		{"array table as regular table", "[[a]]\nx = 1\n[a]\ny = 2\n", true},
		{"regular table as array table", "[a]\nx = 1\n[[a]]\ny = 2\n", true},
		{"static array as array table", "a = []\n[[a]]\nx = 1\n", true},
		{"inline table as regular table", "a = { b = 1 }\n[a]\nc = 2\n", true},
		{"inline table cannot be extended", "a = { b = 1 }\na.c = 2\n", true},
		{"inline duplicate key", "a = { b = 1, b = 2 }\n", true},
		{"inline duplicate decoded key", "a = { b = 1, \"\\u0062\" = 2 }\n", true},
		{"inline dotted collision", "a = { b.c = 1, b = 2 }\n", true},
		{"inline nested table is sealed", "a = { b = { c = 1 }, b.d = 2 }\n", true},
		{"duplicate inside array inline table", "a = [ { b = 1, b = 2 } ]\n", true},
		{"duplicate inside nested array", "a = [[ { b = 1, b = 2 } ]]\n", true},
		{"duplicate in one array element", "[[a]]\nx = 1\nx = 2\n", true},
		{"duplicate array element subtable", "[[a]]\n[a.b]\nx = 1\n[a.b]\ny = 2\n", true},
		{"integer overflow", "a = 9223372036854775808\n", true},
		{"integer malformed underscore", "a = 1__2\n", true},
		{"integer leading zero", "a = 01\n", true},
		{"float overflow", "a = 1e999\n", true},
		{"float malformed underscore", "a = 1_.0\n", true},
		{"impossible date", "a = 2025-02-29\n", true},
		{"impossible time", "a = 24:00:00\n", true},
		{"impossible datetime", "a = 2024-02-30T12:00:00Z\n", true},
		{"invalid offset", "a = 2024-01-01T12:00:00+24:00\n", true},
		{"invalid scalar in nested inline table", "a = { b = [ { c = 2025-02-29 } ] }\n", true},
		{"invalid scalar in nested array", "a = [[1, 9223372036854775808]]\n", true},
		{"malformed string escape", "a = \"\\q\"\n", true},
		{"malformed boolean", "a = truex\n", true},
		{"malformed multiline string", "a = \"\"\"unterminated\n", true},
		{"invalid UTF8", "a = \"\xff\"\n", true},
		{"implicit parent can be declared", "[a.b]\nx = 1\n[a]\ny = 2\n", false},
		{"implicit ancestor remains declarable", "[a.b.c]\nx = 1\n[a]\nb.d = 2\n[a.b]\ne = 3\n", false},
		{"dotted siblings share current scope", "a.b.c = 1\na.b.d = 2\n", false},
		{"quoted dot is a separate namespace", "\"a.b\" = 1\na.b = 2\n", false},
		{"empty quoted key", "\"\" = 1\n[a]\n\"\" = 2\n", false},
		{"array elements reuse keys", "[[a]]\nx = 1\n[[a]]\nx = 2\n", false},
		{"array elements reuse dotted tables", "[[a]]\nb.c = 1\n[[a]]\nb.c = 2\n", false},
		{"array elements reuse subtables", "[[a]]\n[a.b]\nx = 1\n[[a]]\n[a.b]\nx = 2\n", false},
		{"nested arrays use latest parent", "[[a]]\n[[a.b]]\nx = 1\n[[a.b]]\nx = 2\n[[a]]\n[[a.b]]\nx = 3\n", false},
		{"inline array entries have independent scopes", "a = [{ b = 1 }, { b = 2 }, [{ b = 3 }]]\n", false},
		{"inline dotted siblings", "a = { b.c = 1, b.d = 2 }\n", false},
		{"integer forms", "a = [9223372036854775807, -9223372036854775808, 0xFF, 0o77, 0b10, 1_000]\n", false},
		{"float forms", "a = [1.25, 1e3, +inf, -inf, nan, +nan, -nan]\n", false},
		{"date and time forms", "a = [2024-02-29, 12:34:56.123456789123, 2024-02-29T12:34:56, 2024-02-29 12:34:56Z, 2024-02-29t12:34:56+05:30]\n", false},
		{"untouched multiline strings", "a = \"\"\"first\nsecond\"\"\"\nb = '''literal\ntext'''\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := []byte("target = \"old\" # retain\n" + tt.body)
			var decoded any
			if err := toml.Unmarshal(src, &decoded); (err != nil) != tt.wantErr {
				t.Fatalf("strict parser error = %v, wantErr %v; invalid fixture", err, tt.wantErr)
			}
			edit := Edit{KeyPath: []string{"target"}, Value: "new"}
			out, err := Patch(src, FormatTOML, []Edit{edit})
			if tt.wantErr {
				if !errors.Is(err, ErrParseFailure) || out != nil {
					t.Fatalf("Patch() = %q, %v; want nil, ErrParseFailure", out, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Patch() error = %v", err)
			}
			want := strings.Replace(string(src), `target = "old"`, `target = "new"`, 1)
			if string(out) != want {
				t.Fatalf("Patch() = %q, want %q", out, want)
			}
			again, err := Patch(out, FormatTOML, []Edit{edit})
			if !errors.Is(err, ErrAlreadyPatched) || !bytes.Equal(again, out) {
				t.Fatalf("re-patch = %q, %v; want unchanged bytes, ErrAlreadyPatched", again, err)
			}
		})
	}
}
