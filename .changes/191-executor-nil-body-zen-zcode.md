## Fixed
- `normalizeZenResponsesBody`, `withJSONFields` and `zcodeShapePlanBody` no
  longer panic on the JSON body `null`. All three unmarshal into a map, write
  into it, and treated "unmarshalled without error" as "the map is usable";
  `null` unmarshals successfully and leaves the map nil, so the first write
  raised `assignment to entry in nil map`.
  Affected lanes: opencode-zen, kimi, muse (`normalizeZenResponsesBody`);
  poe, commandcode-goat, kimi, opencode-zen (`withJSONFields`); zcode
  start-plan (`zcodeShapePlanBody`).

## Verification
- `TestNilBodyDoesNotPanicZenAndZcode` fails on all three helpers without the
  guard and passes with it.
- `go test ./internal/proxy/executor/` and `go vet ./internal/proxy/executor/` pass.
