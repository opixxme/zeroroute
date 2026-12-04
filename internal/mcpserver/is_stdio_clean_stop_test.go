// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// TestIsStdioCleanStop_WrappedCanceled pins Q1: ServeStdio may return a wrapped
// context.Canceled. A bare `err != context.Canceled` missed the wrapped case and
// logged a spurious warning; errors.Is matches it.
func TestIsStdioCleanStop_WrappedCanceled(t *testing.T) {
	wrapped := fmt.Errorf("serve: %w", context.Canceled)
	if !isStdioCleanStop(wrapped) {
		t.Error("wrapped context.Canceled not recognized as a clean stop")
	}
}

func TestIsStdioCleanStop(t *testing.T) {
	if !isStdioCleanStop(nil) {
		t.Error("nil should be a clean stop")
	}
	if !isStdioCleanStop(context.Canceled) {
		t.Error("context.Canceled should be a clean stop")
	}
	if isStdioCleanStop(errors.New("real failure")) {
		t.Error("unrelated error should not be a clean stop")
	}
}
