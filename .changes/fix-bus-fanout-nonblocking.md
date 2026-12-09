---
bump: patch
---

fix(executor): never block the opencode server bus on a slow subscriber

`opencodeServerBus.fanout` retried a *blocking* channel send while holding
`b.mu`. If a subscriber's 256-slot buffer filled and its pump was parked, the
send wedged forever under the bus mutex, stalling every other subscriber's
fanout and every `Subscribe`/`close`/`finish`. It also silently discarded an
unrelated queued event to make room.

Fanout now drops the oldest queued event (counting the drop in an atomic
counter) and gives up if the buffer is still full, so a slow dashboard reader
degrades to lost events instead of a bus-wide stall.
