package api

import (
	"net/http"

	"github.com/pdone/version-monitor/server/internal/notification"
)

func (a *API) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := a.store.GetAllSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch settings"})
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *API) handleGetDefaults(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"webhook_body":     notification.DefaultWebhookBody,
		"ntfy_body":        notification.DefaultNtfyBody,
		"vocechat_body":    notification.DefaultVocechatBody,
		"serverchan_title": notification.DefaultServerchanTitle,
		"serverchan_body":  notification.DefaultServerchanBody,
	})
}

func (a *API) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	raw, err := readJSON(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		writeInvalidInput(w, []issue{{Path: []string{}, Message: "Invalid input: expected object"}})
		return
	}

	updates := make(map[string]string, len(obj))
	var issues []issue
	for key, value := range obj {
		s, isString := value.(string)
		if !isString {
			issues = append(issues, issue{Path: []string{key}, Message: "Invalid input: expected string"})
			continue
		}
		updates[key] = s
	}
	if len(issues) > 0 {
		writeInvalidInput(w, issues)
		return
	}

	if err := a.store.UpdateSettings(updates); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update settings"})
		return
	}

	if _, ok := updates["global_cron"]; ok {
		a.scheduler.RefreshGlobalCronSchedule()
	}

	settings, err := a.store.GetAllSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update settings"})
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *API) handleTestNotification(w http.ResponseWriter, r *http.Request) {
	raw, err := readJSON(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		obj = map[string]any{}
	}

	channel, _ := obj["channel"].(string)
	var templates map[string]string
	if tmplRaw, exists := obj["templates"]; exists {
		if tm, isMap := tmplRaw.(map[string]any); isMap {
			templates = make(map[string]string)
			for key, value := range tm {
				if s, isString := value.(string); isString {
					templates[key] = s
				}
			}
		}
	}

	success, errs := a.notification.SendTestNotification(channel, templates)
	if success {
		writeJSON(w, http.StatusOK, map[string]string{"message": "Test notification sent successfully"})
		return
	}
	if errs == nil {
		errs = []string{}
	}
	writeJSON(w, http.StatusMultiStatus, map[string]any{
		"message": "Some notifications failed",
		"errors":  errs,
	})
}
