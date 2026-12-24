package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/pdone/version-monitor/server/internal/github"
	"github.com/pdone/version-monitor/server/internal/notification"
	"github.com/pdone/version-monitor/server/internal/scheduler"
	"github.com/pdone/version-monitor/server/internal/store"
)

const AuthCookieName = "vm_auth_session"

const (
	rememberMeMaxAgeSeconds = 30 * 24 * 60 * 60
	authTokenHMACKey        = "version-monitor-auth"
)

type Options struct {
	Store         *store.Store
	GitHub        *github.Client
	Notification  *notification.Service
	Scheduler     *scheduler.Scheduler
	Version       string
	ReadmeDirs    []string
	ClientDistDir string
}

type API struct {
	store         *store.Store
	github        *github.Client
	notification  *notification.Service
	scheduler     *scheduler.Scheduler
	version       string
	readmeDirs    []string
	clientDistDir string
	httpClient    *http.Client

	readmeMu    sync.Mutex
	readmeCache map[string]string
}

type issue struct {
	Path    []string `json:"path"`
	Message string   `json:"message"`
}

func NewRouter(opts Options) http.Handler {
	a := &API{
		store:         opts.Store,
		github:        opts.GitHub,
		notification:  opts.Notification,
		scheduler:     opts.Scheduler,
		version:       opts.Version,
		readmeDirs:    opts.ReadmeDirs,
		clientDistDir: opts.ClientDistDir,
		httpClient:    &http.Client{Timeout: 30 * time.Second},
		readmeCache:   make(map[string]string),
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/auth/check", a.handleAuthCheck)
	mux.HandleFunc("POST /api/auth/verify", a.handleAuthVerify)
	mux.HandleFunc("POST /api/auth/logout", a.handleAuthLogout)

	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/repos", a.handleListRepos)
	protected.HandleFunc("GET /api/repos/{id}", a.handleGetRepo)
	protected.HandleFunc("POST /api/repos", a.handleCreateRepo)
	protected.HandleFunc("PUT /api/repos/{id}", a.handleUpdateRepo)
	protected.HandleFunc("DELETE /api/repos/{id}", a.handleDeleteRepo)
	protected.HandleFunc("POST /api/repos/{id}/mark-updated", a.handleMarkUpdated)
	protected.HandleFunc("POST /api/repos/{id}/check", a.handleCheckRepo)
	protected.HandleFunc("GET /api/settings", a.handleGetSettings)
	protected.HandleFunc("GET /api/settings/defaults", a.handleGetDefaults)
	protected.HandleFunc("PUT /api/settings", a.handleUpdateSettings)
	protected.HandleFunc("POST /api/settings/test-notification", a.handleTestNotification)
	protected.HandleFunc("GET /api/about", a.handleAbout)
	protected.HandleFunc("GET /api/status", a.handleStatus)
	protected.HandleFunc("GET /api/latest-version", a.handleLatestVersion)
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not Found"})
	})

	mux.Handle("/api/", a.requireAuth(protected))
	mux.HandleFunc("/", a.handleStatic)

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET,HEAD,PUT,PATCH,POST,DELETE")
			if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
				w.Header().Set("Access-Control-Allow-Headers", reqHeaders)
				w.Header().Add("Vary", "Access-Control-Request-Headers")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.isRequestAuthenticated(r) {
			next.ServeHTTP(w, r)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
	})
}

func (a *API) getAccessPassword() (string, error) {
	return a.store.GetSetting("access_password")
}

func createAuthToken(password string) string {
	mac := hmac.New(sha256.New, []byte(authTokenHMACKey))
	mac.Write([]byte(password))
	return hex.EncodeToString(mac.Sum(nil))
}

func safeEqualStrings(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func parseCookies(cookieHeader string) map[string]string {
	cookies := make(map[string]string)
	if cookieHeader == "" {
		return cookies
	}
	for _, part := range strings.Split(cookieHeader, ";") {
		separatorIndex := strings.Index(part, "=")
		if separatorIndex == -1 {
			continue
		}
		name := strings.TrimSpace(part[:separatorIndex])
		rawValue := strings.TrimSpace(part[separatorIndex+1:])
		if name == "" {
			continue
		}
		if decoded, err := url.PathUnescape(rawValue); err == nil {
			rawValue = decoded
		}
		cookies[name] = rawValue
	}
	return cookies
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	forwardedProto := r.Header.Get("X-Forwarded-Proto")
	if forwardedProto == "" {
		return false
	}
	first := strings.Split(forwardedProto, ",")[0]
	return strings.ToLower(strings.TrimSpace(first)) == "https"
}

func (a *API) isRequestAuthenticated(r *http.Request) bool {
	password, err := a.getAccessPassword()
	if err != nil {
		return false
	}
	return a.isAuthenticatedWithPassword(r, password)
}

func (a *API) isAuthenticatedWithPassword(r *http.Request, password string) bool {
	if password == "" {
		return true
	}
	cookies := parseCookies(strings.Join(r.Header.Values("Cookie"), "; "))
	token := cookies[AuthCookieName]
	if token == "" {
		return false
	}
	return safeEqualStrings(token, createAuthToken(password))
}

func setAuthCookie(w http.ResponseWriter, r *http.Request, password string, remember bool) {
	cookie := &http.Cookie{
		Name:     AuthCookieName,
		Value:    createAuthToken(password),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	}
	if remember {
		cookie.MaxAge = rememberMeMaxAgeSeconds
		cookie.Expires = time.Now().Add(rememberMeMaxAgeSeconds * time.Second)
	}
	http.SetCookie(w, cookie)
}

func clearAuthCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     AuthCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeInvalidInput(w http.ResponseWriter, issues []issue) {
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error":   "Invalid input",
		"details": issues,
	})
}

func readJSON(r *http.Request) (any, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
