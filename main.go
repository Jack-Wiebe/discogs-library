// Command discogs-library runs the Discogs Library: one page, one collection, LAN only.
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"discogs-library/internal/art"
	"discogs-library/internal/discogs"
	"discogs-library/internal/server"
	"discogs-library/internal/store"
)

func main() {
	// Before flag defaults are built: each flag.String evaluates its default
	// right here, so the file has to be in the environment by now.
	loadDotEnv(".env")

	var (
		addr    = flag.String("addr", ":8080", "address to listen on; reachable across the LAN")
		data    = flag.String("data", "./data", "directory holding the collection cache and cover art")
		user    = flag.String("user", envOr("DISCOGS_USER", ""), "Discogs username whose collection is displayed")
		refresh = flag.Duration("refresh", 6*time.Hour, "automatic refresh interval; 0 turns it off")
	)
	flag.Parse()

	if *user == "" {
		abs, err := filepath.Abs(".env")
		if err != nil {
			abs = ".env"
		}
		log.Fatalf("DISCOGS_USER is not set: add it to %s (see .env.example) or export it", abs)
	}

	dataDir := *data
	client := discogs.NewClient(*user)
	cached := store.New(filepath.Join(dataDir, "collection.json"))
	covers := art.New(filepath.Join(dataDir, "art"))

	mgr := server.NewManager(server.SyncFunc(client, cached, covers), server.Options{})

	// Whatever the previous run left on disk becomes the visible library at
	// once, and seeds the status endpoint before anything is fetched.
	firstRun := false
	switch snap, err := cached.Load(); {
	case err == nil:
		mgr.Prime(snap.SyncedAt, len(snap.Records))
	case errors.Is(err, fs.ErrNotExist):
		firstRun = true
	default:
		log.Printf("collection cache is unreadable, starting empty: %v", err)
	}

	srv, err := server.New(server.Config{Store: cached, Art: covers, Manager: mgr})
	if err != nil {
		log.Fatalf("build server: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if firstRun {
		mgr.Trigger(true)
		log.Printf("no cached collection yet, pulling %q", *user)
	}

	if *refresh > 0 {
		go func() {
			ticker := time.NewTicker(*refresh)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					mgr.Trigger(true)
				}
			}
		}()
	}

	go func() {
		log.Printf("Discogs library listening on %s for %q", *addr, *user)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	_ = mgr.Wait(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv fills in variables from a .env file, leaving anything already
// in the environment untouched so `DISCOGS_USER=alice go run .` still wins.
// A missing file is not an error: reading config out of the shell is the
// other supported way to run this.
func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	// TrimSpace on each line also eats the \r that Windows leaves behind.
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" || os.Getenv(key) != "" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		_ = os.Setenv(key, value)
	}
}
