package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/pdone/version-monitor/server/internal/api"
	"github.com/pdone/version-monitor/server/internal/github"
	"github.com/pdone/version-monitor/server/internal/notification"
	"github.com/pdone/version-monitor/server/internal/scheduler"
	"github.com/pdone/version-monitor/server/internal/store"
)

var version = "dev"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}

	if version == "dev" {
		if v := readPackageVersion(); v != "" {
			version = v
		}
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer st.Close()

	if err := st.Initialize(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	gh := github.New(st)
	notif := notification.New(st)
	sched := scheduler.New(st, gh, notif)
	sched.Start()

	router := api.NewRouter(api.Options{
		Store:         st,
		GitHub:        gh,
		Notification:  notif,
		Scheduler:     sched,
		Version:       version,
		ReadmeDirs:    resolveReadmeDirs(),
		ClientDistDir: resolveClientDistDir(),
	})

	server := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server error: %v", err)
		}
	}()
	log.Printf("Server is running on port %s", port)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	sig := <-sigCh

	log.Printf("Received %s. Shutting down gracefully...", sig)
	sched.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Forced shutdown after timeout")
		os.Exit(1)
	}
	log.Printf("HTTP server closed")
}

func resolveReadmeDirs() []string {
	dirs := make([]string, 0, 4)
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd, filepath.Join(cwd, ".."))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, exeDir, filepath.Join(exeDir, ".."))
	}
	return dirs
}

func resolveClientDistDir() string {
	candidates := make([]string, 0, 6)
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "client", "dist"), filepath.Join(cwd, "..", "client", "dist"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "client", "dist"),
			filepath.Join(exeDir, "..", "client", "dist"),
			filepath.Join(exeDir, "..", "..", "client", "dist"),
		)
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && !info.IsDir() {
			return candidate
		}
	}
	log.Printf("Client dist directory not found; static files will not be served")
	return ""
}

func readPackageVersion() string {
	candidates := make([]string, 0, 4)
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "package.json"), filepath.Join(cwd, "..", "package.json"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "package.json"),
			filepath.Join(exeDir, "..", "package.json"),
		)
	}
	for _, candidate := range candidates {
		data, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
			return pkg.Version
		}
	}
	return ""
}
