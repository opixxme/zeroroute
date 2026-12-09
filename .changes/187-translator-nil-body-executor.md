## Fixed
- `ensureMessagesFor` (behind `EnsureClaudeMessages` / `EnsureClaudeMessagesFor`)
  no longer panics on the JSON body `null`. Unmarshalling `null` into a map
  succeeds and leaves it nil, so the first assignment raised
  `assignment to entry in nil map` — a remote 500 on the request goroutine of
  every Claude-shaped lane (minimax-code, opencode-zen, poe, zed, ghe-copilot,
  command-code, and the chat handler's fallback path).

## Verification
- `TestNilBodyDoesNotPanic` in `internal/proxy/executor/fuzz_body_shapers_test.go`
  fails on both entrypoints without the nil check and passes with it.
- `FuzzExportedBodyShapers` drives 11 exported body shapers in this package with
  arbitrary bytes (435k executions over 3m, no further panic).
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.
