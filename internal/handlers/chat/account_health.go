// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/log"
)

// recordAccountHealthOutcome records one call outcome for the per-account
// health monitor (kv scope accountHealth, port of n9router's account-health
// squares). Best effort: a storage failure must never fail the request it
// observed.
//
// Only account-attributed outcomes are recorded: a node-state refusal, a
// retired model, or a free-tier egress refusal says nothing about the
// account, so those paths return before this is called.
func (h *ChatHandler) recordAccountHealthOutcome(connID string, outcome db.AccountHealthOutcome) {
	if h == nil || h.Repo == nil || connID == "" {
		return
	}
	if err := h.Repo.RecordAccountHealthOutcome(connID, outcome); err != nil {
		log.Warn("health", "record account health failed", "connection", shortConnID(connID), "error", err)
	}
}

// recordAccountHealthSuccess records a success for connID, as a retry
// success when the request already failed on an earlier candidate.
func (h *ChatHandler) recordAccountHealthSuccess(connID string, hadEarlierFailure bool) {
	outcome := db.AccountHealthSuccess
	if hadEarlierFailure {
		outcome = db.AccountHealthRetry
	}
	h.recordAccountHealthOutcome(connID, outcome)
}
