package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/pdone/version-monitor/server/internal/store"
)

func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func (a *API) handleListRepos(w http.ResponseWriter, r *http.Request) {
	repos, err := a.store.ListRepos()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch repositories"})
		return
	}
	writeJSON(w, http.StatusOK, repos)
}

func (a *API) handleGetRepo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	repo, err := a.store.GetRepoByID(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch repository"})
		return
	}
	if repo == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (a *API) handleCreateRepo(w http.ResponseWriter, r *http.Request) {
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

	var issues []issue

	owner, ownerOK := obj["owner"].(string)
	if !ownerOK || owner == "" {
		issues = append(issues, issue{Path: []string{"owner"}, Message: "Invalid owner"})
	}
	repoName, repoOK := obj["repo"].(string)
	if !repoOK || repoName == "" {
		issues = append(issues, issue{Path: []string{"repo"}, Message: "Invalid repo"})
	}

	useGlobalCron := true
	if v, exists := obj["useGlobalCron"]; exists {
		b, isBool := v.(bool)
		if !isBool {
			issues = append(issues, issue{Path: []string{"useGlobalCron"}, Message: "Invalid useGlobalCron"})
		} else {
			useGlobalCron = b
		}
	}

	var cronExpression *string
	if v, exists := obj["cronExpression"]; exists {
		s, isString := v.(string)
		if !isString {
			issues = append(issues, issue{Path: []string{"cronExpression"}, Message: "Invalid cronExpression"})
		} else {
			cronExpression = &s
		}
	}

	if len(issues) > 0 {
		writeInvalidInput(w, issues)
		return
	}

	existing, err := a.store.GetRepoByOwnerRepo(owner, repoName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to add repository"})
		return
	}
	if existing != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Repository already exists"})
		return
	}

	ctx := context.Background()
	repoInfo, err := a.github.GetRepoInfo(ctx, owner, repoName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to add repository"})
		return
	}
	if repoInfo == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found on GitHub"})
		return
	}

	release, err := a.github.GetLatestRelease(ctx, owner, repoName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to add repository"})
		return
	}

	cronExpr := "0 */6 * * *"
	if cronExpression != nil && *cronExpression != "" {
		cronExpr = *cronExpression
	}

	var localVersion, latestVersion, latestVersionURL, latestReleasePublishedAt *string
	if release != nil {
		tag := release.TagName
		htmlURL := release.HTMLURL
		localVersion = &tag
		latestVersion = &tag
		latestVersionURL = &htmlURL
		latestReleasePublishedAt = release.PublishedAt
	}
	now := nowISO()
	created, err := a.store.CreateRepo(store.NewRepo{
		Owner:                    owner,
		Repo:                     repoName,
		Description:              repoInfo.Description,
		HTMLURL:                  &repoInfo.HTMLURL,
		UseGlobalCron:            useGlobalCron,
		CronExpression:           cronExpr,
		LocalVersion:             localVersion,
		LatestVersion:            latestVersion,
		LatestVersionURL:         latestVersionURL,
		LatestReleasePublishedAt: latestReleasePublishedAt,
		LastCheckedAt:            &now,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to add repository"})
		return
	}

	a.scheduler.ScheduleRepo(*created)
	writeJSON(w, http.StatusCreated, created)
}

func (a *API) handleUpdateRepo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}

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

	var issues []issue
	var update store.RepoUpdate
	hasCronExpression := false
	hasIsActive := false

	if v, exists := obj["isActive"]; exists {
		b, isBool := v.(bool)
		if !isBool {
			issues = append(issues, issue{Path: []string{"isActive"}, Message: "Invalid isActive"})
		} else {
			update.IsActive = &b
			hasIsActive = true
		}
	}
	if v, exists := obj["useGlobalCron"]; exists {
		b, isBool := v.(bool)
		if !isBool {
			issues = append(issues, issue{Path: []string{"useGlobalCron"}, Message: "Invalid useGlobalCron"})
		} else {
			update.UseGlobalCron = &b
		}
	}
	if v, exists := obj["cronExpression"]; exists {
		s, isString := v.(string)
		if !isString {
			issues = append(issues, issue{Path: []string{"cronExpression"}, Message: "Invalid cronExpression"})
		} else {
			update.CronExpression = &s
			hasCronExpression = true
		}
	}
	if v, exists := obj["localVersion"]; exists {
		s, isString := v.(string)
		if !isString {
			issues = append(issues, issue{Path: []string{"localVersion"}, Message: "Invalid localVersion"})
		} else {
			update.LocalVersion = &s
		}
	}

	if len(issues) > 0 {
		writeInvalidInput(w, issues)
		return
	}

	updated, err := a.store.UpdateRepo(id, update, nowISO())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to update repository"})
		return
	}

	if hasCronExpression || hasIsActive {
		a.scheduler.ScheduleRepo(*updated)
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *API) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	repo, err := a.store.GetRepoByID(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to delete repository"})
		return
	}
	if repo == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}

	a.scheduler.UnscheduleRepo(id)
	if err := a.store.DeleteRepo(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to delete repository"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleMarkUpdated(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	updated, err := a.store.MarkRepoUpdated(id, nowISO())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to mark repository as updated"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *API) handleCheckRepo(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	repo, err := a.scheduler.CheckRepo(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to check repository"})
		return
	}
	if repo == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Repository not found"})
		return
	}
	writeJSON(w, http.StatusOK, repo)
}
