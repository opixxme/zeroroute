// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"net/http"
)

// WorkBuddy requires streaming upstream; ForwardOpenAI folds SSE for clients
// that requested a buffered reply without changing their downstream format.
//
// The request also has to carry the Tencent gateway's full chat compliance
// layer (workbuddy_gateway.go): the client header profile plus the X-Agent-*
// intent trio, conversation/turn tracking headers, and a body normalized for
// the gateway's stricter parser (system-first, tool fitting, anti-ban string
// replacements). Without them the gateway answers 400 "request illegal" with
// numeric code 11128/11133/11153 on every model.
func ForwardWorkbuddy(w http.ResponseWriter, req *Request) error {
	base := map[string]string{}
	if req.Config != nil {
		for k, v := range req.Config.StaticHeaders {
			base[k] = v
		}
	}
	wire, headers, err := workbuddyBuildRequest(req.Body, base, req.SessionID)
	if err != nil {
		return err
	}
	cfg := req.Config
	if cfg != nil {
		cfgCopy := *cfg
		cfgCopy.StaticHeaders = headers
		cfg = &cfgCopy
	}
	copyReq := *req
	copyReq.Body = wire
	copyReq.Config = cfg
	return ForwardOpenAI(w, &copyReq)
}
