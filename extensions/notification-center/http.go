package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Server struct {
	engine    *Engine
	tokenHash [32]byte
	origin    string
	assets    string
	mu        sync.Mutex
	failedAt  int64
	failures  int
	sessions  map[[32]byte]Session
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func decode(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return errors.New("Invalid parameters")
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		return errors.New("Invalid parameters")
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if strings.HasPrefix(s.origin, "https://") {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	}
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if r.URL.Path == "/healthz" {
		respond(w, 200, map[string]string{"status": "ok"})
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/static/") {
			http.NotFound(w, r)
			return
		}
		http.FileServer(http.Dir(s.assets)).ServeHTTP(w, r)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != s.origin {
		respond(w, 403, map[string]string{"error": "Origin rejected"})
		return
	}
	if r.Method != http.MethodGet && (r.Header.Get("Origin") != s.origin || r.Header.Get("X-Notification-Center") != "1") {
		respond(w, 403, map[string]string{"error": "Origin rejected"})
		return
	}
	if !s.authorize(w, r) {
		return
	}
	switch {
	case r.URL.Path == "/api/state" && r.Method == http.MethodGet:
		s.engine.store.mu.Lock()
		state := cloneState(s.engine.store.state)
		s.engine.store.mu.Unlock()
		targets := []map[string]string{}
		for _, target := range s.engine.targets {
			targets = append(targets, map[string]string{"id": target.ID, "name": target.Name})
		}
		specs := append([]EventSpec{}, catalog...)
		for i := range specs {
			specs[i].Fields = fieldsFor(specs[i])
		}
		respond(w, 200, map[string]any{"rules": state.Rules, "rules_version": state.RulesVersion, "catalog": specs, "sources": state.Sources, "deliveries": state.Deliveries, "pending_events": len(state.Pending), "recipients": targets, "poll_seconds": int(s.engine.interval.Seconds())})
	case r.URL.Path == "/api/rules" && r.Method == http.MethodPut:
		var body struct {
			Version int64  `json:"version"`
			Rules   []Rule `json:"rules"`
		}
		if err := decode(w, r, &body); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := s.engine.updateRules(body.Rules, body.Version, time.Now()); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		respond(w, 200, map[string]bool{"success": true})
	case r.URL.Path == "/api/test" && r.Method == http.MethodPost:
		var body struct {
			Target string `json:"target"`
		}
		if err := decode(w, r, &body); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if _, ok := s.engine.targets[body.Target]; !ok {
			respond(w, 400, map[string]string{"error": "Unknown notification recipient"})
			return
		}
		s.engine.store.mu.Lock()
		defer s.engine.store.mu.Unlock()
		next := cloneState(s.engine.store.state)
		now := time.Now().Unix()
		for _, d := range next.Deliveries {
			if d.RuleID == "test" && now-d.CreatedAt < 60 {
				respond(w, 429, map[string]string{"error": "Wait one minute before another test"})
				return
			}
		}
		if pendingCount(next) >= 500 {
			respond(w, 503, map[string]string{"error": "Notification queue is full"})
			return
		}
		appendDelivery(&next, Delivery{ID: stableID("test", textNumber(now)), RuleID: "test", RuleName: "Test notification", Event: "test", Target: body.Target, Title: "Bark notification center", Body: "Encrypted test notification. new-api data was not modified.", Status: "pending", CreatedAt: now, NextAt: now})
		if err := s.engine.store.save(next); err != nil {
			respond(w, 500, map[string]string{"error": "Notification state could not be saved"})
			return
		}
		respond(w, 200, map[string]bool{"success": true})
	case r.URL.Path == "/api/retry" && r.Method == http.MethodPost:
		var body struct {
			ID string `json:"id"`
		}
		if err := decode(w, r, &body); err != nil {
			respond(w, 400, map[string]string{"error": err.Error()})
			return
		}
		s.engine.store.mu.Lock()
		defer s.engine.store.mu.Unlock()
		next := cloneState(s.engine.store.state)
		if pendingCount(next) >= 500 {
			respond(w, 503, map[string]string{"error": "Notification queue is full"})
			return
		}
		for i := range next.Deliveries {
			d := &next.Deliveries[i]
			if d.ID == body.ID && d.Status == "failed" {
				d.Status = "pending"
				d.Attempts = 0
				d.NextAt = time.Now().Unix()
				if err := s.engine.store.save(next); err != nil {
					respond(w, 500, map[string]string{"error": "Notification state could not be saved"})
					return
				}
				respond(w, 200, map[string]bool{"success": true})
				return
			}
		}
		respond(w, 400, map[string]string{"error": "Only failed deliveries can be retried"})
	default:
		respond(w, 404, map[string]string{"error": "Not found"})
	}
}

func validateStateIsolation(path string, sources ...string) error {
	stateDir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		return errors.New("state directory unavailable")
	}
	stateDir, err = filepath.EvalSymlinks(stateDir)
	if err != nil {
		return errors.New("state directory unavailable")
	}
	for _, source := range sources {
		if source == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(source)
		if err != nil {
			return errors.New("SQLite source path unavailable")
		}
		rel, err := filepath.Rel(stateDir, resolved)
		if err != nil || rel == "." || !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return errors.New("SQLite source and notification state require separate directories")
		}
	}
	return nil
}
