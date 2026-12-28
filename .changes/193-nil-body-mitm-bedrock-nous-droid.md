## Fixed
- Four more body rewriters no longer panic on the JSON body `null`. Each
  unmarshals into a map, then writes into it, treating "unmarshalled without
  error" as "the map is usable"; `null` unmarshals successfully and leaves the
  map nil, so the first write raised `assignment to entry in nil map`.
  - `BedrockRequestBody` (`internal/proxy/bedrock.go`) — pins
    `anthropic_version` on the Bedrock lane's request goroutine.
  - `ApplyNousAttribution` (`internal/providers/nous.go`) — assigns `tags` on
    every Nous-attributed chat request (`handlers/chat/forward.go:87`).
  - `HandleAntigravity` (`internal/mitm/handlers/antigravity.go`) — assigns
    `userAgent` unconditionally after the unmarshal check.
  - `droidRenumber` (`internal/clientconfig/droid.go`) — renumbers `index` into
    each client-config array entry; a `null` entry has nothing to renumber.

## Verification
- `TestNilBodyDoesNotPanicBedrockRequestBody`, `TestNilBodyDoesNotPanicApplyNousAttribution`,
  `TestNilBodyDoesNotPanicHandleAntigravity`, `TestNilBodyDoesNotPanicMitmHandlers`
  and `TestNilEntryDoesNotPanicRenumber` — 17 panics across the four packages
  without the guards, zero with them.
- The other four MITM handlers (`HandleCopilot`, `HandleKiro`, `HandleCodex`,
  `HandleCursor`) were checked against the same adversarial bodies and are safe:
  their writes sit behind a type assertion or a non-empty `model` read, both
  no-ops on a nil map. They are now covered by `TestNilBodyDoesNotPanicMitmHandlers`.
- `go vet` and `go test` pass for `internal/clientconfig`, `internal/proxy`,
  `internal/providers` and `internal/mitm/handlers`.
