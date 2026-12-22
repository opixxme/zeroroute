### Fixed

- Manually port 9RouterX `7fd49e7b` (#423): expose `routerx_uptime_seconds`
  and `routerx_build_info` on the first metrics scrape, even before any
  provider traffic is recorded. The version comes from ZeroRoute's existing
  build version; uptime is collected on demand without a background goroutine.
- Preserve existing metric names, private registries, and metrics endpoint
  authentication. Add regression coverage for a fresh registry and the
  authenticated `/api/metrics` response.
- Validation: all tests in `internal/observ` and `internal/handlers` passed
  with outbound test networking blocked; `git diff --check` passed. Tests
  used the temporary workspace with checksum-verified SQLite v1.54.0 because
  the primary module cache contains malformed source. The CGO-disabled CLI
  build exceeded the 180-second local timeout; the full-suite gate remains
  pending from the preceding batch.
