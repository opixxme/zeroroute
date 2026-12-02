package media

import (
	"net/http/httptest"
	"testing"
)

func TestProbeBudgetRetry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"trial context", 422, `{"error":{"message":"This request is too large for the remaining trial balance or model context. Reduce the conversation context or upgrade your plan."}}`, 2},
		{"quota", 503, `{"error":{"message":"Free inference is paused until a request is settled"}}`, 1},
		{"validation", 422, `{"error":{"message":"invalid model"}}`, 1},
		{"auth", 401, `{"error":{"message":"unauthorized"}}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			res := runBudgetProbe("", func(tokens int) *httptest.ResponseRecorder {
				calls++
				r := httptest.NewRecorder()
				if calls == 1 {
					if tokens != 1024 {
						t.Error("reasoning budget changed")
					}
					r.WriteHeader(tc.status)
					r.WriteString(tc.body)
				} else {
					if tokens != 16 {
						t.Error("fallback not bounded")
					}
					r.WriteHeader(200)
					r.WriteString(`{"choices":[{"message":{"content":"OK"}}]}`)
				}
				return r
			})
			if calls != tc.want {
				t.Fatalf("calls=%d want %d", calls, tc.want)
			}
			if tc.want == 2 && res.Code != 200 {
				t.Error("retry result lost")
			}
		})
	}
}
func TestProbeBudgetRetryMediaExcluded(t *testing.T) {
	n := 0
	runBudgetProbe("image", func(int) *httptest.ResponseRecorder {
		n++
		r := httptest.NewRecorder()
		r.WriteHeader(422)
		r.WriteString(`{"error":{"message":"remaining trial balance or model context"}}`)
		return r
	})
	if n != 1 {
		t.Fatal("media probe retried")
	}
}
