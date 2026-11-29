// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"context"
	"testing"
)

func TestRequest_Release(t *testing.T) {
	req := &Request{
		Ctx:         context.Background(),
		Body:        []byte("hello"),
		ConnData:    map[string]any{"k": "v"},
		ToolNameMap: map[string]string{"a": "b"},
	}
	req.Release()
	if req.Body != nil {
		t.Errorf("Body not cleared: %v", req.Body)
	}
	if req.ConnData != nil {
		t.Errorf("ConnData not cleared: %v", req.ConnData)
	}
	if req.ToolNameMap != nil {
		t.Errorf("ToolNameMap not cleared: %v", req.ToolNameMap)
	}
	// nil safety
	var nilReq *Request
	nilReq.Release()
}
