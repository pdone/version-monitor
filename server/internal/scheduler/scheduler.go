package scheduler

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/pdone/version-monitor/server/internal/github"
	"github.com/pdone/version-monitor/server/internal/notification"
	"github.com/pdone/version-monitor/server/internal/store"
	"github.com/robfig/cron/v3"
)

type Scheduler struct {
	store        *store.Store
	github       *github.Client
	notification *notification.Service
	cron         *cron.Cron
	parser       cron.Parser
	mu           sync.Mutex
	repoEntries  map[int64]cron.EntryID
	globalEntry  cron.EntryID
	hasGlobal    bool
}

func New(st *store.Store, gh *github.Client, notif *notification.Service) *Scheduler {
	parser := cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	return &Scheduler{
		store:        st,
		github:       gh,
		notification: notif,
		cron:         cron.New(cron.WithParser(parser)),
		parser:       parser,
		repoEntries:  make(map[int64]cron.EntryID),
	}
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func (s *Scheduler) Start() {
	repos, err := s.store.ListRepos()
	if err != nil {
		log.Printf("Error loading repositories: %v", err)
	}
	s.cron.Start()

	activeCount := 0
	for _, repo := range repos {
		if repo.IsActive {
			activeCount++
		}
		s.ScheduleRepo(repo)
	}
	s.scheduleGlobalCronTask()
	log.Printf("Scheduler started with %d repositories", activeCount)
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
	s.mu.Lock()
	s.repoEntries = make(map[int64]cron.EntryID)
	s.hasGlobal = false
	s.mu.Unlock()
	log.Printf("Scheduler stopped")
}

func (s *Scheduler) RefreshGlobalCronSchedule() {
	s.scheduleGlobalCronTask()
}

func (s *Scheduler) scheduleGlobalCronTask() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasGlobal {
		s.cron.Remove(s.globalEntry)
		s.hasGlobal = false
	}

	cronExpr, err := s.store.GetSetting("global_cron")
	if err != nil {
		log.Printf("Error reading global cron expression: %v", err)
		cronExpr = ""
	}
	if cronExpr == "" {
		cronExpr = "0 2 * * *"
	}

	if _, err := s.parser.Parse(cronExpr); err != nil {
		log.Printf("Invalid global cron expression: %s", cronExpr)
		return
	}
	entryID, err := s.cron.AddFunc(cronExpr, func() {
		s.CheckGlobalCronRepos()
	})
	if err != nil {
		log.Printf("Invalid global cron expression: %s", cronExpr)
		return
	}
	s.globalEntry = entryID
	s.hasGlobal = true
	log.Printf("Global cron scheduled with: %s", cronExpr)
}

func (s *Scheduler) ScheduleRepo(repo store.Repository) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entryID, ok := s.repoEntries[repo.ID]; ok {
		s.cron.Remove(entryID)
		delete(s.repoEntries, repo.ID)
	}

	if !repo.IsActive {
		return
	}
	if repo.UseGlobalCron {
		return
	}

	cronExpr := "0 */6 * * *"
	if repo.CronExpression != nil && *repo.CronExpression != "" {
		cronExpr = *repo.CronExpression
	}
	if _, err := s.parser.Parse(cronExpr); err != nil {
		log.Printf("Invalid cron expression for repo %s/%s: %s", repo.Owner, repo.Repo, cronExpr)
		return
	}

	repoID := repo.ID
	entryID, err := s.cron.AddFunc(cronExpr, func() {
		_, _ = s.CheckRepo(repoID)
	})
	if err != nil {
		log.Printf("Invalid cron expression for repo %s/%s: %s", repo.Owner, repo.Repo, cronExpr)
		return
	}
	s.repoEntries[repo.ID] = entryID
	log.Printf("Scheduled repo %s/%s with cron: %s", repo.Owner, repo.Repo, cronExpr)
}

func (s *Scheduler) UnscheduleRepo(repoID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entryID, ok := s.repoEntries[repoID]; ok {
		s.cron.Remove(entryID)
		delete(s.repoEntries, repoID)
	}
}

func notificationPreviousVersion(repo *store.Repository, tagName string) (*string, bool) {
	lastSeen := repo.LatestVersion
	localVersion := repo.LocalVersion

	if localVersion != nil && *localVersion == tagName {
		return nil, false
	}
	if lastSeen != nil && *lastSeen != "" && *lastSeen == tagName {
		return nil, false
	}

	var previousVersion *string
	if localVersion != nil && *localVersion != "" {
		previousVersion = localVersion
	} else if lastSeen != nil && *lastSeen != "" {
		previousVersion = lastSeen
	}
	return previousVersion, true
}

func (s *Scheduler) CheckRepo(repoID int64) (*store.Repository, error) {
	repo, err := s.store.GetRepoByID(repoID)
	if err != nil {
		return nil, err
	}
	if repo == nil {
		return nil, nil
	}

	release, err := s.github.GetLatestRelease(context.Background(), repo.Owner, repo.Repo)
	if err != nil {
		log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
		if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
			log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
		}
		return repo, nil
	}

	if release == nil {
		if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
			log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
		}
		return repo, nil
	}

	hasUpdate := repo.LocalVersion != nil && *repo.LocalVersion != release.TagName
	if err := s.store.UpdateRelease(repo.ID, release.TagName, release.HTMLURL, release.PublishedAt, hasUpdate, nowISO()); err != nil {
		log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
		if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
			log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
		}
		return repo, nil
	}

	updatedRepo, err := s.store.GetRepoByID(repo.ID)
	if err != nil || updatedRepo == nil {
		if err != nil {
			log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
		}
		return repo, nil
	}

	if previous, ok := notificationPreviousVersion(repo, release.TagName); ok {
		s.notification.SendNotification(notification.Payload{
			Repo:            *updatedRepo,
			NewVersion:      release.TagName,
			PreviousVersion: previous,
		})
	}
	return updatedRepo, nil
}

func (s *Scheduler) CheckGlobalCronRepos() {
	repos, err := s.store.ListRepos()
	if err != nil {
		log.Printf("Error loading repositories: %v", err)
		return
	}

	targets := make([]store.Repository, 0)
	for _, repo := range repos {
		if repo.IsActive && repo.UseGlobalCron {
			targets = append(targets, repo)
		}
	}
	if len(targets) == 0 {
		return
	}

	notifications := make([]notification.Payload, 0)
	for _, repo := range targets {
		release, err := s.github.GetLatestRelease(context.Background(), repo.Owner, repo.Repo)
		if err != nil {
			log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
			if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
				log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
			}
			continue
		}
		if release == nil {
			if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
				log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
			}
			continue
		}

		hasUpdate := repo.LocalVersion != nil && *repo.LocalVersion != release.TagName
		if err := s.store.UpdateRelease(repo.ID, release.TagName, release.HTMLURL, release.PublishedAt, hasUpdate, nowISO()); err != nil {
			log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
			if touchErr := s.store.TouchChecked(repo.ID, nowISO()); touchErr != nil {
				log.Printf("Error updating repo %s/%s: %v", repo.Owner, repo.Repo, touchErr)
			}
			continue
		}

		updatedRepo, err := s.store.GetRepoByID(repo.ID)
		if err != nil || updatedRepo == nil {
			if err != nil {
				log.Printf("Error checking repo %s/%s: %v", repo.Owner, repo.Repo, err)
			}
			continue
		}

		if previous, ok := notificationPreviousVersion(&repo, release.TagName); ok {
			notifications = append(notifications, notification.Payload{
				Repo:            *updatedRepo,
				NewVersion:      release.TagName,
				PreviousVersion: previous,
			})
		}
	}

	if len(notifications) > 0 {
		s.notification.SendBatchNotification(notifications)
	}
}
