package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pdone/version-monitor/server/internal/store"
)

type LatestRelease struct {
	TagName      string
	Name         *string
	Body         *string
	HTMLURL      string
	PublishedAt  *string
	IsPrerelease bool
}

type RepoInfo struct {
	Description *string
	HTMLURL     string
}

type Client struct {
	store *store.Store
	http  *http.Client
}

func New(st *store.Store) *Client {
	return &Client{
		store: st,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) get(ctx context.Context, path string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com"+path, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "version-monitor")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	token, err := c.store.GetSetting("github_token")
	if err != nil {
		return nil, 0, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.StatusCode, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		statusText := http.StatusText(resp.StatusCode)
		if idx := strings.IndexByte(resp.Status, ' '); idx >= 0 {
			statusText = resp.Status[idx+1:]
		}
		return nil, resp.StatusCode, fmt.Errorf("GitHub API error: HTTP %d: %s", resp.StatusCode, statusText)
	}
	return body, resp.StatusCode, nil
}

func (c *Client) GetLatestRelease(ctx context.Context, owner, repo string) (*LatestRelease, error) {
	path := fmt.Sprintf("/repos/%s/%s/releases/latest", url.PathEscape(owner), url.PathEscape(repo))
	body, status, err := c.get(ctx, path)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}

	var data struct {
		TagName     string  `json:"tag_name"`
		Name        *string `json:"name"`
		Body        *string `json:"body"`
		HTMLURL     string  `json:"html_url"`
		PublishedAt *string `json:"published_at"`
		Prerelease  bool    `json:"prerelease"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}

	var releaseBody *string
	if data.Body != nil && *data.Body != "" {
		releaseBody = data.Body
	}
	return &LatestRelease{
		TagName:      data.TagName,
		Name:         data.Name,
		Body:         releaseBody,
		HTMLURL:      data.HTMLURL,
		PublishedAt:  data.PublishedAt,
		IsPrerelease: data.Prerelease,
	}, nil
}

func (c *Client) GetRepoInfo(ctx context.Context, owner, repo string) (*RepoInfo, error) {
	path := fmt.Sprintf("/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo))
	body, status, err := c.get(ctx, path)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}

	var data struct {
		Description *string `json:"description"`
		HTMLURL     string  `json:"html_url"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	return &RepoInfo{
		Description: data.Description,
		HTMLURL:     data.HTMLURL,
	}, nil
}
