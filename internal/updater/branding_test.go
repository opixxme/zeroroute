package updater

import "testing"

func TestZeroRouteNpmWrapperCompatibility(t *testing.T) {
	t.Setenv("ZEROROUTE_NPM_INSTALL", "")
	t.Setenv("ZROUTERX_NPM_INSTALL", "1")
	if !npmMarkerSet() {
		t.Fatal("old launcher must still identify npm installs")
	}
	t.Setenv("ZEROROUTE_NPM_INSTALL", "0")
	if npmMarkerSet() {
		t.Fatal("ZeroRoute marker must take precedence")
	}
	t.Setenv("ZEROROUTE_NPM_INSTALL", "1")
	t.Setenv("ZROUTERX_NPM_INSTALL", "")
	if !npmMarkerSet() {
		t.Fatal("new launcher must identify npm installs")
	}
}
