### Fixed

- Manually port ZRouterX `8743a406` (9RouterX `c1b5f855`): preserve the
  stored proxy-pool binding when name overwrite or duplicate-account replacement
  refreshes credentials without mentioning `proxyPoolId`. Explicit binding
  choices and the existing PUT unbind behavior remain supported.
- Keep the preservation logic in a focused helper; only pool fields are carried
  forward, leaving credentials and failure state to the existing replacement flow.
- Validation: connection create/update regression tests passed, including six
  re-login binding cases and the base-URL guards. Tests used a temporary workspace
  pointing to a fresh checksum-verified copy of SQLite v1.54.0 because the local
  module cache contains malformed source. Full-suite and CLI-build attempts
  exceeded the 180-second local timeout; those gates remain pending.
