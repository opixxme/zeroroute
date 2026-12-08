### Fixed
- Key Management now requests server-filtered and paged API-key inventory. Desktop rows and mobile cards render at most 50 keys; search, filters, sorting, and summary counts retain inventory-wide semantics. Obsolete searches are aborted, and failed page loads expose retry.
- `GET /api/keys?page=...` filters, orders, and limits in SQLite before loading the selected keys for policy enrichment. The no-page response remains the legacy full array. Policy and usage enrichment stay batched for the selected page.
- Cross-page selection and batch operations remain available. Full inventory reads are deferred to explicit Select All and bulk-create duplicate validation instead of Key Management mount.
- Provider routing, credentials, and gateway configuration are unchanged.
- Bulk key policy edits normalize numeric input bindings before patch validation, so valid limits apply and refresh normally.
- Sidebar navigation is grouped into Overview, Providers, Access & Routing, Tools, Security & Logs, and System; each section remains independently collapsible.
