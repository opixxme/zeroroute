// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"net/http"
)

// ForwardZai forwards to Z.ai (z.ai / bigmodel.cn) without touching the
// body: the unified thinking pass (internal/thinking, applied at the chat
// dispatch choke point) already rewrote the client's thinking request into
// the zai dialect before the body reached this executor. Keeping the
// registration for the glm/glm-cn lanes so those providers keep their exact
// transport path.
func ForwardZai(w http.ResponseWriter, req *Request) error {
	return ForwardOpenAI(w, req)
}
