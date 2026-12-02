package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

type Delivery struct {
	ID        string `json:"id"`
	RuleID    string `json:"rule_id"`
	RuleName  string `json:"rule_name"`
	Event     string `json:"event"`
	Target    string `json:"target"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	Attempts  int    `json:"attempts"`
	CreatedAt int64  `json:"created_at"`
	NextAt    int64  `json:"next_at"`
}
type Cursor struct {
	ID         int64           `json:"id"`
	BaselineID int64           `json:"baseline_id"`
	Seen       map[string]bool `json:"seen"`
	Pending    map[string]Row  `json:"pending"`
}
type SourceStatus struct {
	LastSuccess int64  `json:"last_success"`
	Error       string `json:"error"`
	Rows        int    `json:"rows"`
}
type State struct {
	Version      int                       `json:"version"`
	RulesVersion int64                     `json:"rules_version"`
	Rules        []Rule                    `json:"rules"`
	Cursors      map[string]Cursor         `json:"cursors"`
	Snapshots    map[string]map[string]Row `json:"snapshots"`
	Sources      map[string]SourceStatus   `json:"sources"`
	Pending      []Event                   `json:"pending"`
	Deliveries   []Delivery                `json:"deliveries"`
	Cooldowns    map[string]int64          `json:"cooldowns"`
	Windows      map[string][]int64        `json:"windows"`
}
type Store struct {
	mu     sync.Mutex
	state  State
	path   string
	lock   *os.File
	failed bool
}

func newState() State {
	return State{Version: 1, Rules: []Rule{}, Cursors: map[string]Cursor{}, Snapshots: map[string]map[string]Row{}, Sources: map[string]SourceStatus{}, Pending: []Event{}, Deliveries: []Delivery{}, Cooldowns: map[string]int64{}, Windows: map[string][]int64{}}
}

func openStore(path string) (*Store, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("state path must be absolute")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("state file must not be a symlink")
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("another notification center owns this state file")
	}
	s := &Store{state: newState(), path: path, lock: lock}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if err != nil || len(data) > 32<<20 {
		s.Close()
		return nil, errors.New("invalid notification state size")
	}
	if err := json.Unmarshal(data, &s.state); err != nil || s.state.Version != 1 || s.state.Cursors == nil || s.state.Snapshots == nil || s.state.Sources == nil || s.state.Cooldowns == nil || s.state.Windows == nil {
		s.Close()
		return nil, errors.New("invalid notification state; refusing to reset delivery history")
	}
	return s, nil
}
func (s *Store) Close() {
	if s.lock != nil {
		_ = syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
		_ = s.lock.Close()
		s.lock = nil
	}
}

// Caller holds mu. Memory is replaced only after the entire state is durable.
func (s *Store) save(next State) error {
	if s.failed {
		return errors.New("state durability failed; restart required")
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if len(data) > 32<<20 {
		return errors.New("notification state limit exceeded")
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".notify-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, s.path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(s.path))
	if err == nil {
		err = dir.Sync()
		dir.Close()
	}
	if err != nil {
		s.failed = true
		return err
	}
	s.state = next
	return nil
}
func cloneState(s State) State {
	data, _ := json.Marshal(s)
	var result State
	_ = json.Unmarshal(data, &result)
	return result
}
func stableID(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprint(h, len(p), ":", p)
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func pendingCount(s State) int {
	n := 0
	for _, d := range s.Deliveries {
		if d.Status == "pending" {
			n++
		}
	}
	return n
}
func appendDelivery(s *State, d Delivery) {
	for _, old := range s.Deliveries {
		if old.ID == d.ID {
			return
		}
	}
	s.Deliveries = append(s.Deliveries, d)
	terminal := 0
	for i := len(s.Deliveries) - 1; i >= 0; i-- {
		if s.Deliveries[i].Status != "pending" {
			terminal++
			if terminal > 500 {
				s.Deliveries = append(s.Deliveries[:i], s.Deliveries[i+1:]...)
			}
		}
	}
}
