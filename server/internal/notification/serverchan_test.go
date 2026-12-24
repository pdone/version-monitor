package notification

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/pdone/version-monitor/server/internal/store"
)

type capturedServerchanRequest struct {
	Method  string
	Path    string
	Headers http.Header
	Body    map[string]any
}

func newTestNotificationService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Initialize(); err != nil {
		t.Fatalf("initialize store: %v", err)
	}
	return New(st)
}

func withServerchanEndpoint(t *testing.T, endpoint string) {
	t.Helper()
	original := serverchanEndpoint
	serverchanEndpoint = func(uid string) string { return endpoint }
	t.Cleanup(func() { serverchanEndpoint = original })
}

func captureServerchan(t *testing.T, status int, responseBody string, extraHeaders map[string]string) (*httptest.Server, func() []capturedServerchanRequest) {
	t.Helper()
	var mu sync.Mutex
	var requests []capturedServerchanRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		requests = append(requests, capturedServerchanRequest{
			Method:  r.Method,
			Path:    r.URL.Path,
			Headers: r.Header.Clone(),
			Body:    payload,
		})
		mu.Unlock()
		for key, value := range extraHeaders {
			w.Header().Set(key, value)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(responseBody))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []capturedServerchanRequest {
		mu.Lock()
		defer mu.Unlock()
		out := make([]capturedServerchanRequest, len(requests))
		copy(out, requests)
		return out
	}
}

func strPtr(v string) *string {
	return &v
}

func TestServerchanDefaultsSeeded(t *testing.T) {
	svc := newTestNotificationService(t)
	settings, err := svc.store.GetAllSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	for _, key := range []string{"serverchan_sendkey", "serverchan_title", "serverchan_body", "serverchan_tags"} {
		if _, ok := settings[key]; !ok {
			t.Fatalf("missing default setting %s", key)
		}
	}
	if settings["serverchan_enabled"] != "false" {
		t.Fatalf("serverchan_enabled default = %q, want false", settings["serverchan_enabled"])
	}
}

func TestServerchanSendTestNotification(t *testing.T) {
	srv, getRequests := captureServerchan(t, http.StatusOK, `{"pushid":"1","message_id":"1"}`, map[string]string{"X-Request-ID": "req-ok"})
	withServerchanEndpoint(t, srv.URL+"/v1/send")

	svc := newTestNotificationService(t)
	if err := svc.store.UpdateSettings(map[string]string{
		"serverchan_enabled": "true",
		"serverchan_sendkey": "scx-123456-abcdefghijklmnopqrstuvwx",
		"serverchan_tags":    "version-monitor|release",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	ok, errs := svc.SendTestNotification("serverchan", map[string]string{
		"serverchan_title": "更新：{repo_full}",
		"serverchan_body":  "**{repo_full}** {local_ver} -> {latest_ver}",
	})
	if !ok || len(errs) != 0 {
		t.Fatalf("expected success, got ok=%v errs=%v", ok, errs)
	}

	reqs := getRequests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 request, got %d", len(reqs))
	}
	req := reqs[0]
	if req.Method != http.MethodPost || req.Path != "/v1/send" {
		t.Fatalf("unexpected request %s %s", req.Method, req.Path)
	}
	if got := req.Headers.Get("Authorization"); got != "Bearer scx-123456-abcdefghijklmnopqrstuvwx" {
		t.Fatalf("Authorization = %q", got)
	}
	if got := req.Headers.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if req.Body["title"] != "更新：test-owner/test-repo" {
		t.Fatalf("title = %v", req.Body["title"])
	}
	if req.Body["desp"] != "**test-owner/test-repo** v1.0.0 -> v2.0.0" {
		t.Fatalf("desp = %v", req.Body["desp"])
	}
	if req.Body["tags"] != "version-monitor|release" {
		t.Fatalf("tags = %v", req.Body["tags"])
	}
}

func TestServerchanSingleAndBatch(t *testing.T) {
	srv, getRequests := captureServerchan(t, http.StatusOK, `{"pushid":"1","message_id":"1"}`, nil)
	withServerchanEndpoint(t, srv.URL+"/v1/send")

	svc := newTestNotificationService(t)
	if err := svc.store.UpdateSettings(map[string]string{
		"serverchan_enabled": "true",
		"serverchan_sendkey": "scx-42-key",
		"serverchan_tags":    "ops",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	url1 := "https://github.com/cli/cli/releases/tag/v2.0.0"
	payload1 := Payload{
		Repo:            store.Repository{Owner: "cli", Repo: "cli", LatestVersionURL: &url1},
		NewVersion:      "v2.0.0",
		PreviousVersion: strPtr("v1.0.0"),
	}
	svc.SendNotification(payload1)

	reqs := getRequests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 single request, got %d", len(reqs))
	}
	if reqs[0].Body["title"] != "New Release: cli/cli" {
		t.Fatalf("single title = %v", reqs[0].Body["title"])
	}
	expectedLine := "- **cli/cli:** *v1.0.0* **→ [v2.0.0](https://github.com/cli/cli/releases/tag/v2.0.0)**"
	if reqs[0].Body["desp"] != expectedLine {
		t.Fatalf("single desp = %v", reqs[0].Body["desp"])
	}

	url2 := "https://github.com/jqlang/jq/releases/tag/jq-1.8.0"
	payload2 := Payload{
		Repo:            store.Repository{Owner: "jqlang", Repo: "jq", LatestVersionURL: &url2},
		NewVersion:      "jq-1.8.0",
		PreviousVersion: strPtr("jq-1.7.1"),
	}
	svc.SendBatchNotification([]Payload{payload1, payload2})

	reqs = getRequests()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 requests total, got %d", len(reqs))
	}
	batch := reqs[1].Body
	if batch["title"] != "New Releases (2 repos)" {
		t.Fatalf("batch title = %v", batch["title"])
	}
	desp, _ := batch["desp"].(string)
	lines := strings.Split(desp, "\n\n")
	if len(lines) != 2 || lines[0] != expectedLine {
		t.Fatalf("batch desp = %q", desp)
	}
	if !strings.Contains(lines[1], "jqlang/jq") {
		t.Fatalf("batch desp missing second repo: %q", desp)
	}
	if batch["tags"] != "ops" {
		t.Fatalf("batch tags = %v", batch["tags"])
	}
}

func TestServerchanRetries429Once(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.Header().Set("X-Request-ID", "req-429")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate_limited"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"pushid":"1","message_id":"1"}`))
	}))
	defer srv.Close()
	withServerchanEndpoint(t, srv.URL+"/v1/send")

	svc := newTestNotificationService(t)
	if err := svc.store.UpdateSettings(map[string]string{
		"serverchan_enabled": "true",
		"serverchan_sendkey": "scx-1-key",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	ok, errs := svc.SendTestNotification("serverchan", nil)
	if !ok || len(errs) != 0 {
		t.Fatalf("expected retry success, got ok=%v errs=%v", ok, errs)
	}
	mu.Lock()
	got := attempts
	mu.Unlock()
	if got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}

func TestServerchanInvalidKeyAndAPIError(t *testing.T) {
	svc := newTestNotificationService(t)
	if err := svc.store.UpdateSettings(map[string]string{
		"serverchan_enabled": "true",
		"serverchan_sendkey": "not-a-valid-key",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	ok, errs := svc.SendTestNotification("serverchan", nil)
	if ok || len(errs) != 1 || !strings.HasPrefix(errs[0], "ServerChan: Invalid SendKey format") {
		t.Fatalf("expected invalid key error, got ok=%v errs=%v", ok, errs)
	}

	srv, _ := captureServerchan(t, http.StatusUnauthorized, `{"error":"invalid_key"}`, map[string]string{"X-Request-ID": "req-401"})
	withServerchanEndpoint(t, srv.URL+"/v1/send")
	svc2 := newTestNotificationService(t)
	if err := svc2.store.UpdateSettings(map[string]string{
		"serverchan_enabled": "true",
		"serverchan_sendkey": "scx-123-secretkey",
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	ok, errs = svc2.SendTestNotification("serverchan", nil)
	if ok || len(errs) != 1 {
		t.Fatalf("expected API error, got ok=%v errs=%v", ok, errs)
	}
	if !strings.Contains(errs[0], "HTTP 401: invalid_key") || !strings.Contains(errs[0], "request_id: req-401") {
		t.Fatalf("unexpected error: %s", errs[0])
	}
	if strings.Contains(errs[0], "secretkey") {
		t.Fatalf("error leaked SendKey: %s", errs[0])
	}
}
