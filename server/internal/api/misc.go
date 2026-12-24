package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (a *API) handleAbout(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "en"
	}
	key := "en"
	if lang == "zh" {
		key = "zh"
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": a.getReadme(key)})
}

func (a *API) getReadme(key string) string {
	a.readmeMu.Lock()
	if content, ok := a.readmeCache[key]; ok {
		a.readmeMu.Unlock()
		return content
	}
	a.readmeMu.Unlock()

	filename := "README.md"
	fallback := "# No content available"
	if key == "zh" {
		filename = "README.zh.md"
		fallback = "# 暂无内容"
	}

	for _, dir := range a.readmeDirs {
		content, err := os.ReadFile(filepath.Join(dir, filename))
		if err == nil {
			text := string(content)
			a.readmeMu.Lock()
			a.readmeCache[key] = text
			a.readmeMu.Unlock()
			return text
		}
	}
	return fallback
}

func (a *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "running",
		"version":   a.version,
		"timestamp": nowISO(),
	})
}

func (a *API) handleLatestVersion(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://api.github.com/repos/pdone/version-monitor/releases/latest", nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"version": ""})
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "version-monitor")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"version": ""})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, http.StatusOK, map[string]string{"version": ""})
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"version": ""})
		return
	}
	var data struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"version": ""})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": strings.TrimPrefix(data.TagName, "v")})
}

func (a *API) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not Found"})
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	if a.clientDistDir == "" {
		http.NotFound(w, r)
		return
	}

	cleanPath := path.Clean("/" + r.URL.Path)
	filePath := filepath.Join(a.clientDistDir, filepath.FromSlash(cleanPath))
	if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
		http.ServeFile(w, r, filePath)
		return
	}
	http.ServeFile(w, r, filepath.Join(a.clientDistDir, "index.html"))
}
