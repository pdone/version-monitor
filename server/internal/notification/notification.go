package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pdone/version-monitor/server/internal/store"
)

type Payload struct {
	Repo            store.Repository
	NewVersion      string
	PreviousVersion *string
}

const DefaultWebhookBody = `{
  "event": "new_release",
  "owner": "{owner}",
  "repo": "{repo}",
  "repo_full": "{repo_full}",
  "latest_ver": "{latest_ver}",
  "local_ver": "{local_ver}",
  "release_url": "{release_url}",
  "timestamp": "{timestamp}"
}`

const defaultMdBody = `- **{repo_full}:** *{local_ver}* **→ [{latest_ver}]({release_url})**`

const DefaultNtfyBody = defaultMdBody
const DefaultVocechatBody = defaultMdBody
const DefaultServerchanTitle = `New Release: {repo_full}`
const DefaultServerchanBody = defaultMdBody

var serverchanEndpoint = func(uid string) string {
	return fmt.Sprintf("https://%s.max.ft07.com/v1/send", uid)
}

var serverchanSendKeyPattern = regexp.MustCompile(`^scx-(\d+)-.+$`)

type Service struct {
	store *store.Store
	http  *http.Client
}

func New(st *store.Store) *Service {
	return &Service{
		store: st,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func renderTemplate(template string, payload Payload) string {
	owner := payload.Repo.Owner
	repo := payload.Repo.Repo
	repoFull := owner + "/" + repo

	localVer := "N/A"
	if payload.PreviousVersion != nil && *payload.PreviousVersion != "" {
		localVer = *payload.PreviousVersion
	}
	releaseURL := ""
	if payload.Repo.LatestVersionURL != nil {
		releaseURL = *payload.Repo.LatestVersionURL
	}

	result := template
	result = strings.ReplaceAll(result, "{owner}", owner)
	result = strings.ReplaceAll(result, "{repo}", repo)
	result = strings.ReplaceAll(result, "{repo_full}", repoFull)
	result = strings.ReplaceAll(result, "{latest_ver}", payload.NewVersion)
	result = strings.ReplaceAll(result, "{local_ver}", localVer)
	result = strings.ReplaceAll(result, "{release_url}", releaseURL)
	result = strings.ReplaceAll(result, "{timestamp}", nowISO())
	return result
}

func parseHeaders(headersStr string) map[string]string {
	headers := make(map[string]string)
	if headersStr == "" {
		return headers
	}
	for _, line := range strings.Split(headersStr, "\n") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		if key == "" {
			continue
		}
		headers[key] = strings.TrimSpace(line[idx+1:])
	}
	return headers
}

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

func encodeBodyParams(body string) url.Values {
	params := url.Values{}
	var parsed any
	if err := json.Unmarshal([]byte(body), &parsed); err == nil {
		switch v := parsed.(type) {
		case map[string]any:
			for k, item := range v {
				params.Set(k, jsString(item))
			}
			return params
		case []any:
			for i, item := range v {
				params.Set(strconv.Itoa(i), jsString(item))
			}
			return params
		}
	}
	params.Set("message", body)
	return params
}

func (s *Service) sendRequest(ctx context.Context, rawURL, method string, headers map[string]string, body string) error {
	method = strings.ToUpper(method)
	target := rawURL
	var bodyReader io.Reader

	switch method {
	case "POST", "PUT", "PATCH":
		bodyReader = strings.NewReader(body)
	case "GET":
		if body != "" {
			params := encodeBodyParams(body)
			separator := "?"
			if strings.Contains(rawURL, "?") {
				separator = "&"
			}
			target = rawURL + separator + params.Encode()
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return fmt.Errorf("Network error: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("Network error: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		statusText := http.StatusText(resp.StatusCode)
		if idx := strings.IndexByte(resp.Status, ' '); idx >= 0 {
			statusText = resp.Status[idx+1:]
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, statusText)
	}
	return nil
}

func (s *Service) sendWebhook(ctx context.Context, config map[string]string, payload Payload) error {
	method := strings.ToUpper(config["webhook_method"])
	if method == "" {
		method = "POST"
	}
	headers := parseHeaders(config["webhook_headers"])
	bodyTemplate := config["webhook_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultWebhookBody
	}
	body := renderTemplate(bodyTemplate, payload)

	if _, ok := headers["Content-Type"]; !ok && (method == "POST" || method == "PUT" || method == "PATCH") {
		headers["Content-Type"] = "application/json"
	}
	return s.sendRequest(ctx, config["webhook_url"], method, headers, body)
}

func (s *Service) sendNtfy(ctx context.Context, config map[string]string, payload Payload) error {
	baseURL := strings.TrimRight(config["ntfy_url"], "/")
	topic := config["ntfy_topic"]
	method := strings.ToUpper(config["ntfy_method"])
	if method == "" {
		method = "POST"
	}
	headers := parseHeaders(config["ntfy_headers"])
	bodyTemplate := config["ntfy_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultNtfyBody
	}

	url := baseURL + "/" + topic
	body := renderTemplate(bodyTemplate, payload)

	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "text/plain; charset=utf-8"
	}
	if _, ok := headers["Title"]; !ok {
		headers["Title"] = "New Release"
	}
	if _, ok := headers["Click"]; !ok && payload.Repo.LatestVersionURL != nil && *payload.Repo.LatestVersionURL != "" {
		headers["Click"] = *payload.Repo.LatestVersionURL
	}
	if _, ok := headers["Markdown"]; !ok {
		headers["Markdown"] = "yes"
	}
	if _, ok := headers["Tags"]; !ok {
		headers["Tags"] = "rocket"
	}
	return s.sendRequest(ctx, url, method, headers, body)
}

func vocechatURL(config map[string]string) (string, error) {
	baseURL := strings.TrimRight(config["vocechat_url"], "/")
	targetType := config["vocechat_target_type"]
	if targetType == "" {
		targetType = "channel"
	}
	channelID := config["vocechat_channel"]
	userID := config["vocechat_user"]

	if targetType == "user" && userID != "" {
		return baseURL + "/api/bot/send_to_user/" + userID, nil
	}
	if channelID != "" {
		return baseURL + "/api/bot/send_to_group/" + channelID, nil
	}
	return "", errors.New("VoceChat target not configured: set either vocechat_channel or vocechat_user")
}

func (s *Service) sendVocechat(ctx context.Context, config map[string]string, payload Payload) error {
	headers := parseHeaders(config["vocechat_headers"])
	bodyTemplate := config["vocechat_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultVocechatBody
	}

	targetURL, err := vocechatURL(config)
	if err != nil {
		return err
	}
	message := renderTemplate(bodyTemplate, payload)

	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "text/markdown"
	}
	if _, ok := headers["x-api-key"]; !ok {
		headers["x-api-key"] = config["vocechat_token"]
	}
	return s.sendRequest(ctx, targetURL, "POST", headers, message)
}

func vocechatConfigured(config map[string]string) bool {
	if config["vocechat_url"] == "" || config["vocechat_token"] == "" {
		return false
	}
	if config["vocechat_target_type"] == "user" {
		return config["vocechat_user"] != ""
	}
	return config["vocechat_channel"] != ""
}

func serverchanConfigured(config map[string]string) bool {
	return strings.TrimSpace(config["serverchan_sendkey"]) != ""
}

func parseServerchanKey(sendKey string) (string, string, error) {
	key := strings.TrimSpace(sendKey)
	matches := serverchanSendKeyPattern.FindStringSubmatch(key)
	if len(matches) < 2 {
		return "", "", errors.New("Invalid SendKey format: expected scx-<uid>-<key>")
	}
	return matches[1], key, nil
}

func retryAfterDelay(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			return 0, false
		}
		return time.Duration(seconds) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		delay := time.Until(t)
		if delay < 0 {
			delay = 0
		}
		return delay, true
	}
	return 0, false
}

func extractServerchanError(body []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	for _, key := range []string{"code", "error", "message"} {
		value, ok := payload[key]
		if !ok {
			continue
		}
		switch v := value.(type) {
		case string:
			if v != "" {
				return v
			}
		case map[string]any:
			for _, nestedKey := range []string{"code", "message", "error"} {
				if s, ok := v[nestedKey].(string); ok && s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func (s *Service) postServerchan(ctx context.Context, sendKey, title, desp, tags string) error {
	uid, key, err := parseServerchanKey(sendKey)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"title": title,
		"desp":  desp,
	}
	if strings.TrimSpace(tags) != "" {
		payload["tags"] = strings.TrimSpace(tags)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	endpoint := serverchanEndpoint(uid)
	for attempt := 0; attempt < 2; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(data))
		if err != nil {
			cancel()
			return fmt.Errorf("Network error: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "version-monitor")

		resp, err := s.http.Do(req)
		if err != nil {
			cancel()
			return fmt.Errorf("Network error: %v", err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		requestID := resp.Header.Get("X-Request-ID")
		cancel()

		if readErr != nil {
			return fmt.Errorf("Network error: %v", readErr)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			if wait, ok := retryAfterDelay(resp.Header.Get("Retry-After")); ok && wait <= 10*time.Second {
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case <-timer.C:
					continue
				}
			}
		}

		detail := extractServerchanError(body)
		if detail == "" {
			detail = http.StatusText(resp.StatusCode)
			if idx := strings.IndexByte(resp.Status, ' '); idx >= 0 {
				detail = resp.Status[idx+1:]
			}
		}
		if requestID != "" {
			return fmt.Errorf("HTTP %d: %s (request_id: %s)", resp.StatusCode, detail, requestID)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, detail)
	}
	return errors.New("ServerChan request failed")
}

func (s *Service) sendServerchan(ctx context.Context, config map[string]string, payload Payload) error {
	titleTemplate := config["serverchan_title"]
	if titleTemplate == "" {
		titleTemplate = DefaultServerchanTitle
	}
	bodyTemplate := config["serverchan_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultServerchanBody
	}
	title := renderTemplate(titleTemplate, payload)
	desp := renderTemplate(bodyTemplate, payload)
	return s.postServerchan(ctx, config["serverchan_sendkey"], title, desp, config["serverchan_tags"])
}

func (s *Service) sendBatchServerchan(ctx context.Context, config map[string]string, payloads []Payload) error {
	bodyTemplate := config["serverchan_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultServerchanBody
	}
	rendered := make([]string, 0, len(payloads))
	for _, payload := range payloads {
		rendered = append(rendered, renderTemplate(bodyTemplate, payload))
	}
	title := fmt.Sprintf("New Releases (%d repos)", len(payloads))
	desp := strings.Join(rendered, "\n\n")
	return s.postServerchan(ctx, config["serverchan_sendkey"], title, desp, config["serverchan_tags"])
}

func (s *Service) SendNotification(payload Payload) {
	config, err := s.store.GetAllSettings()
	if err != nil {
		log.Printf("Failed to load settings for notification: %v", err)
		return
	}

	ctx := context.Background()
	var wg sync.WaitGroup
	run := func(name string, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				log.Printf("%s notification error: %v", name, err)
			}
		}()
	}

	if config["webhook_enabled"] == "true" && config["webhook_url"] != "" {
		run("Webhook", func() error { return s.sendWebhook(ctx, config, payload) })
	}
	if config["ntfy_enabled"] == "true" && config["ntfy_url"] != "" && config["ntfy_topic"] != "" {
		run("ntfy", func() error { return s.sendNtfy(ctx, config, payload) })
	}
	if config["vocechat_enabled"] == "true" && vocechatConfigured(config) {
		run("VoceChat", func() error { return s.sendVocechat(ctx, config, payload) })
	}
	if config["serverchan_enabled"] == "true" && serverchanConfigured(config) {
		run("ServerChan", func() error { return s.sendServerchan(ctx, config, payload) })
	}
	wg.Wait()
}

func (s *Service) SendBatchNotification(payloads []Payload) {
	if len(payloads) == 0 {
		return
	}
	if len(payloads) == 1 {
		s.SendNotification(payloads[0])
		return
	}

	config, err := s.store.GetAllSettings()
	if err != nil {
		log.Printf("Failed to load settings for notification: %v", err)
		return
	}

	ctx := context.Background()
	var wg sync.WaitGroup
	run := func(name string, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				log.Printf("%s notification error: %v", name, err)
			}
		}()
	}

	if config["webhook_enabled"] == "true" && config["webhook_url"] != "" {
		run("Webhook", func() error { return s.sendBatchWebhook(ctx, config, payloads) })
	}
	if config["ntfy_enabled"] == "true" && config["ntfy_url"] != "" && config["ntfy_topic"] != "" {
		run("ntfy", func() error { return s.sendBatchNtfy(ctx, config, payloads) })
	}
	if config["vocechat_enabled"] == "true" && vocechatConfigured(config) {
		run("VoceChat", func() error { return s.sendBatchVocechat(ctx, config, payloads) })
	}
	if config["serverchan_enabled"] == "true" && serverchanConfigured(config) {
		run("ServerChan", func() error { return s.sendBatchServerchan(ctx, config, payloads) })
	}
	wg.Wait()
}

func (s *Service) sendBatchWebhook(ctx context.Context, config map[string]string, payloads []Payload) error {
	method := strings.ToUpper(config["webhook_method"])
	if method == "" {
		method = "POST"
	}
	headers := parseHeaders(config["webhook_headers"])
	bodyTemplate := config["webhook_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultWebhookBody
	}

	batchBody := make([]any, 0, len(payloads))
	for _, payload := range payloads {
		body := renderTemplate(bodyTemplate, payload)
		var parsed any
		if err := json.Unmarshal([]byte(body), &parsed); err != nil {
			return fmt.Errorf("invalid webhook body JSON: %w", err)
		}
		batchBody = append(batchBody, parsed)
	}

	if _, ok := headers["Content-Type"]; !ok && (method == "POST" || method == "PUT" || method == "PATCH") {
		headers["Content-Type"] = "application/json"
	}
	data, err := json.Marshal(batchBody)
	if err != nil {
		return err
	}
	return s.sendRequest(ctx, config["webhook_url"], method, headers, string(data))
}

func (s *Service) sendBatchNtfy(ctx context.Context, config map[string]string, payloads []Payload) error {
	baseURL := strings.TrimRight(config["ntfy_url"], "/")
	topic := config["ntfy_topic"]
	method := strings.ToUpper(config["ntfy_method"])
	if method == "" {
		method = "POST"
	}
	headers := parseHeaders(config["ntfy_headers"])
	bodyTemplate := config["ntfy_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultNtfyBody
	}

	url := baseURL + "/" + topic
	rendered := make([]string, 0, len(payloads))
	for _, payload := range payloads {
		rendered = append(rendered, renderTemplate(bodyTemplate, payload))
	}
	batchBody := strings.Join(rendered, "\n\n")

	if _, ok := headers["Title"]; !ok {
		headers["Title"] = fmt.Sprintf("New Releases (%d repos)", len(payloads))
	}
	if _, ok := headers["Click"]; !ok && payloads[0].Repo.LatestVersionURL != nil && *payloads[0].Repo.LatestVersionURL != "" {
		headers["Click"] = *payloads[0].Repo.LatestVersionURL
	}
	if _, ok := headers["Markdown"]; !ok {
		headers["Markdown"] = "yes"
	}
	if _, ok := headers["Tags"]; !ok {
		headers["Tags"] = "rocket"
	}
	return s.sendRequest(ctx, url, method, headers, batchBody)
}

func (s *Service) sendBatchVocechat(ctx context.Context, config map[string]string, payloads []Payload) error {
	headers := parseHeaders(config["vocechat_headers"])
	bodyTemplate := config["vocechat_body"]
	if bodyTemplate == "" {
		bodyTemplate = DefaultVocechatBody
	}

	targetURL, err := vocechatURL(config)
	if err != nil {
		return err
	}

	rendered := make([]string, 0, len(payloads))
	for _, payload := range payloads {
		rendered = append(rendered, renderTemplate(bodyTemplate, payload))
	}
	batchMessage := "🚀 **New Release**\n" + strings.Join(rendered, "\n\n")

	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "text/markdown"
	}
	if _, ok := headers["x-api-key"]; !ok {
		headers["x-api-key"] = config["vocechat_token"]
	}
	return s.sendRequest(ctx, targetURL, "POST", headers, batchMessage)
}

func (s *Service) SendTestNotification(channel string, templates map[string]string) (bool, []string) {
	now := nowISO()
	strPtr := func(v string) *string { return &v }
	testPayload := Payload{
		Repo: store.Repository{
			ID:                       0,
			Owner:                    "test-owner",
			Repo:                     "test-repo",
			Description:              strPtr("Test repository"),
			HTMLURL:                  strPtr("https://github.com/test-owner/test-repo"),
			IsActive:                 true,
			UseGlobalCron:            true,
			CronExpression:           strPtr("0 */6 * * *"),
			LocalVersion:             strPtr("v1.0.0"),
			LatestVersion:            strPtr("v2.0.0"),
			LatestVersionURL:         strPtr("https://github.com/test-owner/test-repo/releases/tag/v2.0.0"),
			HasUpdate:                true,
			LastCheckedAt:            strPtr(now),
			LatestReleasePublishedAt: strPtr(now),
			CreatedAt:                strPtr(now),
			UpdatedAt:                strPtr(now),
		},
		NewVersion:      "v2.0.0",
		PreviousVersion: strPtr("v1.0.0"),
	}

	config, err := s.store.GetAllSettings()
	if err != nil {
		return false, []string{fmt.Sprintf("Failed to load settings: %v", err)}
	}

	if templates != nil {
		if v := templates["webhook_body"]; v != "" {
			config["webhook_body"] = v
		}
		if v := templates["ntfy_body"]; v != "" {
			config["ntfy_body"] = v
		}
		if v := templates["vocechat_body"]; v != "" {
			config["vocechat_body"] = v
		}
		if v := templates["serverchan_title"]; v != "" {
			config["serverchan_title"] = v
		}
		if v := templates["serverchan_body"]; v != "" {
			config["serverchan_body"] = v
		}
	}

	shouldTest := func(ch string) bool {
		return channel == "" || channel == ch
	}

	ctx := context.Background()
	var mu sync.Mutex
	errs := make([]string, 0)
	started := 0
	var wg sync.WaitGroup
	run := func(prefix string, fn func() error) {
		started++
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				mu.Lock()
				errs = append(errs, prefix+": "+err.Error())
				mu.Unlock()
			}
		}()
	}

	if shouldTest("webhook") && config["webhook_enabled"] == "true" && config["webhook_url"] != "" {
		run("Webhook", func() error { return s.sendWebhook(ctx, config, testPayload) })
	}
	if shouldTest("ntfy") && config["ntfy_enabled"] == "true" && config["ntfy_url"] != "" && config["ntfy_topic"] != "" {
		run("ntfy", func() error { return s.sendNtfy(ctx, config, testPayload) })
	}
	if shouldTest("vocechat") && config["vocechat_enabled"] == "true" && vocechatConfigured(config) {
		run("VoceChat", func() error { return s.sendVocechat(ctx, config, testPayload) })
	}
	if shouldTest("serverchan") && config["serverchan_enabled"] == "true" && serverchanConfigured(config) {
		run("ServerChan", func() error { return s.sendServerchan(ctx, config, testPayload) })
	}

	wg.Wait()

	if started == 0 {
		return false, []string{"No notification channels configured"}
	}
	return len(errs) == 0, errs
}
