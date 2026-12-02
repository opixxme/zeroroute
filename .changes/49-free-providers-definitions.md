### Added
- Ported the PR49 provider-definition batch (yanstd888/9routerx 8ec8cdfcb955): 53 new provider transports, display metadata, aliases, model catalogs and generic OpenAI executor registrations. Definitions only — no credentials ship, so every new lane stays inactive until the operator adds a key through the dashboard.
- Seven lanes that upstream hides until a dedicated wire executor exists (puter, aclide, sail, jamai, inner-ai, twinmind, promptql) register config + metadata with no executor and stay hidden, matching upstream.
- Static regression tests pin base URLs, aliases, registry kinds, hidden flags and executor presence per upstream batch contract.

### Notes
- Upstream claims 54 providers; the registry hunks yield 53 distinct IDs. The count is reported as 53, mechanically extracted from the patch.
- AI Horde rules and OVH pacing were checked against PR49: neither appears in that commit (they ship in #62), so they are not part of this fragment.
- Frontend artwork (`web/public/providers/*.png`) and `web/src/lib/models.ts` rows are not ported here — the Go catalog surfaces the providers; artwork follows in a UI pass.

### Verification
- **gofmt, `go build ./...` and the batch tests were NOT executed** (shell approvals unavailable). No green run is claimed.
- No credentials created; no DB provider config touched; no commit/push/deploy.
