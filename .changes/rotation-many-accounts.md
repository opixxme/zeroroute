---
bump: patch
---

perf(chat): index the rotation stamp, and pin rotation across 50 and 100 accounts

- providerConnections.lastUsedAt now has an index (deferred past the additive
  column pass, like the other Go-only columns): every stamped request reads
  MAX(lastUsedAt) over the table, which was a full scan. A legacy database
  gains the column and the index in one boot, pinned by
  TestLastUsedIndexFollowsTheAdditivePass (which also asserts the MAX read
  uses the index).
- One full round with stickyLimit 1 serves every account of a 50- and a
  100-account pool exactly once, so the selector's O(n) passes and the
  persisted stamp do not skip or repeat rows as the pool grows.
