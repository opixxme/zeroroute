---
bump: patch
---

test(chat): pin rotation across 50 and 100 accounts

One full round with stickyLimit 1 serves every account of a 50- and a
100-account pool exactly once, so the selector's O(n) passes and the persisted
stamp do not skip or repeat rows as the pool grows.
