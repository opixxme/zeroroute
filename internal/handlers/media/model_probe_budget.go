package media

import (
	"net/http"
	"net/http/httptest"
	"strings"
)

// Retry only an explicit pre-inference budget/context rejection, never quota or auth failures.
func runBudgetProbe(kind string, send func(int) *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	rec := send(probeMaxTokens)
	if kind != "" || (rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest) {
		return rec
	}
	message := strings.ToLower(probeErrorText(rec.Body.Bytes(), parseProbeBody(rec.Body.Bytes())))
	if strings.Contains(message, "remaining trial balance or model context") || strings.Contains(message, "context_length_exceeded") {
		return send(16)
	}
	return rec
}
