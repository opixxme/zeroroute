// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — FreePI executor adapted from yanstd888/9routerx v1.5.70.
package executor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"encoding/json/jsontext"
	json "encoding/json/v2"

	"zrouterx/proxy/internal/envcompat"
	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

const freepiDefaultVersion = "0.6.28"

var (
	freepiVersionPattern = regexp.MustCompile(`below the required minimum \(([0-9]+\.[0-9]+\.[0-9]+)\)`)
	freepiVersionMu      sync.Mutex
	freepiVersion        = freepiInitialVersion()
	freepiQueues         = newFreepiTokenQueue(freepiQueueWait())
	freepiAffinities     = newFreepiAffinity(24*time.Hour, time.Now)
)

// ParseFreepiRequiredVersion extracts the version advertised by an HTTP 426.
func ParseFreepiRequiredVersion(body []byte) string {
	match := freepiVersionPattern.FindSubmatch(body)
	if len(match) != 2 || !parseFreepiVersionParts(string(match[1])) {
		return ""
	}
	return string(match[1])
}

func freepiInitialVersion() string {
	version := strings.TrimSpace(envcompat.Getenv("ZROUTERX_FREEPI_CLI_VERSION", "FREEPI_CLI_VERSION"))
	if parseFreepiVersionParts(version) {
		return version
	}
	return freepiDefaultVersion
}

func parseFreepiVersionParts(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if _, err := strconv.ParseUint(part, 10, 32); err != nil {
			return false
		}
	}
	return true
}

func compareFreepiVersions(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := range left {
		x, _ := strconv.ParseUint(left[i], 10, 32)
		y, _ := strconv.ParseUint(right[i], 10, 32)
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func currentFreepiVersion() string {
	freepiVersionMu.Lock()
	defer freepiVersionMu.Unlock()
	return freepiVersion
}

func liftFreepiVersion(required string) {
	if !parseFreepiVersionParts(required) {
		return
	}
	freepiVersionMu.Lock()
	defer freepiVersionMu.Unlock()
	if compareFreepiVersions(required, freepiVersion) > 0 {
		freepiVersion = required
	}
}

func freepiMinMaxTokens() int {
	value, err := strconv.Atoi(strings.TrimSpace(envcompat.Getenv("ZROUTERX_FREEPI_MIN_MAX_TOKENS", "FREEPI_MIN_MAX_TOKENS")))
	if err != nil || value <= 0 {
		return 256
	}
	return min(value, 4096)
}

func freepiQueueWait() time.Duration {
	value, err := strconv.ParseInt(strings.TrimSpace(envcompat.Getenv("ZROUTERX_FREEPI_QUEUE_MAX_WAIT_MS", "FREEPI_QUEUE_MAX_WAIT_MS")), 10, 64)
	if err != nil || value <= 0 || value > int64((1<<63-1)/time.Millisecond) {
		return 120 * time.Second
	}
	return time.Duration(value) * time.Millisecond
}

func clampFreepiMaxTokens(body []byte, minimum, ceiling int) ([]byte, string, bool) {
	if minimum <= 0 {
		return body, "", false
	}
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return body, "", false
	}
	for _, name := range []string{"max_tokens", "max_completion_tokens"} {
		var value float64
		raw, exists := fields[name]
		if !exists || string(raw) == "null" || json.Unmarshal(raw, &value) != nil {
			continue
		}
		if value >= float64(minimum) {
			return body, "", false
		}
		fields[name] = jsontext.Value(strconv.Itoa(min(minimum, ceiling)))
		out, err := marshalStable(fields)
		if err != nil {
			return body, "", false
		}
		return out, name, true
	}
	return body, "", false
}

// ForwardFreepi serializes each credential and retries one version upgrade.
// Use the shared forwarder directly so SSE flushing remains native. In this
// fork non-2xx responses are typed errors, not ResponseWriter status writes.
func ForwardFreepi(w http.ResponseWriter, req *Request) error {
	if req == nil || req.Config == nil {
		return fmt.Errorf("freepi: missing request config")
	}
	forward := *req
	if forward.Ctx == nil {
		forward.Ctx = context.Background()
	}
	key := freepiTokenFingerprint(forward.APIKey)
	if forward.SessionID != "" {
		sessionKey := freepiAffinities.Pin(forward.SessionID, key)
		releaseSession, err := freepiQueues.Acquire(forward.Ctx, "session:"+sessionKey)
		if err != nil {
			return fmt.Errorf("freepi acquire session: %w", err)
		}
		defer releaseSession()
	}
	// Affinity must not bypass the actual credential's concurrency limit
	// when account rotation changes the token used by an existing session.
	release, err := freepiQueues.Acquire(forward.Ctx, "token:"+key)
	if err != nil {
		return fmt.Errorf("freepi acquire: %w", err)
	}
	defer release()

	forward.Body, _, _ = clampFreepiMaxTokens(forward.Body, freepiMinMaxTokens(), 4096)
	sentVersion := currentFreepiVersion()
	forward.Config = providers.WithStaticHeader(req.Config, "x-client-version", sentVersion)
	err = ForwardOpenAI(w, &forward)
	var upstream *proxy.UpstreamError
	if !errors.As(err, &upstream) || upstream.StatusCode != http.StatusUpgradeRequired {
		return err
	}
	required := ParseFreepiRequiredVersion(upstream.Body)
	if required == "" || compareFreepiVersions(required, sentVersion) <= 0 {
		return err
	}
	liftFreepiVersion(required)
	forward.Config = providers.WithStaticHeader(req.Config, "x-client-version", currentFreepiVersion())
	return ForwardOpenAI(w, &forward)
}
