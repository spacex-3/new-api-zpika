package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"
)

type Session struct{ Created, LastSeen int64 }

// Sessions are local to this process: restart/credential rotation revokes all.
// The bootstrap secret is accepted only for login, never as an API session.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	if s.sessions == nil {
		s.sessions = map[[32]byte]Session{}
	}
	for key, session := range s.sessions {
		if now-session.LastSeen >= 1800 || now-session.Created >= 28800 {
			delete(s.sessions, key)
		}
	}
	cookieName := "notify_session"
	secure := strings.HasPrefix(s.origin, "https://")
	if secure {
		cookieName = "__Host-notify_session"
	}
	cookie, err := r.Cookie(cookieName)
	key := [32]byte{}
	if err == nil {
		key = sha256.Sum256([]byte(cookie.Value))
	}
	if r.URL.Path == "/api/login" && r.Method == http.MethodPost {
		if now-s.failedAt >= 60 {
			s.failedAt = now
			s.failures = 0
		}
		if s.failures >= 20 {
			w.Header().Set("Retry-After", "60")
			respond(w, 429, map[string]string{"error": "Too many attempts"})
			return false
		}
		header := r.Header.Get("Authorization")
		hash := sha256.Sum256([]byte(strings.TrimPrefix(header, "Bearer ")))
		if !strings.HasPrefix(header, "Bearer ") || subtle.ConstantTimeCompare(hash[:], s.tokenHash[:]) != 1 {
			s.failures++
			if s.failures == 1 || s.failures == 20 {
				log.Print("notification administrator login rejected")
			}
			respond(w, 401, map[string]string{"error": "Unauthorized"})
			return false
		}
		if len(s.sessions) >= 32 {
			respond(w, 429, map[string]string{"error": "Too many active sessions"})
			return false
		}
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			respond(w, 503, map[string]string{"error": "Session unavailable"})
			return false
		}
		value := hex.EncodeToString(random)
		delete(s.sessions, key)
		s.sessions[sha256.Sum256([]byte(value))] = Session{Created: now, LastSeen: now}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 28800})
		log.Print("notification administrator session created")
		respond(w, 200, map[string]bool{"success": true})
		return false
	}
	session, ok := s.sessions[key]
	if !ok {
		respond(w, 401, map[string]string{"error": "Unauthorized"})
		return false
	}
	if r.URL.Path == "/api/logout" && r.Method == http.MethodPost {
		delete(s.sessions, key)
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		log.Print("notification administrator session revoked")
		respond(w, 200, map[string]bool{"success": true})
		return false
	}
	session.LastSeen = now
	s.sessions[key] = session
	return true
}
