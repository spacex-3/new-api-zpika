// Package taskinput keeps short-lived administrator input records outside the database.
package taskinput

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const MaxRecordBytes = 128 << 10

// Identity binds a file to one database row, including its owner and creation time.
type Identity struct {
	ID        int64  `json:"id"`
	UserID    int    `json:"user_id"`
	TaskID    string `json:"task_id"`
	Submitted int64  `json:"submitted"`
}

type Inputs struct {
	Prompt  string   `json:"prompt"`
	Images  []string `json:"images"`
	Videos  []string `json:"videos"`
	Limited bool     `json:"limited"`
}

type record struct {
	Identity Identity `json:"identity"`
	Captured int64    `json:"captured"`
	Expires  int64    `json:"expires"`
	Inputs   Inputs   `json:"inputs"`
}

type Store struct {
	root *os.Root
	Days int
}

func New(directory string, days int) (*Store, error) {
	if days < 1 || days > 30 {
		return nil, errors.New("task input retention must be between 1 and 30 days")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, errors.New("cannot create task input directory")
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("invalid task input directory")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, errors.New("cannot open task input directory")
	}
	if err = root.Chmod(".", 0700); err != nil {
		root.Close()
		return nil, errors.New("cannot protect task input directory")
	}
	return &Store{root: root, Days: days}, nil
}

func (s *Store) Close() error { return s.root.Close() }

func filename(id Identity) string {
	raw, _ := common.Marshal(id)
	return fmt.Sprintf("%x.json", sha256.Sum256(raw))
}

// Save performs a bounded atomic local write. Its caller must not fail or refund a task on error.
func (s *Store) Save(id Identity, input Inputs, now time.Time) error {
	if id.ID <= 0 || id.UserID <= 0 || id.TaskID == "" {
		return errors.New("invalid task input identity")
	}
	r := record{Identity: id, Captured: now.Unix(), Expires: now.Add(time.Duration(s.Days) * 24 * time.Hour).Unix(), Inputs: input}
	data, err := common.Marshal(r)
	if err != nil || len(data) > MaxRecordBytes {
		return errors.New("task input record exceeds size limit")
	}
	name := filename(id)
	tmp := name + "." + common.GetUUID() + ".tmp"
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("cannot write task input record")
	}
	defer s.root.Remove(tmp)
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		return errors.New("cannot write task input record")
	}
	if err = s.root.Rename(tmp, name); err != nil {
		return errors.New("cannot publish task input record")
	}
	return nil
}

func (s *Store) Read(id Identity, now time.Time) (*Inputs, error) {
	name := filename(id)
	info, err := s.root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxRecordBytes {
		return nil, errors.New("invalid task input record")
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, errors.New("cannot read task input record")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxRecordBytes+1))
	if err != nil || len(data) > MaxRecordBytes {
		return nil, errors.New("cannot read task input record")
	}
	var r record
	if common.Unmarshal(data, &r) != nil || r.Identity != id || r.Captured <= 0 || r.Expires <= r.Captured {
		return nil, errors.New("invalid task input record")
	}
	// Shortening the configured policy also applies to existing records. Extending it never revives an expired record.
	if now.Unix() >= r.Expires || now.Sub(time.Unix(r.Captured, 0)) >= time.Duration(s.Days)*24*time.Hour {
		return nil, nil
	}
	return &r.Inputs, nil
}

// Cleanup only removes this store's regular JSON files and abandoned atomic-write files.
// No recursive deletion, following symlinks, or touching media/database/log directories.
func (s *Store) Cleanup(now time.Time) error {
	dir, err := s.root.Open(".")
	if err != nil {
		return errors.New("cannot scan task inputs")
	}
	defer dir.Close()
	for {
		entries, readErr := dir.ReadDir(128)
		for _, entry := range entries {
			name := entry.Name()
			base := strings.TrimSuffix(name, ".json")
			valid := strings.HasSuffix(name, ".json") && len(base) == 64 && strings.Trim(base, "0123456789abcdef") == ""
			temporary := strings.HasSuffix(name, ".tmp") && len(name) > 70 && strings.Trim(name[:64], "0123456789abcdef") == "" && name[64:70] == ".json."
			if !valid && !temporary {
				continue
			}
			info, err := s.root.Lstat(name)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return errors.New("cannot inspect task inputs")
			}
			if !info.Mode().IsRegular() {
				continue
			}
			expired := now.Sub(info.ModTime()) >= time.Duration(s.Days)*24*time.Hour
			if temporary {
				expired = now.Sub(info.ModTime()) >= time.Hour
			}
			if !temporary && !expired {
				f, err := s.root.Open(name)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return errors.New("cannot inspect task inputs")
				}
				raw, readErr := io.ReadAll(io.LimitReader(f, MaxRecordBytes+1))
				f.Close()
				var r record
				if readErr == nil && len(raw) <= MaxRecordBytes && common.Unmarshal(raw, &r) == nil && r.Expires > 0 {
					expired = now.Unix() >= r.Expires || now.Sub(time.Unix(r.Captured, 0)) >= time.Duration(s.Days)*24*time.Hour
				}
			}
			if expired {
				if err := s.root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
					return errors.New("cannot delete expired task inputs")
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return errors.New("cannot scan task inputs")
		}
	}
}

func (s *Store) RunCleanup(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.Cleanup(time.Now()); err != nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// DefaultDirectory resolves beneath the application's data working directory in Docker.
func DefaultDirectory() string { return filepath.Join(".", "task-inputs") }
