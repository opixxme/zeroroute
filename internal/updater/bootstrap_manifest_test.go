// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package updater

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// The source tree keeps its inherited VERSION, but no fork assets exist until
// release.yml replaces this bootstrap manifest with verified release metadata.
func TestBootstrapManifestDoesNotAdvertiseUnpublishedAssets(t *testing.T) {
	body, err := os.ReadFile("../../version.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		LatestVersion string            `json:"latestVersion"`
		DownloadURL   string            `json:"downloadUrl"`
		DownloadURLs  map[string]string `json:"downloadUrls"`
		SHA256        string            `json:"sha256"`
		SHA256s       map[string]string `json:"sha256s"`
		PublishedAt   string            `json:"publishedAt"`
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.LatestVersion != "0.0.0" {
		t.Skip("release workflow has replaced the bootstrap manifest")
	}
	if manifest.DownloadURL != "" || len(manifest.DownloadURLs) != 0 ||
		manifest.SHA256 != "" || len(manifest.SHA256s) != 0 || manifest.PublishedAt != "" {
		t.Fatal("bootstrap manifest must not carry unpublished assets, inherited digests, or a publication timestamp")
	}

	for _, version := range []string{"0.0.0", "1.5.63", "1.5.64"} {
		t.Run(version, func(t *testing.T) {
			resetCheckState(t)
			CurrentVersion = version
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/version.json" {
					t.Errorf("bootstrap must not fetch release assets: %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			DefaultUpdateURL = srv.URL + "/version.json"
			DefaultGitHubRepo = "fixture/fork"
			githubReleasesAPI = srv.URL + "/repos/%s/releases/latest"

			info, err := CheckUpdate(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if info.HasUpdate || info.DownloadURL != "" || info.SHA256 != "" || info.PublishedAt != "" {
				t.Errorf("bootstrap offered an unpublished update: %+v", info)
			}
			if info.Source != "manifest" || info.LatestVersion != "0.0.0" {
				t.Errorf("unexpected bootstrap source/version: %+v", info)
			}
		})
	}
}
