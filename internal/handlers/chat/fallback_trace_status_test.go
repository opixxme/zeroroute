// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

// TestChatTraceStatus_WrappedUpstreamError pins Q1: fwdErr wrapped around an
// *upstreamError must still surface the provider's status on the trace. A bare
// type assertion missed the wrapped case and recorded the generic "error".
func TestChatTraceStatus_WrappedUpstreamError(t *testing.T) {
	ue := &upstreamError{StatusCode: http.StatusTooManyRequests}
	wrapped := fmt.Errorf("forward: %w", ue)
	if got := chatTraceStatus(context.Background(), wrapped, false); got != strconv.Itoa(http.StatusTooManyRequests) {
		t.Errorf("wrapped upstreamError status = %q, want %d", got, http.StatusTooManyRequests)
	}
}

func TestChatTraceStatus_DirectUpstreamError(t *testing.T) {
	ue := &upstreamError{StatusCode: http.StatusBadGateway}
	if got := chatTraceStatus(context.Background(), ue, false); got != strconv.Itoa(http.StatusBadGateway) {
		t.Errorf("direct upstreamError status = %q, want %d", got, http.StatusBadGateway)
	}
}

func TestChatTraceStatus_CompletedIsOK(t *testing.T) {
	if got := chatTraceStatus(context.Background(), nil, true); got != strconv.Itoa(http.StatusOK) {
		t.Errorf("completed status = %q, want %d", got, http.StatusOK)
	}
}

func TestChatTraceStatus_UnknownErrorIsGeneric(t *testing.T) {
	if got := chatTraceStatus(context.Background(), fmt.Errorf("boom"), false); got != "error" {
		t.Errorf("unknown error status = %q, want \"error\"", got)
	}
}

// TestChatTraceStatus_ZeroStatusFallsThrough guards against recording "0": an
// upstreamError with no status must fall back to the generic token.
func TestChatTraceStatus_ZeroStatusFallsThrough(t *testing.T) {
	ue := &upstreamError{StatusCode: 0}
	if got := chatTraceStatus(context.Background(), ue, false); got != "error" {
		t.Errorf("zero-status upstreamError = %q, want \"error\"", got)
	}
}
