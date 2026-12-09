## Fixed
- `injectCodexPromptCacheKey`, `transformCodebuddyBody` and
  `zedClaudeProviderRequest` no longer panic on the JSON body `null`. All three
  unmarshal into a map, write into it, and treated "unmarshalled without error"
  as "the map is usable"; `null` unmarshals successfully and leaves the map nil,
  so the first write raised `assignment to entry in nil map`.
  Affected lanes: codex (cache-key injection, every request with a session id),
  codebuddy (every request), zed Claude.

## Verification
- `TestNilBodyDoesNotPanicUnexportedRewriters` fails on all three helpers
  without the guards (9 panics across `null`, ` null `, `\nnull\n`) and passes
  with them.
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.
