## Fixed
- Five more nil-map writes, in two places the request-validation gate does not
  cover. In both, `json.Unmarshal` of the JSON literal `null` succeeds and
  leaves the map nil, so the first write raised
  `assignment to entry in nil map`.

### Persistence side — the input is a stored column, not a validated request
- `ListProxyPools` (`internal/db/proxyPools.go`) — a `proxyPools.data` row
  holding `null` panicked while building the response, on
  `GET /api/proxy-pools` (`handlers/dashboard/proxypools.go:92`). The
  unmarshal-error path already falls back to an empty map; a `null` column now
  takes that same path.
- `ResetConnectionHealthState` (`internal/db/accounts.go`) — a
  `providerConnections.data` row holding `null` panicked on the first reset
  write. It now returns an unreadable-blob error, matching what it already
  returns when the column will not parse.

### Lane entrypoints
- `ForwardIflow` (`internal/proxy/executor/providers.go`) — `reqMap["stream"]`
  was gated only on `req.IsStream`, with no nil check, so a `null` body on a
  streaming iflow request panicked before any upstream call.
- `ForwardOpencode` and `forwardOpencodeGoFree` — the `stream` / `model`
  rewrites sat inside `if err == nil`, which `null` satisfies. A body that
  cannot be shaped is now forwarded untouched, as the error path already did.

`ForwardOpencodeGo` was checked against the same bodies and does not panic: its
only unmarshal target is a struct, and `null` leaves a struct at its zero value
rather than nil.

## Verification
- `TestNilJSONColumnDoesNotPanic` and `TestNilBodyDoesNotPanicForwardIflow` /
  `TestNilBodyDoesNotPanicForwardLanes` — 17 panics across the two packages
  without the guards, zero with them.
- The tests assert the contract, not just the absence of a panic:
  `ForwardIflow` must return a parse error, `ResetConnectionHealthState` must
  return an unreadable-blob error, and `ListProxyPools` must still list the row.
- `ClearConnectionModelLocks` and `rewriteCustomModelValue` were swept over the
  same column values and are safe — the first only ranges over the map and the
  second returns before its write when the alias does not match. Both are now
  covered so a future write inside them is caught.
- `go vet` and `go test` pass for `internal/db` and `internal/proxy/executor`.
