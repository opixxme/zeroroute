---
bump: patch
---

fix(providers): cap the process-lifetime capsCache

`capsCache` grew monotonically: every `provider||model` id a request ever
mentions is retained until `InvalidateCapabilitiesCache()` runs on catalog
sync. The sibling `tokenLimitsCache` already carries a size cap
(`tokenLimitsCacheMax = 20000` with a wholesale rebuild at the limit) —
`capsCache` did not.

The same guard is added at all three write sites so the map is bounded at
`capsCacheMax = 20000` entries.
