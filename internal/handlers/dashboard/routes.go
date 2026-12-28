// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/freeresilience"
	"zrouterx/proxy/internal/handlers/shared"
	"zrouterx/proxy/internal/middleware"
	"zrouterx/proxy/internal/modelhealth"
	"zrouterx/proxy/internal/observ"
	"zrouterx/proxy/internal/resilience"
	"zrouterx/proxy/internal/semanticcache"
	"zrouterx/proxy/internal/webexec"
)

// Default probe URLs for proxy pool health checks.
const (
	DefaultPrimaryProbeURL   = "https://www.google.com/generate_204"
	DefaultSecondaryProbeURL = "https://cloudflare.com/cdn-cgi/trace"
)

// DashboardHandler handles dashboard REST API endpoints.
type DashboardHandler struct {
	Repo              *db.Repo
	PrimaryProbeURL   string
	SecondaryProbeURL string
	TokenSaver        *shared.TokenSaverConfig
	SemanticCache     *semanticcache.Cache
	// Resilience is the provider-level admission control the data plane
	// consults. Held here so the dashboard reports the same layer a request was
	// judged against rather than a second estimate that can drift from it. Nil
	// when the handler was built outside a boot (tests, tooling).
	Resilience *resilience.Controller
	// Limiter is the process-wide rate limiter, shared with the data plane so the
	// dashboard reports the same provider windows the dispatch gate enforces. It
	// is optional: a handler built outside a boot (tests, tooling) has none, and
	// the live usage fields then read zero rather than being invented.
	Limiter *middleware.RateLimiter
	// jailbreakImport fetches prompt collections from GitHub for the preset
	// library. Nil means the production importer; a test points it at an
	// httptest server.
	jailbreakImport *jailbreakImporter
	// Tests can run audit writes inline before closing their temporary database.
	runAudit func(func())
	// ModelHealth is the automatic model-health loop. It is optional for the
	// same reason Limiter is: a handler built outside a boot has none, and the
	// operator-action recording the disabled-models write performs is skipped
	// rather than invented. Wiring it matters — without it a model the operator
	// re-enables stays marked scheduler-owned, so the loop either refuses to
	// disable it again or silently re-enables it on the next good probe.
	//
	// It is read per request rather than snapshotted: the router is built
	// before the app's OnStart hook starts the scheduler, so a handler that
	// captured the loop at construction would hold nil in production and
	// record nothing.
	ModelHealth *modelhealth.Loop
	// WebExec is the FASE 10.0 web-executor health runner (session pool +
	// 15-minute validation pass). Optional like ModelHealth: a handler built
	// outside a boot falls back to webexec.ActiveRunner, and when neither
	// exists the status endpoint reports the settings switches while the test
	// endpoint answers 503 rather than inventing health state.
	WebExec *webexec.HealthRunner
	// FreeResilience is the free-tier resilience suite's tracker — the same
	// instance the request path records into and the fallback chain reads.
	// Held here so the health panel reports what the chain would act on.
	// Nil when the handler was built outside a boot.
	FreeResilience *freeresilience.Tracker
}

// NewDashboardHandler initializes a DashboardHandler with the provided Repo.
func NewDashboardHandler(repo *db.Repo, ts ...*shared.TokenSaverConfig) *DashboardHandler {
	h := &DashboardHandler{
		Repo:              repo,
		PrimaryProbeURL:   DefaultPrimaryProbeURL,
		SecondaryProbeURL: DefaultSecondaryProbeURL,
	}
	if len(ts) > 0 && ts[0] != nil {
		h.TokenSaver = ts[0]
	}
	return h
}

// importer returns the configured GitHub importer, or the production one.
func (h *DashboardHandler) importer() *jailbreakImporter {
	if h.jailbreakImport != nil {
		return h.jailbreakImport
	}
	return defaultJailbreakImporter
}

// getURLParam retrieves a route parameter from Chi URLParam or standard PathValue.
func getURLParam(r *http.Request, key string) string {
	if v := chi.URLParam(r, key); v != "" {
		return v
	}
	if key == "key" {
		if v := chi.URLParam(r, "*"); v != "" {
			return v
		}
	}
	return r.PathValue(key)
}

// RegisterRoutes registers all dashboard REST endpoints under /api on the router.
func RegisterRoutes(r chi.Router, h *DashboardHandler) {
	r.Route("/api", func(r chi.Router) {
		r.Get("/gateway/overview", h.HandleGetGatewayOverview)
		r.Get("/gateway/activity", h.HandleGetGatewayActivity)

		// Connections
		r.Get("/connections", h.HandleGetConnections)
		r.Get("/connections/summary", h.HandleGetConnectionSummary)
		r.Get("/connections/page", h.HandleGetConnectionPage)
		r.Post("/connections", h.HandleCreateConnection)
		r.Put("/connections/{id}", h.HandleUpdateConnection)
		r.Put("/providers/{id}", h.HandleUpdateConnection)
		r.Delete("/connections/{id}", h.HandleDeleteConnection)
		r.Delete("/providers/{id}", h.HandleDeleteConnection)
		r.Post("/connections/{id}/test", h.HandleTestConnection)
		r.Post("/providers/{id}/test", h.HandleTestConnection)
		r.Post("/providers/{id}/test-accounts", h.HandleTestAccounts)
		r.Get("/providers/{id}/models", h.HandleGetConnectionModels)
		r.Get("/providers/{id}/export-keys", h.HandleExportProviderKeys)
		// Bulk removal for the rows the import path writes; the single-row form
		// stays at DELETE /models/custom/{key}.
		r.Delete("/providers/{id}/models", h.HandleDeleteProviderModels)
		r.Get("/providers/{id}/overrides", h.HandleGetProviderOverrides)
		r.Put("/providers/{id}/overrides", h.HandleSaveProviderOverrides)
		// Catalog sync: replaces a provider's model list with its upstream
		// catalog (ModelsFetcher). The GET reads the stored snapshots.
		r.Post("/providers/{id}/sync-models", h.HandleSyncProviderCatalog)
		r.Get("/providers/synced-models", h.HandleGetSyncedModels)
		r.Delete("/providers/{id}/sync-models", h.HandleClearSyncedModels)
		r.Post("/providers/validate", h.HandleValidateProvider)
		// The provider registry is the single source of truth for the dashboard's
		// catalog (category, icon, colour, auth type, service kinds), so the SPA
		// fetches it instead of shipping a second copy that can drift.
		r.Get("/providers/catalog", h.HandleGetProviderCatalog)

		// Provider Nodes (Custom Endpoints)
		r.Get("/provider-nodes", h.HandleGetProviderNodes)
		r.Post("/provider-nodes", h.HandleCreateProviderNode)
		r.Put("/provider-nodes/{id}", h.HandleUpdateProviderNode)
		r.Post("/provider-nodes/validate", h.HandleValidateProviderNode)
		r.Delete("/provider-nodes/{id}", h.HandleDeleteProviderNode)
		// Per-node capacity limits (docs/provider-limits-plan.md). The GET list
		// above carries them too; these two write the policy and lift a spent
		// token quota without touching the history the analytics reads.
		r.Put("/provider-nodes/{id}/limits", h.HandleUpdateProviderNodeLimits)
		r.Post("/provider-nodes/{id}/quota/reset", h.HandleResetProviderNodeQuota)

		// Combos
		r.Get("/combos", h.HandleGetCombos)
		r.Post("/combos", h.HandleCreateCombo)
		r.Post("/combos/auto-free", h.HandleAutoFreeCombo)
		r.Post("/combos/auto-family", h.HandleAutoFamilyCombos)
		r.Get("/combos/presets", h.HandleGetComboPresets)
		r.Post("/combos/presets", h.HandleCreateComboPresets)
		r.Put("/combos/{id}", h.HandleUpdateCombo)
		// Smart select combo: dry-run a rule list, and apply every combo's rules
		// on demand. The automatic half runs on each model write.
		r.Post("/combos/reconcile", h.HandleReconcileSmartCombos)
		r.Post("/combos/{id}/smart/preview", h.HandleComboSmartPreview)
		r.Post("/combos/{id}/smart/load", h.HandleComboSmartLoad)
		r.Get("/models/meta", h.HandleGetModelMeta)
		r.Delete("/combos/{id}", h.HandleDeleteCombo)

		// Proxy Pools
		r.Get("/proxy-pools", h.HandleGetProxyPools)
		r.Post("/proxy-pools", h.HandleCreateProxyPool)
		r.Put("/proxy-pools/{id}", h.HandleUpdateProxyPool)
		r.Delete("/proxy-pools/{id}", h.HandleDeleteProxyPool)
		r.Get("/proxy-pools/{id}/bindings", h.HandleGetProxyPoolBindings)
		r.Post("/proxy-pools/{id}/unbind", h.HandleUnbindProxyPool)
		r.Post("/proxy-pools/{id}/test", h.HandleTestProxyPool)
		r.Get("/proxy-pools/fitness", h.HandleGetProxyPoolFitness)
		r.Post("/proxy-pools/fitness/clear", h.HandleClearProxyPoolFitness)
		r.Post("/proxy-pools/fitness/config", h.HandleSetProxyPoolFitnessConfig)
		// WARP egress for the OpenCode free lane (VansRouter port): status,
		// manual rotation, and the mode switch (mirrored in the real router).
		r.Get("/proxy-pools/warp", h.HandleGetWarpEgress)
		r.Post("/proxy-pools/warp/rotate", h.HandleRotateWarpEgress)
		r.Post("/proxy-pools/warp/mode", h.HandleSetWarpEgressMode)
		// Proxy harvester daemon (serenhope port): status, start/stop/
		// configure (mirrored in the real router).
		r.Get("/proxy-pools/harvester", h.HandleGetProxyHarvester)
		r.Post("/proxy-pools/harvester", h.HandlePostProxyHarvester)
		// OpenCode CLI daemon (serenhope port): status, start/stop/
		// restart/configure (mirrored in the real router).
		r.Get("/opencode-daemon", h.HandleGetOpencodeDaemon)
		r.Post("/opencode-daemon", h.HandlePostOpencodeDaemon)
		// N14: bulk ingest + probe (mirrored in the real router — a route
		// added to one table alone 404s on the other).
		r.Post("/proxy-pools/{id}/harvest", h.HandleHarvestProxyPool)
		// Free proxy list import (VansRouter): pull a public list into the
		// pool through the same ingest + probe pipeline (mirrored below).
		r.Post("/proxy-pools/{id}/import-free", h.HandleImportFreeProxies)
		// N18b: the model comparison arena (mirrored in the real router).
		r.Post("/arena/run", h.HandleArenaRun)
		// B/C: generic web-login + profile reset (mirrored in the real router).
		r.Post("/providers/{id}/browser-login", h.HandleProviderWebBrowserLogin)
		r.Post("/providers/{id}/import-chrome", h.HandleProviderWebImportChrome)
		r.Post("/providers/{id}/reset-profile", h.HandleProviderResetProfile)

		// API Keys
		r.Get("/keys", h.HandleGetApiKeys)
		r.Post("/keys", h.HandleCreateApiKey)
		r.Delete("/keys/{id}", h.HandleDeleteApiKey)
		r.Put("/keys/{id}/toggle", h.HandleToggleApiKey)
		r.Post("/keys/{id}/rotate", h.HandleRotateApiKey)
		// Per-window usage reset (#365). Registered here as well as in
		// internal/handlers/router.go (the real server): the tests-only
		// table alone would 404 the handler in tests.
		r.Post("/keys/{id}/reset-quota", h.HandleResetApiKeyQuota)
		// Key Limits live usage (mirrored in the real router above).
		r.Get("/keys/{id}/rate-limit-usage", h.HandleGetApiKeyRateLimitUsage)
		// Rolling token quota live usage (mirrored in the real router
		// above): ceiling, window, spend inside it, next roll.
		r.Get("/keys/{id}/token-quota-usage", h.HandleGetApiKeyTokenQuotaUsage)
		r.Get("/keys/{id}/models", h.HandleGetApiKeyModels)
		r.Put("/keys/{id}/models", h.HandleSetApiKeyModels)
		// FASE 10.3 model visibility: the per-key hide list. One segment beside
		// the allowlist routes, same id param, different column.
		r.Get("/keys/{id}/hidden-models", h.HandleGetApiKeyHiddenModels)
		r.Put("/keys/{id}/hidden-models", h.HandleSetApiKeyHiddenModels)
		r.Put("/keys/{id}", h.HandleUpdateApiKey)
		// Bulk edit (port(serenhope)): one shared policy body applied to many
		// keys through the single-key update. Registered here as well as in
		// internal/handlers/router.go (the real server): the tests-only
		// table alone would 404 the handler in production.
		r.Patch("/keys/bulk", h.HandleBulkEditApiKeys)

		// F-3 Plans: reusable policy templates the keys inherit from.
		r.Get("/plans", h.HandleListPlans)
		r.Post("/plans", h.HandleCreatePlan)
		r.Get("/plans/{id}", h.HandleGetPlan)
		r.Put("/plans/{id}", h.HandleUpdatePlan)
		r.Delete("/plans/{id}", h.HandleDeletePlan)
		r.Post("/plans/{id}/apply-keys", h.HandleApplyPlanToKeys)
		r.Get("/settings/history", h.HandleGetSettingsHistory)
		r.Post("/settings/history/{id}/rollback", h.HandleRollbackSettingsKey)
		r.Post("/cli-tools/connect", h.HandleConnectClient)
		r.Get("/plans/{id}/keys", h.HandlePlanKeys)

		// Teams: tenant cost centers (OmniRoute port) and the per-key billing
		// attribution their usage reports read.
		r.Get("/teams", h.HandleListTeams)
		r.Post("/teams", h.HandleCreateTeam)
		r.Put("/teams/{id}", h.HandleUpdateTeam)
		r.Delete("/teams/{id}", h.HandleArchiveTeam)
		r.Get("/teams/{id}/usage", h.HandleTeamUsage)
		r.Put("/keys/{id}/billing-team", h.HandleSetApiKeyBillingTeam)

		// F-5 Credential vault: status and master-key rotation.
		r.Get("/vault/status", h.HandleGetVaultStatus)
		r.Post("/vault/rotate", h.HandleRotateVault)

		// Admin menu (9Router Pro Priorities 5 + 14 port): spam/abuse ranking
		// and IP blocklist, login lockouts, session revoke. Registered here
		// as well as in internal/handlers/router.go (the real server): the
		// tests-only table alone would 404 the handlers in production.
		r.Get("/admin/ip-ranking", h.HandleAdminIPRanking)
		r.Get("/admin/ip-blocklist", h.HandleAdminListBlocklist)
		r.Post("/admin/ip-blocklist", h.HandleAdminBlockIP)
		r.Delete("/admin/ip-blocklist/{ip}", h.HandleAdminUnblockIP)
		r.Get("/admin/login-lockouts", h.HandleAdminLoginLockouts)
		r.Post("/admin/login-lockouts/{ip}/unlock", h.HandleAdminUnlockLoginIP)
		r.Post("/admin/sessions/revoke", h.HandleAdminRevokeSessions)

		// FASE 10.0 Web executor session pool: per-provider status, switch and
		// manual health pass for the four web-session executors.
		r.Get("/webexec", h.HandleGetWebExec)
		r.Put("/webexec/{provider}/toggle", h.HandleToggleWebExec)
		r.Post("/webexec/{provider}/test", h.HandleTestWebExec)

		// FASE 10.7 TLS stealth banner: the yellow compliance banner reads this
		// on load and while the flag is on it cannot be dismissed.
		r.Get("/tls-stealth/status", h.HandleGetTLSStealthStatus)

		r.Get("/metrics", observ.Handler().ServeHTTP)

		// Guardrails: policy CRUD and the audit log.
		r.Get("/guardrails/policies", h.HandleGetGuardrailPolicies)
		r.Post("/guardrails/policies", h.HandleCreateGuardrailPolicy)
		r.Put("/guardrails/policies/{id}", h.HandleUpdateGuardrailPolicy)
		r.Delete("/guardrails/policies/{id}", h.HandleDeleteGuardrailPolicy)
		r.Get("/guardrails/logs", h.HandleListGuardrailLogs)

		// Jailbreak: agent prompt presets library; per-model preset binding.
		r.Get("/jailbreak", h.HandleGetJailbreak)
		r.Put("/jailbreak", h.HandlePutJailbreak)
		r.Get("/jailbreak/presets", h.HandleListJailbreakPresets)
		r.Put("/jailbreak/presets", h.HandlePutJailbreakPreset)
		r.Delete("/jailbreak/presets/{id}", h.HandleDeleteJailbreakPreset)
		r.Post("/jailbreak/presets/{id}/duplicate", h.HandleDuplicateJailbreakPreset)
		r.Get("/jailbreak/models", h.HandleListJailbreakModels)
		r.Get("/jailbreak/models/catalog", h.HandleJailbreakModelCatalog)
		r.Put("/jailbreak/models", h.HandleSetJailbreakModel)
		r.Delete("/jailbreak/models", h.HandleDeleteJailbreakModel)
		r.Get("/jailbreak/excludes", h.HandleGetJailbreakExcludes)
		r.Put("/jailbreak/excludes", h.HandlePutJailbreakExcludes)
		r.Post("/jailbreak/import", h.HandleImportJailbreak)
		r.Post("/jailbreak/resolve", h.HandleExplainJailbreak)
		r.Get("/jailbreak/usage", h.HandleJailbreakUsage)
		r.Post("/jailbreak/preview", h.HandlePreviewJailbreak)
		r.Put("/jailbreak/presets/order", h.HandleReorderJailbreakPresets)
		r.Post("/jailbreak/presets/upload", h.HandleUploadJailbreakPreset)

		// Models
		r.Get("/models/custom", h.HandleGetCustomModels)
		r.Get("/models/caps", h.HandleGetModelCaps)
		r.Post("/models/custom", h.HandleSaveCustomModel)
		// Bulk edit (port(serenhope) PATCH /api/model-editor/bulk): shared
		// fields + per-model renames in one call. Registered here as well as
		// in internal/handlers/router.go (the real server).
		r.Patch("/models/custom/bulk", h.HandleBulkEditCustomModels)
		r.Delete("/models/custom/{key}", h.HandleDeleteCustomModel)
		r.Delete("/models/custom/*", h.HandleDeleteCustomModel)
		r.Get("/models/disabled", h.HandleGetDisabledModels)
		r.Put("/models/disabled/{provider}", h.HandleSaveDisabledModels)
		r.Post("/models/auto-disable", h.HandleAutoDisableModels)
		r.Get("/models/health", h.HandleGetModelHealth)
		r.Put("/models/health", h.HandleSaveModelHealth)

		// Settings
		r.Get("/settings", h.HandleGetSettings)
		r.Put("/settings", h.HandleUpdateSettings)
		// Update check (banner) — mirrors the real-server mount in
		// SetupDashboardRoutes so a route added in one place cannot 404 in the other.
		r.Get("/update/check", h.HandleUpdateCheck)
		r.Get("/update/debug", h.HandleUpdateDebug)
		r.Get("/settings/database", h.HandleExportDatabase)
		r.Post("/settings/database", h.HandleImportDatabase)
		r.Get("/settings/database/stats", h.HandleGetDatabaseStats)
		r.Post("/settings/database/prune", h.HandlePruneDatabase)
		r.Post("/settings/database/prune-usage", h.HandlePruneUsageHistory)
		r.Post("/settings/database/vacuum", h.HandleVacuumDatabase)
		r.Post("/settings/proxy-test", h.HandleProxyTest)
		r.Post("/settings/currency/refresh", h.HandleRefreshCurrencyRates)

		// Token Saver Testing Benches
		r.Post("/tokensaver/rtk/test", h.HandleTestRTK)
		r.Post("/tokensaver/caveman/test", h.HandleTestCaveman)

		// Tunnel & Tailscale
		r.Get("/tunnel/status", h.HandleTunnelStatus)
		r.Post("/tunnel/enable", h.HandleTunnelEnable)
		r.Post("/tunnel/disable", h.HandleTunnelDisable)
		// Rewrites the tunnel's ingress rule to point at this gateway's own
		// origin. Separate from enable: an operator who moved the gateway to a
		// new port needs the rule fixed without tearing the tunnel down.
		r.Post("/tunnel/repair-origin", h.HandleTunnelRepairOrigin)
		r.Get("/tunnel/tailscale-check", h.HandleTailscaleCheck)
		// Installs the Tailscale CLI in place, so a bare server or container
		// no longer has to paste a `curl | sh` by hand to reach Funnel.
		r.Post("/tunnel/tailscale-install", h.HandleTailscaleInstall)
		r.Post("/tunnel/tailscale-enable", h.HandleTailscaleEnable)
		r.Post("/tunnel/tailscale-disable", h.HandleTailscaleDisable)
		// Usage & Quotas
		r.Get("/usage/providers", h.HandleGetUsageProviders)
		r.Get("/usage/{connectionId}", h.HandleGetConnectionUsage)
		// Monitoring Dashboard (9Router Pro Priority 13 port). Registered
		// here as well as in internal/handlers/router.go (the real server):
		// the tests-only table alone would 404 the handler in production.
		r.Get("/monitoring", h.HandleMonitoring)
		// Per-account health monitor (last 100 chat outcomes per connection).
		r.Get("/quota/health", h.HandleGetAccountHealth)
		// Codex reset credits. These sit one segment deeper than the
		// per-connection usage route, so chi matches them without the static
		// before-parameter ordering that /usage/providers needs.
		r.Get("/usage/{connectionId}/reset-credits", h.HandleListCodexResetCredits)
		r.Post("/usage/{connectionId}/reset-credits/consume", h.HandleConsumeCodexResetCredit)

		// GLM Reset Cards (Z.ai international). Only for provider == "glm".
		r.Get("/usage/{connectionId}/glm-reset-cards", h.HandleGetGLMResetCards)
		r.Post("/usage/{connectionId}/glm-reset-cards", h.HandleRedeemGLMResetCard)

		// ZCode bonus vouchers (port(serenhope)): preview + claim of the
		// promotional plans on https://zcode.z.ai for the glm/zcode/zc
		// family. Registered here as well as in internal/handlers/router.go
		// (the real server): the tests-only table alone would 404 the
		// handler in production.
		r.Get("/providers/glm/bonus", h.HandleGetZCodeBonus)
		r.Post("/providers/glm/bonus", h.HandleClaimZCodeBonus)

		// FASE 10.1 free-tier live tracking: each tracked provider's budget and
		// this period's spend. The free-tier page polls it every 60s and joins
		// the rows onto its curated catalog by provider id.
		r.Get("/free-tier/live", h.HandleGetFreeTierLive)

		// Free-tier resilience suite: per-provider health (success rate,
		// latency p95, recent 429/403, cooling state) and the operator's
		// cooldown reset.
		r.Get("/providers/health", h.HandleGetProvidersHealth)
		r.Post("/providers/health/reset", h.HandleResetProvidersHealth)

		// Cache Analytics & Management
		r.Get("/resilience", h.HandleGetResilience)
		r.Get("/routing-explain", h.HandleGetRoutingExplain)
		r.Post("/resilience/reset", h.HandleResetResilience)
		r.Get("/cache", h.HandleGetCache)
		r.Delete("/cache", h.HandleDeleteCache)
		r.Get("/cache/entries", h.HandleGetCacheEntries)
		r.Delete("/cache/entries", h.HandleDeleteCacheEntry)

		// Dashboard access tokens (N5 RBAC): mint, list and revoke scoped
		// bearer credentials for scripting callers. Minting itself demands
		// the admin caller class, checked in the handler.
		r.Get("/dashboard-tokens", h.HandleListDashboardTokens)
		r.Post("/dashboard-tokens", h.HandleMintDashboardToken)
		r.Delete("/dashboard-tokens/{id}", h.HandleRevokeDashboardToken)

		// Compression Analytics
		r.Get("/analytics/compression", h.HandleGetCompressionAnalytics)
		r.Get("/savings/summary", h.HandleGetSavingsSummary)
		r.Get("/burn-rate", h.HandleGetBurnRate)
	})
}
