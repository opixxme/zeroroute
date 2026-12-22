### Fixed

- Upgrade `golang.org/x/net` from v0.61.0 to v0.64.0 to address
  GO-2026-7051, reported by CI's govulncheck on HTTP and provider-catalog
  IDNA processing. Update the associated `golang.org/x` requirements selected
  by the module graph and refresh checksums with `go mod tidy`.
- Raise the suggested Go toolchain to go1.27.5, which includes the related
  standard-library networking fixes. Application behavior and branding are
  unchanged.

### Validation

- govulncheck v1.9.0 was retried using Go 1.27.5 but exceeded the local
  timeout; a successful full scan is still required.
- Handler utility, TLS transport, and provider package tests reported passes.
- CGO-disabled CLI builds were attempted for the five targets in
  `CROSS_TARGETS`; the full portability gate remains pending because the local
  command execution timed out.
- `go mod tidy` completed; no further module-file changes were reported by
  the subsequent tidy check.
