// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package clientconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCodeRequiresModel(t *testing.T) {
	adapter, ok := newOpenCodeAdapter().(interface{ RequiresModel() bool })
	if !ok || !adapter.RequiresModel() {
		t.Fatal("opencode adapter must declare that it needs a model")
	}
}

func TestOpenCodePlanRejectsEmptyModel(t *testing.T) {
	home := t.TempDir()
	// OpenCode honours XDG_CONFIG_HOME, which can be set on CI runners and
	// would otherwise point this assertion at the runner's real home dir.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	opts := Options{Home: home, BaseURL: "http://127.0.0.1:20128", APIKey: "sk-test"}
	adapter := newOpenCodeAdapter()

	plans, err := adapter.Plan(opts)
	if err == nil {
		t.Fatalf("Plan with empty model succeeded: %+v", plans)
	}
	if _, err := adapter.Apply(opts); err == nil {
		t.Fatal("Apply with empty model succeeded")
	}
	path := opencodePaths(home).Files[0].Path
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty model created opencode config at %s (stat err %v)", path, err)
	}
}
