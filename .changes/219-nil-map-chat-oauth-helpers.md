## Fixed
- Four more nil-map writes no longer panic on the JSON body `null`. Each unmarshals
  into a map, writes into it, and treated "unmarshalled without error" as "the map is
  usable"; `null` unmarshals successfully and leaves the map nil, so the first write
  raised `assignment to entry in nil map`.
  - `rewriteBodyModel` (`internal/handlers/chat/budget_downgrade.go`) — swaps the model
    on the budget-downgrade path.
  - `applyClaudeCloaking` (`internal/handlers/chat/claude_cloaking.go`) — injects the
    billing header + metadata (six writes).
  - `appendUserTurn` (`internal/handlers/chat/combo_fusion.go`) — appends a user turn
    for combo fusion.
  - `updateConnectionFreebuffModel` (`internal/handlers/oauth/freebuff_session.go`) — a
    `providerConnections.data` column holding `null` panicked on the `freebuffModel`
    write; the existing unmarshal-error fallback (`dataMap = make(...)`) is extended to
    the `null` case, where unmarshal succeeds but leaves the map nil.

## Verification
- `TestNilBodyDoesNotPanicChatHelpers` (chat) and
  `TestNilDataDoesNotPanicUpdateConnectionFreebuffModel` (oauth) — 10 panics across the
  four helpers without the guards (9 chat + 1 oauth), zero with them. Both assert the
  contract (body returned untouched / no panic), not just absence of a panic. Stash-proved:
  `git stash` the four files -> both tests fail with `assignment to entry in nil map`;
  `git stash pop` -> both pass.
- `go vet` + `go test` pass for `internal/handlers/chat` and `internal/handlers/oauth`.
- Two further scanner candidates were investigated and confirmed NOT bugs (no guard
  added, to avoid dead branches): `headroom.Compress` — the `reqMap["messages"]=` write
  sits past the nil-reqMap early return and `compressNativeToolOutputs` only reads; and
  `executor.ProcessCommandcodeEvent` — `chunk` always comes from `BuildCommandcodeChunk`,
  which returns a JSON object or `""`, and `""` unmarshals with an error, so `parsed` is
  never nil at the write.
