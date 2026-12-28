package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// HandleAntigravity assigns `reqBody["userAgent"]` unconditionally, after only
// checking that the body unmarshals. The JSON literal `null` unmarshals into a
// nil map without error, so that write panicked with
// "assignment to entry in nil map" — on the MITM proxy's request path.
//
// The other four handlers in this package were checked against the same
// adversarial bodies and are safe: their writes sit behind a type assertion or
// a non-empty `model` read, both of which are no-ops on a nil map.
func TestNilBodyDoesNotPanicHandleAntigravity(t *testing.T) {
	for _, body := range []string{"null", " null ", "\nnull\n"} {
		t.Run(body, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("HandleAntigravity PANIC on %q: %v", body, p)
				}
			}()
			r := httptest.NewRequest("POST", "/x", strings.NewReader(body))
			w := httptest.NewRecorder()
			HandleAntigravity(w, r, []byte(body))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("HandleAntigravity(%q) status = %d, want 400", body, w.Code)
			}
		})
	}
}

// TestNilBodyDoesNotPanicMitmHandlers covers all five MITM entrypoints against
// the bodies that reach them, asserting only "does not panic".
func TestNilBodyDoesNotPanicMitmHandlers(t *testing.T) {
	bodies := []string{"null", " null ", "{}", "", "[]", `{"model":"m"}`, `{"metadata":null}`}

	cases := map[string]func([]byte){
		"HandleCopilot":     handleCopilot,
		"HandleKiro":        handleKiro,
		"HandleAntigravity": handleAntigravity,
		"HandleCodex":       handleCodex,
		"HandleCursor":      handleCursor,
	}

	for name, fn := range cases {
		for _, body := range bodies {
			t.Run(name+"/"+body, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("%s PANIC on %q: %v", name, body, p)
					}
				}()
				fn([]byte(body))
			})
		}
	}
}

func handleCopilot(b []byte) {
	HandleCopilot(httptest.NewRecorder(), httptest.NewRequest("POST", "/x", strings.NewReader(string(b))), b)
}
func handleKiro(b []byte) {
	HandleKiro(httptest.NewRecorder(), httptest.NewRequest("POST", "/x", strings.NewReader(string(b))), b)
}
func handleAntigravity(b []byte) {
	HandleAntigravity(httptest.NewRecorder(), httptest.NewRequest("POST", "/x", strings.NewReader(string(b))), b)
}
func handleCodex(b []byte) {
	HandleCodex(httptest.NewRecorder(), httptest.NewRequest("POST", "/x", strings.NewReader(string(b))), b)
}
func handleCursor(b []byte) {
	HandleCursor(httptest.NewRecorder(), httptest.NewRequest("POST", "/x", strings.NewReader(string(b))), b)
}
