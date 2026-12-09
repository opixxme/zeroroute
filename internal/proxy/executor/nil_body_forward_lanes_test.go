package executor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"9routerx/proxy/internal/providers"
)

// The Forward* lane entrypoints unmarshal the request body and then write into
// the resulting map. Three of them had no nil check in front of those writes:
//
//	ForwardIflow            providers.go — `reqMap["stream"] = true`, gated only
//	                        on req.IsStream, so a `null` body on a streaming
//	                        iflow request panicked before any upstream call.
//	ForwardOpencode         providers.go — `reqMap["stream"]` / `["model"]`,
//	                        inside `if err == nil`, which `null` satisfies.
//	forwardOpencodeGoFree   providers.go — same shape as ForwardOpencode.
//
// ForwardOpencodeGo was checked against the same bodies and does not panic: its
// only unmarshal target is a struct, and `null` leaves a struct at its zero
// value rather than nil.

func newLaneRequest(body string, stream bool) *Request {
	return &Request{
		Ctx:      context.Background(),
		Client:   &http.Client{},
		Config:   &providers.ProviderConfig{BaseURL: "http://127.0.0.1:1"},
		Provider: "iflow",
		Body:     []byte(body),
		IsStream: stream,
	}
}

// TestNilBodyDoesNotPanicForwardIflow asserts the contract, not just the
// absence of a panic: ForwardIflow already returns a parse error when the body
// will not unmarshal, so a `null` body must take that same path.
func TestNilBodyDoesNotPanicForwardIflow(t *testing.T) {
	for _, body := range []string{"null", " null ", "\nnull\n"} {
		for _, stream := range []bool{true, false} {
			t.Run(body, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("ForwardIflow PANIC on %q (stream=%v): %v", body, stream, p)
					}
				}()
				if err := ForwardIflow(httptest.NewRecorder(), newLaneRequest(body, stream)); err == nil {
					t.Fatal("ForwardIflow error = nil, want a parse error")
				}
			})
		}
	}
}

// TestNilBodyDoesNotPanicForwardLanes covers the remaining lane entrypoints.
// These perform upstream I/O, so the asserted property is only "does not panic";
// the shaping logic they share with ForwardIflow is asserted above.
func TestNilBodyDoesNotPanicForwardLanes(t *testing.T) {
	bodies := []string{"null", " null ", "\nnull\n", "{}", "[]", "", `{"model":"m"}`}

	cases := map[string]func(*Request) error{
		"ForwardOpencode":       func(r *Request) error { return ForwardOpencode(httptest.NewRecorder(), r) },
		"ForwardOpencodeGo":     func(r *Request) error { return ForwardOpencodeGo(httptest.NewRecorder(), r) },
		"forwardOpencodeGoFree": func(r *Request) error { return forwardOpencodeGoFree(httptest.NewRecorder(), r, "m") },
	}

	for name, fn := range cases {
		for _, body := range bodies {
			for _, stream := range []bool{true, false} {
				t.Run(name+"/"+body, func(t *testing.T) {
					defer func() {
						if p := recover(); p != nil {
							t.Fatalf("%s PANIC on %q (stream=%v): %v", name, body, stream, p)
						}
					}()
					_ = fn(newLaneRequest(body, stream))
				})
			}
		}
	}
}
