// Command weather-player serves the Animal Crossing Weather Player: the web
// page, the songs in a music folder, songs uploaded through the page, and the
// weather for the hourly music.
//
// Every setting can be given as a flag or an environment variable:
//
//	-addr      ADDR             listen address (default :4664)
//	-music     MUSIC_DIR        read-only music folder (default /music)
//	-data      DATA_DIR         where uploads and app data are kept (default /data)
//	-rescan    RESCAN_INTERVAL  how often to look for new songs (default 30m, 0 = never)
//	-max-songs MAX_SONGS        most songs read from the music folder (default 3000)
//	-max-upload-mb MAX_UPLOAD_MB largest upload in one request (default 1024)
//	-uploads   UPLOADS          allow adding songs through the page (default true)
//	-log-level LOG_LEVEL        debug, info, warn or error (default info)
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/kevinplin/animal-crossing-weather-player/internal/api"
	"github.com/kevinplin/animal-crossing-weather-player/internal/library"
	"github.com/kevinplin/animal-crossing-weather-player/internal/store"
	"github.com/kevinplin/animal-crossing-weather-player/internal/weather"
)

//go:embed web
var webFiles embed.FS

var version = "dev" // set with -ldflags "-X main.version=..."

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(env(key, "")); err == nil {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(env(key, "")); err == nil {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(env(key, "")); err == nil {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", env("ADDR", ":4664"), "listen address")
	musicDir := flag.String("music", env("MUSIC_DIR", "/music"), "read-only music folder (empty for none)")
	dataDir := flag.String("data", env("DATA_DIR", "/data"), "folder for uploads and app data")
	rescan := flag.Duration("rescan", envDuration("RESCAN_INTERVAL", 30*time.Minute), "how often to rescan the music folder (0 = never)")
	maxSongs := flag.Int("max-songs", envInt("MAX_SONGS", 3000), "most songs read from the music folder")
	maxUploadMB := flag.Int("max-upload-mb", envInt("MAX_UPLOAD_MB", 1024), "largest upload request in MB")
	uploads := flag.Bool("uploads", envBool("UPLOADS", true), "allow adding songs through the page")
	logLevel := flag.String("log-level", env("LOG_LEVEL", "info"), "debug, info, warn or error")
	webDir := flag.String("web", env("WEB_DIR", ""), "serve the page from this folder instead of the built-in copy (for development)")
	healthcheck := flag.Bool("healthcheck", false, "check that a running server answers, then exit (for Docker)")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck(*addr))
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	if err := run(log, config{
		addr: *addr, musicDir: *musicDir, dataDir: *dataDir, webDir: *webDir, rescan: *rescan,
		maxSongs: *maxSongs, maxUpload: int64(*maxUploadMB) << 20, uploads: *uploads,
	}); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

type config struct {
	addr, musicDir, dataDir, webDir string
	rescan                          time.Duration
	maxSongs                        int
	maxUpload                       int64
	uploads                         bool
}

func run(log *slog.Logger, cfg config) error {
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		return fmt.Errorf("data folder: %w", err)
	}
	st, err := store.Open(filepath.Join(cfg.dataDir, "state.json"))
	if err != nil {
		return err
	}

	uploadDir := ""
	if cfg.uploads {
		uploadDir = filepath.Join(cfg.dataDir, "uploads")
		if err := checkWritable(uploadDir); err != nil {
			log.Warn("uploads turned off: the uploads folder isn't writable", "dir", uploadDir, "err", err)
			uploadDir = ""
		}
	}

	lib := library.New(library.Options{
		MusicDir: cfg.musicDir, UploadDir: uploadDir, MaxSongs: cfg.maxSongs, Store: st, Log: log,
	})

	var web fs.FS
	if cfg.webDir != "" {
		web = os.DirFS(cfg.webDir)
	} else {
		web, _ = fs.Sub(webFiles, "web")
	}

	srv := &api.Server{
		Lib: lib, Store: st, Weather: weather.New(), Web: web, Log: log,
		MaxUpload: cfg.maxUpload, Version: version,
	}
	httpSrv := &http.Server{
		Addr:              cfg.addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No read/write timeouts: uploads and audio streams can take a long time.
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Scan in the background so the page loads straight away; it shows
	// "Reading music folder…" until the first scan is done.
	go func() {
		scan := func() {
			start := time.Now()
			res, err := lib.Rescan()
			if err != nil {
				log.Error("scan failed", "err", err)
				return
			}
			stat := lib.Status()
			log.Info("library scanned", "folder_songs", stat.Count, "added", res.Added, "removed", res.Removed,
				"took", time.Since(start).Round(time.Millisecond))
		}
		scan()
		if cfg.rescan <= 0 {
			return
		}
		t := time.NewTicker(cfg.rescan)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				scan()
			}
		}
	}()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.addr, "music", cfg.musicDir, "data", cfg.dataDir,
			"uploads", uploadDir != "", "version", version)
		errc <- httpSrv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func runHealthcheck(addr string) int {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := &http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + net.JoinHostPort(host, port) + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
