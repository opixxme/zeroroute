package media

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

// fakeCloudflareJPEG is a minimal JPEG header used as a stand-in for a raw
// binary image response (phoenix-1.0 returns a raw JPEG stream).
var fakeCloudflareJPEG = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00}

func TestNormalizeCloudflareImageResponse(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        []byte
		wantErr     bool
		check       func(t *testing.T, out []byte)
	}{
		{
			name:        "json result.image base64 (lucid-origin)",
			contentType: "application/json",
			body:        []byte(`{"result":{"image":"/9j/abc123"}}`),
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if resp.Created == 0 {
					t.Errorf("expected created to be set")
				}
				if len(resp.Data) != 1 || resp.Data[0].B64JSON != "/9j/abc123" {
					t.Errorf("expected data[0].b64_json=/9j/abc123, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "json result.image url",
			contentType: "application/json",
			body:        []byte(`{"result":{"image":"https://example.com/x.png"}}`),
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if len(resp.Data) != 1 || resp.Data[0].URL != "https://example.com/x.png" {
					t.Errorf("expected data[0].url=https://example.com/x.png, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "json result.image data uri strips prefix",
			contentType: "application/json",
			body:        []byte(`{"result":{"image":"data:image/png;base64,AAAABBBB"}}`),
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if len(resp.Data) != 1 || resp.Data[0].B64JSON != "AAAABBBB" {
					t.Errorf("expected data[0].b64_json=AAAABBBB, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "json already openai shape passes through untouched",
			contentType: "application/json",
			body:        []byte(`{"created":123,"data":[{"b64_json":"abc"}]}`),
			check: func(t *testing.T, out []byte) {
				if string(out) != `{"created":123,"data":[{"b64_json":"abc"}]}` {
					t.Errorf("expected byte-identical passthrough, got %s", out)
				}
			},
		},
		{
			name:        "json without image yields empty data like upstream",
			contentType: "application/json",
			body:        []byte(`{"result":{}}`),
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if resp.Data == nil || len(resp.Data) != 0 {
					t.Errorf("expected empty data array, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "json nested responses picks first non-failed",
			contentType: "application/json",
			body:        []byte(`{"result":{"responses":[{"success":false,"result":{"image":"bad"}},{"success":true,"result":{"image":"good"}}]}}`),
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if len(resp.Data) != 1 || resp.Data[0].B64JSON != "good" {
					t.Errorf("expected data[0].b64_json=good, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "binary image/jpeg base64-encodes body (phoenix-1.0)",
			contentType: "image/jpeg",
			body:        fakeCloudflareJPEG,
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				want := base64.StdEncoding.EncodeToString(fakeCloudflareJPEG)
				if len(resp.Data) != 1 || resp.Data[0].B64JSON != want {
					t.Errorf("expected data[0].b64_json=%s, got %+v", want, resp.Data)
				}
			},
		},
		{
			name:        "binary image with content-type parameters",
			contentType: "image/png; charset=binary",
			body:        fakeCloudflareJPEG,
			check: func(t *testing.T, out []byte) {
				var resp openAIImageResponse
				if err := json.Unmarshal(out, &resp); err != nil {
					t.Fatalf("parse normalized response: %v", err)
				}
				if len(resp.Data) != 1 || resp.Data[0].B64JSON == "" {
					t.Errorf("expected one b64_json image, got %+v", resp.Data)
				}
			},
		},
		{
			name:        "invalid json errors",
			contentType: "application/json",
			body:        []byte(`not json at all`),
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{tt.contentType}},
				Body:       io.NopCloser(bytes.NewReader(tt.body)),
			}
			out, err := normalizeCloudflareImageResponse(resp)
			if (err != nil) != tt.wantErr {
				t.Fatalf("normalizeCloudflareImageResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			tt.check(t, out)
		})
	}
}

func TestNormalizeCloudflareImageResponse_TooLarge(t *testing.T) {
	old := maxCloudflareImageBytes
	maxCloudflareImageBytes = 10
	defer func() { maxCloudflareImageBytes = old }()

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"image/jpeg"}},
		Body:       io.NopCloser(bytes.NewReader(make([]byte, 11))),
	}
	if _, err := normalizeCloudflareImageResponse(resp); err == nil {
		t.Errorf("expected error for oversize image response, got nil")
	}
}

func TestHandleImages_CloudflareLucidOriginNormalizes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"result":{"image":"/9j/abc123"}}`))
	}))
	defer upstream.Close()

	database, cleanup := setupMultimodalTestDB(t)
	defer cleanup()

	data, _ := json.Marshal(map[string]any{"apiKey": "cf-token", "baseUrl": upstream.URL})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-cf', 'cloudflare-ai', 'apikey', 'Cloudflare AI Test', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, string(data)); err != nil {
		t.Fatalf("seed cloudflare connection: %v", err)
	}

	handler := newTestMediaHandler(db.NewRepo(database))

	body := `{"model":"cf/@cf/leonardo/lucid-origin","prompt":"A cute cat wearing a hat","n":1,"size":"auto"}`
	req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleImages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("expected application/json content type, got %q", ct)
	}
	var resp openAIImageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].B64JSON != "/9j/abc123" {
		t.Errorf("expected normalized data[0].b64_json=/9j/abc123, got %s", rec.Body.String())
	}
}

func TestHandleImages_CloudflarePhoenixBinaryNormalizes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fakeCloudflareJPEG)
	}))
	defer upstream.Close()

	database, cleanup := setupMultimodalTestDB(t)
	defer cleanup()

	data, _ := json.Marshal(map[string]any{"apiKey": "cf-token", "baseUrl": upstream.URL})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-cf', 'cloudflare-ai', 'apikey', 'Cloudflare AI Test', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, string(data)); err != nil {
		t.Fatalf("seed cloudflare connection: %v", err)
	}

	handler := newTestMediaHandler(db.NewRepo(database))

	body := `{"model":"cf/@cf/leonardo/phoenix-1.0","prompt":"A cute cat wearing a hat","n":1,"size":"auto"}`
	req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleImages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp openAIImageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response: %v (raw body is not OpenAI JSON)", err)
	}
	want := base64.StdEncoding.EncodeToString(fakeCloudflareJPEG)
	if len(resp.Data) != 1 || resp.Data[0].B64JSON != want {
		t.Errorf("expected normalized data[0].b64_json=%s, got %s", want, rec.Body.String())
	}
}

func TestHandleImages_CloudflareErrorPassesThrough(t *testing.T) {
	// Error bodies must never be normalized: a 401 stays a 401 with the
	// vendor's own error payload, exactly as before.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":10000,"message":"Authentication error"}}`))
	}))
	defer upstream.Close()

	database, cleanup := setupMultimodalTestDB(t)
	defer cleanup()

	data, _ := json.Marshal(map[string]any{"apiKey": "cf-token", "baseUrl": upstream.URL})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-cf', 'cloudflare-ai', 'apikey', 'Cloudflare AI Test', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, string(data)); err != nil {
		t.Fatalf("seed cloudflare connection: %v", err)
	}

	handler := newTestMediaHandler(db.NewRepo(database))

	body := `{"model":"cf/@cf/leonardo/lucid-origin","prompt":"A cute cat wearing a hat","n":1,"size":"auto"}`
	req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleImages(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Authentication error") {
		t.Errorf("expected vendor error body to pass through, got %s", rec.Body.String())
	}
}

func TestHandleImages_CloudflareComboNormalizes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"result":{"image":"/9j/combo123"}}`))
	}))
	defer upstream.Close()

	database, cleanup := setupMultimodalTestDB(t)
	defer cleanup()

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS combos (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		kind TEXT,
		models TEXT NOT NULL,
		strategy TEXT DEFAULT 'fallback',
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL,
		matchRules TEXT DEFAULT ''
	)`); err != nil {
		t.Fatalf("create combos table: %v", err)
	}

	repo := db.NewRepo(database)

	data, _ := json.Marshal(map[string]any{"apiKey": "cf-token", "baseUrl": upstream.URL})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-cf', 'cloudflare-ai', 'apikey', 'Cloudflare AI Test', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, string(data)); err != nil {
		t.Fatalf("seed cloudflare connection: %v", err)
	}

	if err := repo.CreateCombo("cf-combo", "cf-combo", "image", `["cf/@cf/leonardo/lucid-origin"]`, "fallback"); err != nil {
		t.Fatalf("seed cloudflare combo: %v", err)
	}

	handler := newTestMediaHandler(repo)

	body := `{"model":"cf-combo","prompt":"A cute cat wearing a hat","n":1,"size":"auto"}`
	req := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleImages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp openAIImageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].B64JSON != "/9j/combo123" {
		t.Errorf("expected normalized data[0].b64_json=/9j/combo123, got %s", rec.Body.String())
	}
}
