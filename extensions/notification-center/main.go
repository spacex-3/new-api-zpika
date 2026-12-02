package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	token := os.Getenv("NOTIFY_ADMIN_TOKEN")
	if len(token) < 32 || len(token) > 256 {
		return errors.New("NOTIFY_ADMIN_TOKEN must contain at least 32 characters")
	}
	origin, err := url.Parse(os.Getenv("NOTIFY_PUBLIC_URL"))
	if err != nil || origin.Host == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" && origin.Path != "/" {
		return errors.New("NOTIFY_PUBLIC_URL must be the external origin without a path")
	}
	if origin.Scheme != "https" && !(origin.Scheme == "http" && (origin.Hostname() == "127.0.0.1" || origin.Hostname() == "localhost")) {
		return errors.New("HTTPS is required except on localhost")
	}
	origin.Path = ""
	targets, err := parseTargets(os.Getenv("NOTIFY_BARK_TARGETS"))
	if err != nil {
		return err
	}
	dialect, dsn := os.Getenv("NOTIFY_SOURCE_DIALECT"), os.Getenv("NOTIFY_SOURCE_DSN")
	logDialect, logDSN := os.Getenv("NOTIFY_LOG_DIALECT"), os.Getenv("NOTIFY_LOG_DSN")
	if (logDialect == "") != (logDSN == "") {
		return errors.New("configure both NOTIFY_LOG_DIALECT and NOTIFY_LOG_DSN, or neither")
	}
	if logDialect == "" {
		logDialect = dialect
		logDSN = dsn
	}
	statePath := os.Getenv("NOTIFY_STATE_PATH")
	if statePath == "" {
		statePath = "/data/notification-state.json"
	}
	sqlitePaths := []string{}
	if dialect == "sqlite" {
		sqlitePaths = append(sqlitePaths, dsn)
	}
	if logDialect == "sqlite" {
		sqlitePaths = append(sqlitePaths, logDSN)
	}
	if err := validateStateIsolation(statePath, sqlitePaths...); err != nil {
		return err
	}
	mainDB, err := openSource(dialect, dsn)
	if err != nil {
		return err
	}
	defer mainDB.db.Close()
	logDB, err := openSource(logDialect, logDSN)
	if err != nil {
		return err
	}
	defer logDB.db.Close()
	store, err := openStore(statePath)
	if err != nil {
		return errors.New("notification state unavailable or already in use")
	}
	defer store.Close()
	if err := validateRules(store.state.Rules, targets); err != nil {
		return err
	}
	interval := 30
	if value := os.Getenv("NOTIFY_POLL_SECONDS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 15 || n > 300 {
			return errors.New("NOTIFY_POLL_SECONDS must be between 15 and 300")
		}
		interval = n
	}
	engine := &Engine{store: store, main: mainDB, logs: logDB, targets: targets, sender: BarkSender{}, interval: time.Duration(interval) * time.Second}
	assets := os.Getenv("NOTIFY_ASSETS")
	if assets == "" {
		assets = "/app/ui"
	}
	if _, err := os.Stat(filepath.Join(assets, "index.html")); err != nil {
		return errors.New("notification UI build is missing")
	}
	address := os.Getenv("NOTIFY_LISTEN")
	if address == "" {
		address = "127.0.0.1:8089"
	}
	server := &http.Server{Addr: address, Handler: &Server{engine: engine, tokenHash: sha256.Sum256([]byte(token)), origin: origin.String(), assets: assets}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		nextPoll := time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				// A slow read or Bark response can leave an old ticker timestamp
				// queued. Evaluate windows and retries against the actual time.
				now := time.Now()
				if err := engine.process(ctx, now); err != nil {
					log.Print("notification processing paused; state or source unavailable")
				}
				if !now.Before(nextPoll) {
					if err := engine.poll(ctx, now); err != nil {
						log.Print("notification polling paused; state could not be saved")
					}
					nextPoll = now.Add(engine.interval)
				}
				if err := engine.deliver(ctx, now); err != nil {
					log.Print("notification delivery paused; local state unavailable")
				}
			}
		}
	}()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Print("notification center started; source access is read-only")
	err = server.ListenAndServe()
	cancel()
	<-done
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.New("notification HTTP server failed")
	}
	return nil
}
