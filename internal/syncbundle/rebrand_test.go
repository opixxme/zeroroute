// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package syncbundle

import (
	"testing"

	json "encoding/json/v2"
)

func TestImportGatewayCompatibility(t *testing.T) {
	setTestMasterKey(t)
	cases := []struct {
		name    string
		gateway string
		wantErr bool
	}{
		{name: "current wire identity", gateway: Gateway},
		{name: "historical ZRouterX", gateway: "ZRouterX"},
		{name: "omitted", gateway: ""},
		{name: "foreign", gateway: "OtherGateway", wantErr: true},
	}
	for _, tc := range cases {
		for _, encrypted := range []bool{false, true} {
			format := "plaintext"
			if encrypted {
				format = "encrypted"
			}
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				repo := setupRepo(t)
				blob, err := json.Marshal(Bundle{
					Version: 1, Gateway: tc.gateway,
					Settings: map[string]any{"rtkMode": "balanced"},
				})
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				if encrypted {
					blob, err = Encrypt(blob)
					if err != nil {
						t.Fatalf("Encrypt: %v", err)
					}
				}
				report, err := Import(repo, blob)
				if (err != nil) != tc.wantErr {
					t.Fatalf("Import gateway %q: %v, wantErr %v", tc.gateway, err, tc.wantErr)
				}
				if tc.wantErr {
					return
				}
				if report.SettingsKeys != 1 {
					t.Fatalf("settings keys = %d, want 1", report.SettingsKeys)
				}
				settings, err := repo.GetSettingsRaw()
				if err != nil {
					t.Fatalf("GetSettingsRaw: %v", err)
				}
				if settings["rtkMode"] != "balanced" {
					t.Fatalf("rtkMode = %v, want balanced", settings["rtkMode"])
				}
			})
		}
	}
}

func TestExportV1HistoricalGatewayCompatibility(t *testing.T) {
	plain, err := Export(setupRepo(t))
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var header struct {
		Version int    `json:"version"`
		Gateway string `json:"gateway"`
	}
	if err := json.Unmarshal(plain, &header); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if header.Version != 1 {
		t.Fatalf("version = %d, want 1 for historical compatibility", header.Version)
	}
	// Pin the historical v1 importer's identity predicate, not the current
	// Gateway constant: changing the export name must fail this check.
	if header.Gateway != "" && header.Gateway != "9RouterX" {
		t.Fatalf("historical v1 importer rejects gateway %q", header.Gateway)
	}
	if header.Gateway == "" {
		t.Fatal("export must retain the explicit 9RouterX wire identity")
	}
}
