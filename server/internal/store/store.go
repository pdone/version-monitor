package store

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("Repository not found")

type Repository struct {
	ID                       int64   `json:"id"`
	Owner                    string  `json:"owner"`
	Repo                     string  `json:"repo"`
	Description              *string `json:"description"`
	HTMLURL                  *string `json:"htmlUrl"`
	IsActive                 bool    `json:"isActive"`
	UseGlobalCron            bool    `json:"useGlobalCron"`
	CronExpression           *string `json:"cronExpression"`
	LocalVersion             *string `json:"localVersion"`
	LatestVersion            *string `json:"latestVersion"`
	LatestVersionURL         *string `json:"latestVersionUrl"`
	HasUpdate                bool    `json:"hasUpdate"`
	LastCheckedAt            *string `json:"lastCheckedAt"`
	LatestReleasePublishedAt *string `json:"latestReleasePublishedAt"`
	CreatedAt                *string `json:"createdAt"`
	UpdatedAt                *string `json:"updatedAt"`
}

type NewRepo struct {
	Owner                    string
	Repo                     string
	Description              *string
	HTMLURL                  *string
	UseGlobalCron            bool
	CronExpression           string
	LocalVersion             *string
	LatestVersion            *string
	LatestVersionURL         *string
	LatestReleasePublishedAt *string
	LastCheckedAt            *string
}

type RepoUpdate struct {
	IsActive       *bool
	UseGlobalCron  *bool
	CronExpression *string
	LocalVersion   *string
}

type Store struct {
	db *sql.DB
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(dataDir, "version-monitor.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	var mode string
	if err := db.QueryRow("PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Initialize() error {
	_, err := s.db.Exec(`
    CREATE TABLE IF NOT EXISTS repositories (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      owner TEXT NOT NULL,
      repo TEXT NOT NULL,
      description TEXT,
      html_url TEXT,
      is_active INTEGER DEFAULT 1,
      use_global_cron INTEGER DEFAULT 1,
      cron_expression TEXT DEFAULT '0 */6 * * *',
      local_version TEXT,
      latest_version TEXT,
      latest_version_url TEXT,
      has_update INTEGER DEFAULT 0,
      last_checked_at TEXT,
      latest_release_published_at TEXT,
      created_at TEXT DEFAULT CURRENT_TIMESTAMP,
      updated_at TEXT DEFAULT CURRENT_TIMESTAMP,
      UNIQUE(owner, repo)
    );

    CREATE TABLE IF NOT EXISTS settings (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      key TEXT NOT NULL UNIQUE,
      value TEXT,
      description TEXT
    );
  `)
	if err != nil {
		return err
	}

	hasUseGlobalCron, err := columnExists(s.db, "repositories", "use_global_cron")
	if err != nil {
		return err
	}
	if !hasUseGlobalCron {
		if _, err := s.db.Exec(`ALTER TABLE repositories ADD COLUMN use_global_cron INTEGER DEFAULT 1`); err != nil {
			return err
		}
		log.Printf("Migration: added use_global_cron column")
	}

	hasLatestReleasePublishedAt, err := columnExists(s.db, "repositories", "latest_release_published_at")
	if err != nil {
		return err
	}
	if !hasLatestReleasePublishedAt {
		if _, err := s.db.Exec(`ALTER TABLE repositories ADD COLUMN latest_release_published_at TEXT`); err != nil {
			return err
		}
		log.Printf("Migration: added latest_release_published_at column")
	}

	defaultSettings := []struct {
		Key         string
		Value       string
		Description string
	}{
		{Key: "github_token", Value: "", Description: "GitHub Personal Access Token (optional)"},
		{Key: "webhook_url", Value: "", Description: "Webhook URL for notifications"},
		{Key: "webhook_method", Value: "POST", Description: "Webhook request method (GET/POST)"},
		{Key: "webhook_headers", Value: "", Description: "Webhook request headers (Key: Value per line)"},
		{Key: "webhook_body", Value: "", Description: "Webhook request body template"},
		{Key: "webhook_enabled", Value: "false", Description: "Whether webhook notifications are enabled"},
		{Key: "ntfy_url", Value: "", Description: "ntfy server URL"},
		{Key: "ntfy_topic", Value: "", Description: "ntfy topic"},
		{Key: "ntfy_method", Value: "POST", Description: "ntfy request method (GET/POST)"},
		{Key: "ntfy_headers", Value: "", Description: "ntfy request headers (Key: Value per line)"},
		{Key: "ntfy_body", Value: "", Description: "ntfy request body template"},
		{Key: "ntfy_enabled", Value: "false", Description: "Whether ntfy notifications are enabled"},
		{Key: "vocechat_url", Value: "", Description: "VoceChat server URL"},
		{Key: "vocechat_token", Value: "", Description: "VoceChat API token"},
		{Key: "vocechat_target_type", Value: "channel", Description: "VoceChat target type (channel/user)"},
		{Key: "vocechat_channel", Value: "", Description: "VoceChat channel ID"},
		{Key: "vocechat_user", Value: "", Description: "VoceChat user ID"},
		{Key: "vocechat_method", Value: "POST", Description: "VoceChat request method (GET/POST)"},
		{Key: "vocechat_headers", Value: "", Description: "VoceChat request headers (Key: Value per line)"},
		{Key: "vocechat_body", Value: "", Description: "VoceChat request body template"},
		{Key: "vocechat_enabled", Value: "false", Description: "Whether VoceChat notifications are enabled"},
		{Key: "serverchan_sendkey", Value: "", Description: "ServerChan Max SendKey (scx-...)"},
		{Key: "serverchan_title", Value: "", Description: "ServerChan Max title template"},
		{Key: "serverchan_body", Value: "", Description: "ServerChan Max message template"},
		{Key: "serverchan_tags", Value: "", Description: "ServerChan Max tags (separated by |)"},
		{Key: "serverchan_enabled", Value: "false", Description: "Whether ServerChan Max notifications are enabled"},
		{Key: "global_cron", Value: "0 2 * * *", Description: "Global cron expression for repositories using global schedule"},
		{Key: "access_password", Value: "", Description: "Access password for frontend authentication"},
	}

	existingSettings := map[string]string{}
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return err
		}
		existingSettings[key] = value.String
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	insertSetting, err := s.db.Prepare("INSERT OR IGNORE INTO settings (key, value, description) VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	defer insertSetting.Close()

	for _, setting := range defaultSettings {
		value := setting.Value
		// Preserve enabled state for existing installs that already configured a channel; new installs default to off.
		if strings.HasSuffix(setting.Key, "_enabled") {
			if _, exists := existingSettings[setting.Key]; !exists {
				channel := strings.TrimSuffix(setting.Key, "_enabled")
				var hasConfig bool
				switch channel {
				case "webhook":
					hasConfig = existingSettings["webhook_url"] != ""
				case "ntfy":
					hasConfig = existingSettings["ntfy_url"] != "" && existingSettings["ntfy_topic"] != ""
				case "vocechat":
					if existingSettings["vocechat_target_type"] == "user" {
						hasConfig = existingSettings["vocechat_user"] != ""
					} else {
						hasConfig = existingSettings["vocechat_channel"] != ""
					}
					hasConfig = existingSettings["vocechat_url"] != "" &&
						existingSettings["vocechat_token"] != "" && hasConfig
				case "serverchan":
					hasConfig = existingSettings["serverchan_sendkey"] != ""
				}
				if hasConfig {
					value = "true"
				}
			}
		}
		if _, err := insertSetting.Exec(setting.Key, value, setting.Description); err != nil {
			return err
		}
	}

	log.Printf("Database initialized successfully")
	return nil
}

func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func nullString(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

const repoColumns = `id, owner, repo, description, html_url, is_active, use_global_cron, cron_expression,
	local_version, latest_version, latest_version_url, has_update, last_checked_at,
	latest_release_published_at, created_at, updated_at`

func scanRepo(scanner interface{ Scan(...any) error }) (*Repository, error) {
	var r Repository
	var description, htmlURL, cronExpression, localVersion, latestVersion, latestVersionURL sql.NullString
	var lastCheckedAt, latestReleasePublishedAt, createdAt, updatedAt sql.NullString
	var isActive, useGlobalCron, hasUpdate sql.NullInt64

	err := scanner.Scan(
		&r.ID, &r.Owner, &r.Repo, &description, &htmlURL,
		&isActive, &useGlobalCron, &cronExpression,
		&localVersion, &latestVersion, &latestVersionURL, &hasUpdate,
		&lastCheckedAt, &latestReleasePublishedAt, &createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}

	r.Description = nullString(description)
	r.HTMLURL = nullString(htmlURL)
	r.IsActive = isActive.Valid && isActive.Int64 != 0
	r.UseGlobalCron = useGlobalCron.Valid && useGlobalCron.Int64 != 0
	r.CronExpression = nullString(cronExpression)
	r.LocalVersion = nullString(localVersion)
	r.LatestVersion = nullString(latestVersion)
	r.LatestVersionURL = nullString(latestVersionURL)
	r.HasUpdate = hasUpdate.Valid && hasUpdate.Int64 != 0
	r.LastCheckedAt = nullString(lastCheckedAt)
	r.LatestReleasePublishedAt = nullString(latestReleasePublishedAt)
	r.CreatedAt = nullString(createdAt)
	r.UpdatedAt = nullString(updatedAt)
	return &r, nil
}

func (s *Store) ListRepos() ([]Repository, error) {
	rows, err := s.db.Query("SELECT " + repoColumns + " FROM repositories")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	repos := make([]Repository, 0)
	for rows.Next() {
		repo, err := scanRepo(rows)
		if err != nil {
			return nil, err
		}
		repos = append(repos, *repo)
	}
	return repos, rows.Err()
}

func (s *Store) GetRepoByID(id int64) (*Repository, error) {
	row := s.db.QueryRow("SELECT "+repoColumns+" FROM repositories WHERE id = ?", id)
	repo, err := scanRepo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return repo, err
}

func (s *Store) GetRepoByOwnerRepo(owner, repo string) (*Repository, error) {
	row := s.db.QueryRow("SELECT "+repoColumns+" FROM repositories WHERE owner = ? AND repo = ?", owner, repo)
	r, err := scanRepo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func (s *Store) CreateRepo(n NewRepo) (*Repository, error) {
	res, err := s.db.Exec(`
		INSERT INTO repositories (
			owner, repo, description, html_url, use_global_cron, cron_expression,
			local_version, latest_version, latest_version_url, latest_release_published_at,
			has_update, last_checked_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		n.Owner, n.Repo, n.Description, n.HTMLURL, boolToInt(n.UseGlobalCron), n.CronExpression,
		n.LocalVersion, n.LatestVersion, n.LatestVersionURL, n.LatestReleasePublishedAt,
		n.LastCheckedAt,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetRepoByID(id)
}

func (s *Store) UpdateRepo(id int64, u RepoUpdate, now string) (*Repository, error) {
	existing, err := s.GetRepoByID(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrNotFound
	}

	sets := []string{"updated_at = ?"}
	args := []any{now}
	if u.IsActive != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, boolToInt(*u.IsActive))
	}
	if u.UseGlobalCron != nil {
		sets = append(sets, "use_global_cron = ?")
		args = append(args, boolToInt(*u.UseGlobalCron))
	}
	if u.CronExpression != nil {
		sets = append(sets, "cron_expression = ?")
		args = append(args, *u.CronExpression)
	}
	if u.LocalVersion != nil {
		hasUpdate := existing.LatestVersion != nil && *existing.LatestVersion != "" && *u.LocalVersion != *existing.LatestVersion
		sets = append(sets, "local_version = ?", "has_update = ?")
		args = append(args, *u.LocalVersion, boolToInt(hasUpdate))
	}
	args = append(args, id)

	if _, err := s.db.Exec("UPDATE repositories SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		return nil, err
	}
	return s.GetRepoByID(id)
}

func (s *Store) DeleteRepo(id int64) error {
	existing, err := s.GetRepoByID(id)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrNotFound
	}
	_, err = s.db.Exec("DELETE FROM repositories WHERE id = ?", id)
	return err
}

func (s *Store) MarkRepoUpdated(id int64, now string) (*Repository, error) {
	existing, err := s.GetRepoByID(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrNotFound
	}
	if _, err := s.db.Exec(
		"UPDATE repositories SET local_version = latest_version, has_update = 0, updated_at = ? WHERE id = ?",
		now, id,
	); err != nil {
		return nil, err
	}
	return s.GetRepoByID(id)
}

func (s *Store) TouchChecked(id int64, now string) error {
	_, err := s.db.Exec(
		"UPDATE repositories SET last_checked_at = ?, updated_at = ? WHERE id = ?",
		now, now, id,
	)
	return err
}

func (s *Store) UpdateRelease(id int64, tagName, htmlURL string, publishedAt *string, hasUpdate bool, now string) error {
	_, err := s.db.Exec(`
		UPDATE repositories SET
			latest_version = ?,
			latest_version_url = ?,
			latest_release_published_at = ?,
			has_update = ?,
			last_checked_at = ?,
			updated_at = ?
		WHERE id = ?`,
		tagName, htmlURL, publishedAt, boolToInt(hasUpdate), now, now, id,
	)
	return err
}

func (s *Store) GetSetting(key string) (string, error) {
	var value sql.NullString
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value.String, nil
}

func (s *Store) GetAllSettings() (map[string]string, error) {
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	settingsMap := make(map[string]string)
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		settingsMap[key] = value.String
	}
	return settingsMap, rows.Err()
}

func (s *Store) UpdateSettings(updates map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for key, value := range updates {
		if _, err := stmt.Exec(key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
