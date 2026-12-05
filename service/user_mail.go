package service

import (
	"bufio"
	"context"
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

// Jobs are independent files in the existing data volume, never database rows.
// Each transition is a small fsynced journal entry, not a full audience rewrite.
type UserMailRecipient struct {
	ID       int    `json:"id"`
	Email    string `json:"email"`
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	Next     int64  `json:"next"`
	Reason   string `json:"reason,omitempty"`
}
type UserMailJob struct {
	ID         string              `json:"id"`
	Owner      int                 `json:"owner"`
	Subject    string              `json:"subject"`
	Body       string              `json:"body"`
	Created    int64               `json:"created"`
	Status     string              `json:"status"`
	Skipped    int                 `json:"skipped"`
	Recipients []UserMailRecipient `json:"recipients"`
	Counts     map[string]int      `json:"counts,omitempty"`
}
type userMailEvent struct {
	Status    string             `json:"status,omitempty"`
	Index     int                `json:"index"`
	Recipient *UserMailRecipient `json:"recipient,omitempty"`
}
type userMailQueue struct {
	mu    sync.Mutex
	dir   string
	jobs  []*UserMailJob
	lock  *os.File
	fault error
}

var userMailOnce = new(sync.Once)
var userMailStore *userMailQueue
var userMailInitError error

func InitUserMail() {
	userMailOnce.Do(func() {
		if !common.IsMasterNode {
			userMailInitError = errors.New("Email jobs are available on the primary instance only")
			return
		}
		dir := os.Getenv("USER_MAIL_DIR")
		if dir == "" {
			dir = "user-mail"
		}
		userMailStore, userMailInitError = openUserMailQueue(dir)
		if userMailInitError != nil {
			common.SysError("user mail queue unavailable; ordinary requests are unaffected")
			return
		}
		go func() {
			interval := 2
			if value, err := strconv.Atoi(os.Getenv("USER_MAIL_INTERVAL_SECONDS")); err == nil {
				interval = min(60, max(1, value))
			}
			ticker := time.NewTicker(time.Duration(interval) * time.Second)
			defer ticker.Stop()
			for now := range ticker.C {
				userMailStore.deliverNext(now, sendUserMailRecipient)
			}
		}()
	})
}
func getUserMailQueue() (*userMailQueue, error) {
	InitUserMail()
	if userMailInitError != nil {
		return nil, errors.New("Email job storage is unavailable")
	}
	return userMailStore, nil
}
func openUserMailQueue(dir string) (*userMailQueue, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := lockUserMailDirectory(dir)
	if err != nil {
		return nil, err
	}
	q := &userMailQueue{dir: dir, lock: lock}
	failed := true
	defer func() {
		if failed {
			lock.Close()
		}
	}()
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) > 20 {
		return nil, errors.New("too many email jobs")
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.Size() > 4<<20 {
			return nil, errors.New("email job too large")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var job UserMailJob
		if err = common.Unmarshal(raw, &job); err != nil {
			return nil, err
		}
		if filepath.Base(path) != job.ID+".json" || strings.ContainsAny(job.ID, "/\\.") || len(job.Recipients) > 10000 {
			return nil, errors.New("invalid email job")
		}
		journal, err := os.Open(filepath.Join(dir, job.ID+".journal"))
		if err == nil {
			info, statErr := journal.Stat()
			if statErr != nil {
				journal.Close()
				return nil, statErr
			}
			if info.Size() > 64<<20 {
				journal.Close()
				return nil, errors.New("email journal too large")
			}
			scanner := bufio.NewScanner(journal)
			for scanner.Scan() {
				var event userMailEvent
				if err = common.Unmarshal(scanner.Bytes(), &event); err != nil {
					break
				}
				if err = applyUserMailEvent(&job, event); err != nil {
					break
				}
			}
			scanErr := scanner.Err()
			journal.Close()
			if err != nil {
				return nil, err
			}
			if scanErr != nil {
				return nil, scanErr
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		q.jobs = append(q.jobs, &job)
		for i, r := range job.Recipients {
			if r.Status == "sending" {
				r.Status = "uncertain"
				r.Reason = "Delivery interrupted; acceptance is unknown"
				if err = q.appendEvent(&job, userMailEvent{Index: i, Recipient: &r}); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Slice(q.jobs, func(i, j int) bool { return q.jobs[i].Created < q.jobs[j].Created })
	failed = false
	return q, nil
}
func applyUserMailEvent(job *UserMailJob, event userMailEvent) error {
	if event.Status != "" {
		job.Status = event.Status
	}
	if event.Recipient != nil {
		if event.Index < 0 || event.Index >= len(job.Recipients) {
			return errors.New("invalid email journal index")
		}
		job.Recipients[event.Index] = *event.Recipient
	}
	return nil
}
func (q *userMailQueue) appendEvent(job *UserMailJob, event userMailEvent) error {
	if q.fault != nil {
		return q.fault
	}
	raw, err := common.Marshal(event)
	if err != nil {
		return err
	}
	journalPath := filepath.Join(q.dir, job.ID+".journal")
	_, statErr := os.Stat(journalPath)
	f, err := os.OpenFile(journalPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.Write(append(raw, '\n'))
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil {
		q.fault = err
		return err
	}
	if os.IsNotExist(statErr) {
		if err := q.syncDirectory(); err != nil {
			q.fault = err
			return err
		}
	}
	return applyUserMailEvent(job, event)
}
func (q *userMailQueue) add(job *UserMailJob) error {
	if q.fault != nil {
		return q.fault
	}
	if _, err := os.Stat(filepath.Join(q.dir, job.ID+".journal")); err == nil || !os.IsNotExist(err) {
		return errors.New("Email job storage is unavailable")
	}
	if len(q.jobs) >= 20 {
		return errors.New("Delete an old email job before creating another")
	}
	raw, err := common.Marshal(job)
	if err != nil {
		return err
	}
	path := filepath.Join(q.dir, job.ID+".json")
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(path + ".tmp")
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(path+".tmp", path); err != nil {
		return err
	}
	if err = q.syncDirectory(); err != nil {
		q.fault = err
		return err
	}
	q.jobs = append(q.jobs, job)
	return nil
}
func userMailView(job *UserMailJob) UserMailJob {
	result := *job
	result.Recipients = []UserMailRecipient{}
	result.Counts = map[string]int{}
	for _, r := range job.Recipients {
		result.Counts[r.Status]++
		if (r.Status == "failed" || r.Status == "uncertain" || r.Status == "skipped") && len(result.Recipients) < 100 {
			result.Recipients = append(result.Recipients, r)
		}
	}
	result.Counts["total"] = len(job.Recipients)
	return result
}
func PrepareUserMail(ctx context.Context, owner int, audience model.UserMailAudience, subject, body string) (UserMailJob, error) {
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	if subject == "" || len(subject) > 200 || strings.ContainsAny(subject, "\r\n\x00") || body == "" || len(body) > 32768 {
		return UserMailJob{}, errors.New("Invalid parameters")
	}
	q, err := getUserMailQueue()
	if err != nil {
		return UserMailJob{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	contacts, err := model.SnapshotUserMailContacts(ctx, audience)
	if err != nil {
		return UserMailJob{}, err
	}
	job := &UserMailJob{ID: common.GetRandomString(32), Owner: owner, Subject: subject, Body: body, Created: time.Now().Unix(), Status: "draft", Recipients: []UserMailRecipient{}}
	seen := map[string]bool{}
	for _, contact := range contacts {
		address, err := mail.ParseAddress(strings.TrimSpace(contact.Email))
		if err != nil || address.Address != strings.TrimSpace(contact.Email) || strings.ContainsAny(contact.Email, "\r\n\x00") {
			job.Skipped++
			continue
		}
		key := strings.ToLower(address.Address)
		if seen[key] {
			job.Skipped++
			continue
		}
		seen[key] = true
		job.Recipients = append(job.Recipients, UserMailRecipient{ID: contact.ID, Email: address.Address, Status: "pending"})
	}
	if len(job.Recipients) == 0 {
		return UserMailJob{}, errors.New("No valid email recipients")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if err = q.add(job); err != nil {
		return UserMailJob{}, err
	}
	return userMailView(job), nil
}
func ListUserMail(owner int) ([]UserMailJob, error) {
	q, err := getUserMailQueue()
	if err != nil {
		return nil, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.fault != nil {
		return nil, errors.New("Email job storage is unavailable")
	}
	result := []UserMailJob{}
	for i := len(q.jobs) - 1; i >= 0; i-- {
		if q.jobs[i].Owner == owner {
			result = append(result, userMailView(q.jobs[i]))
		}
	}
	return result, nil
}
func ActUserMail(owner int, id, action string) (UserMailJob, error) {
	q, err := getUserMailQueue()
	if err != nil {
		return UserMailJob{}, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	var job *UserMailJob
	index := -1
	for i, j := range q.jobs {
		if j.ID == id && j.Owner == owner {
			job = j
			index = i
			break
		}
	}
	if job == nil {
		return UserMailJob{}, errors.New("Invalid parameters")
	}
	switch action {
	case "send":
		if job.Status == "queued" || job.Status == "completed" {
			return userMailView(job), nil
		}
		if job.Status != "draft" || time.Now().Unix()-job.Created > 900 {
			return UserMailJob{}, errors.New("Email preview expired; prepare a new preview")
		}
		err = q.appendEvent(job, userMailEvent{Status: "queued"})
	case "cancel":
		if job.Status == "draft" || job.Status == "queued" {
			err = q.appendEvent(job, userMailEvent{Status: "cancelled"})
		}
	case "retry":
		eligible := false
		for _, r := range job.Recipients {
			if r.Status == "failed" && r.Attempts < 9 {
				eligible = true
				break
			}
		}
		if !eligible {
			return UserMailJob{}, errors.New("Invalid parameters")
		}
		if job.Status != "completed" {
			return UserMailJob{}, errors.New("Invalid parameters")
		}
		for i, r := range job.Recipients {
			if r.Status == "failed" && r.Attempts < 9 {
				r.Status = "pending"
				r.Next = 0
				r.Reason = ""
				if err = q.appendEvent(job, userMailEvent{Index: i, Recipient: &r}); err != nil {
					break
				}
			}
		}
		if err == nil {
			err = q.appendEvent(job, userMailEvent{Status: "queued"})
		}
	case "test":
		user, e := model.GetUserById(owner, false)
		if e != nil {
			return UserMailJob{}, e
		}
		address, e := mail.ParseAddress(user.Email)
		if e != nil || address.Address != user.Email {
			return UserMailJob{}, errors.New("No valid email recipients")
		}
		for _, j := range q.jobs {
			if j.ID == job.ID+"test" {
				return userMailView(j), nil
			}
		}
		test := &UserMailJob{ID: job.ID + "test", Owner: owner, Subject: job.Subject, Body: job.Body, Created: time.Now().Unix(), Status: "queued", Recipients: []UserMailRecipient{{ID: owner, Email: address.Address, Status: "pending"}}}
		err = q.add(test)
		if err == nil {
			return userMailView(test), nil
		}
	case "delete":
		if job.Status == "queued" {
			return UserMailJob{}, errors.New("Cancel the email job before deleting it")
		}
		for _, r := range job.Recipients {
			if r.Status == "sending" {
				return UserMailJob{}, errors.New("Cancel the email job before deleting it")
			}
		}
		// Manifest first: an orphan journal can never cause a resend after a crash.
		err = os.Remove(filepath.Join(q.dir, job.ID+".json"))
		if err == nil {
			err = q.syncDirectory()
		}
		if err == nil {
			_ = os.Remove(filepath.Join(q.dir, job.ID+".journal"))
			q.jobs = append(q.jobs[:index], q.jobs[index+1:]...)
		}
	default:
		return UserMailJob{}, errors.New("Invalid parameters")
	}
	if err != nil {
		return UserMailJob{}, errors.New("Email job storage is unavailable")
	}
	return userMailView(job), nil
}

// No network operation runs while holding the queue lock. A durable 'sending'
// record precedes delivery; crashes in that interval become uncertain, not retry.
func (q *userMailQueue) deliverNext(now time.Time, send func(UserMailJob, UserMailRecipient) (string, string)) {
	q.mu.Lock()
	if q.fault != nil {
		q.mu.Unlock()
		return
	}
	var chosen *UserMailJob
	index := -1
	for _, job := range q.jobs {
		if job.Status != "queued" {
			continue
		}
		pending := false
		for i, r := range job.Recipients {
			if r.Status == "pending" || r.Status == "sending" {
				pending = true
			}
			if r.Status == "pending" && r.Next <= now.Unix() {
				chosen = job
				index = i
				break
			}
		}
		if !pending {
			if q.appendEvent(job, userMailEvent{Status: "completed"}) != nil {
				q.mu.Unlock()
				return
			}
		}
		if chosen != nil {
			break
		}
	}
	if chosen == nil {
		q.mu.Unlock()
		return
	}
	recipient := chosen.Recipients[index]
	recipient.Status = "sending"
	recipient.Attempts++
	if q.appendEvent(chosen, userMailEvent{Index: index, Recipient: &recipient}) != nil {
		q.mu.Unlock()
		return
	}
	snapshot := *chosen
	snapshot.Recipients = nil
	q.mu.Unlock()
	status, reason := send(snapshot, recipient)
	q.mu.Lock()
	defer q.mu.Unlock()
	if status == "retry" {
		status = "failed"
		if recipient.Attempts%3 != 0 {
			status = "pending"
			recipient.Next = time.Now().Add(time.Duration(recipient.Attempts) * 30 * time.Second).Unix()
		}
	}
	recipient.Status = status
	recipient.Reason = reason
	_ = q.appendEvent(chosen, userMailEvent{Index: index, Recipient: &recipient})
}
func sendUserMailRecipient(job UserMailJob, recipient UserMailRecipient) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var owner model.User
	err := model.DB.WithContext(ctx).Select("id", "role", "status").First(&owner, job.Owner).Error
	if err != nil {
		return "retry", "Account lookup failed"
	}
	if owner.Status != common.UserStatusEnabled || owner.Role < common.RoleAdminUser {
		return "skipped", "Administrator access was revoked"
	}
	var user model.User
	err = model.DB.WithContext(ctx).Select("id", "email").First(&user, recipient.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "skipped", "Recipient no longer exists"
	}
	if err != nil {
		return "retry", "Account lookup failed"
	}
	if user.Email != recipient.Email {
		return "skipped", "Recipient email changed"
	}
	status, code := common.SendNoticeEmail(job.Subject, recipient.Email, job.Body)
	if code != "" {
		return status, code
	}
	return status, ""
}

func (q *userMailQueue) syncDirectory() error {
	directory, err := os.Open(q.dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
