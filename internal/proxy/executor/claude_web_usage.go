// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

// claude.ai's web lane does not report token counts, so usage is estimated
// locally with the same estimator gemini-web uses (geminiWebBuildUsage:
// chars-per-token with a CJK correction). If a future lane event carries real
// counts, read them beside claudeWebEventText and prefer them here.
func claudeWebUsage(prompt, answer string) map[string]any {
	return geminiWebBuildUsage(prompt, answer, "")
}
