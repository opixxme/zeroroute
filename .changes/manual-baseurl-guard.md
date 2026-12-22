### Fixed

- Validate connection `baseUrl` values before create/update persistence. Cloud
  metadata targets are always rejected; private and loopback targets are
  rejected for remote callers while local dashboard callers retain support for
  self-hosted endpoints. Legacy opaque connection data remains unchanged.
- Manually adapted from `yanstd888/9routerx@1d154d41` using ZeroRoute's existing
  `nodeRequestIsLocal` locality guard, without changing ZeroRoute naming or
  provider identity.

### Validation

- Focused dashboard connection tests passed, including create/update rejection
  and the existing connection create/update coverage.
- `internal/handlerutil` tests passed.
