package service

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUserMailJournalRecoveryAndCancellation(t *testing.T) {
	dir := t.TempDir()
	q, err := openUserMailQueue(dir)
	require.NoError(t, err)
	_, err = openUserMailQueue(dir)
	require.Error(t, err, "a second worker must not use this directory")
	job := &UserMailJob{ID: "fixture", Owner: 1, Subject: "notice", Body: "hello", Status: "queued", Recipients: []UserMailRecipient{{ID: 1, Email: "a@example.com", Status: "pending"}, {ID: 2, Email: "b@example.com", Status: "pending"}}}
	require.NoError(t, q.add(job))
	var recipients []string
	q.deliverNext(time.Now(), func(_ UserMailJob, r UserMailRecipient) (string, string) {
		recipients = append(recipients, r.Email)
		return "accepted", ""
	})
	require.Equal(t, []string{"a@example.com"}, recipients)
	inFlight := job.Recipients[1]
	inFlight.Status = "sending"
	require.NoError(t, q.appendEvent(job, userMailEvent{Index: 1, Recipient: &inFlight}))
	require.NoError(t, q.lock.Close())
	recovered, err := openUserMailQueue(dir)
	require.NoError(t, err)
	defer recovered.lock.Close()
	require.Equal(t, "accepted", recovered.jobs[0].Recipients[0].Status)
	require.Equal(t, "uncertain", recovered.jobs[0].Recipients[1].Status)
	recovered.deliverNext(time.Now(), func(UserMailJob, UserMailRecipient) (string, string) {
		t.Fatal("accepted or uncertain mail was resent")
		return "", ""
	})
	require.Equal(t, "completed", recovered.jobs[0].Status)
	job2 := &UserMailJob{ID: "cancelled", Status: "queued", Recipients: []UserMailRecipient{{ID: 3, Status: "pending"}, {ID: 4, Status: "pending"}}}
	require.NoError(t, recovered.add(job2))
	recovered.deliverNext(time.Now(), func(UserMailJob, UserMailRecipient) (string, string) {
		recovered.mu.Lock()
		defer recovered.mu.Unlock()
		require.NoError(t, recovered.appendEvent(job2, userMailEvent{Status: "cancelled"}))
		return "accepted", ""
	})
	recovered.deliverNext(time.Now(), func(UserMailJob, UserMailRecipient) (string, string) {
		t.Fatal("cancelled pending mail was sent")
		return "", ""
	})
	require.Equal(t, "pending", job2.Recipients[1].Status)
}

func TestUserMailRetryAndStorageFailure(t *testing.T) {
	q, err := openUserMailQueue(t.TempDir())
	require.NoError(t, err)
	defer q.lock.Close()
	job := &UserMailJob{ID: "retry", Status: "queued", Recipients: []UserMailRecipient{{ID: 1, Status: "pending"}}}
	require.NoError(t, q.add(job))
	for i := range 3 {
		q.deliverNext(time.Now().Add(time.Duration(i)*time.Hour), func(UserMailJob, UserMailRecipient) (string, string) { return "retry", "SMTP 451" })
	}
	require.Equal(t, "failed", job.Recipients[0].Status)
	require.Equal(t, 3, job.Recipients[0].Attempts)
	blocked := &UserMailJob{ID: "diskfailure", Status: "queued", Recipients: []UserMailRecipient{{ID: 1, Status: "pending"}}}
	require.NoError(t, q.add(blocked))
	require.NoError(t, os.Mkdir(filepath.Join(q.dir, "diskfailure.journal"), 0700))
	q.deliverNext(time.Now(), func(UserMailJob, UserMailRecipient) (string, string) {
		t.Fatal("sent without durable sending marker")
		return "", ""
	})
	require.Error(t, q.fault)
}

func TestUserMailPreviewOwnershipAndIdempotency(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	users := []model.User{{Id: 1, Username: "owner", Role: common.RoleAdminUser, Status: 1, Email: "admin@example.com"}, {Id: 2, Username: "a", Email: "one@example.com"}, {Id: 3, Username: "b", Email: "one@example.com"}, {Id: 4, Username: "c", Email: "invalid"}}
	for i := range users {
		users[i].AffCode = users[i].Username
	}
	require.NoError(t, db.Create(&users).Error)
	previousDB, previousStore, previousInitErr := model.DB, userMailStore, userMailInitError
	previousOnce := userMailOnce
	q, err := openUserMailQueue(t.TempDir())
	require.NoError(t, err)
	defer q.lock.Close()
	model.DB, userMailStore, userMailInitError = db, q, nil
	userMailOnce = new(sync.Once)
	userMailOnce.Do(func() {})
	t.Cleanup(func() {
		model.DB, userMailStore, userMailInitError = previousDB, previousStore, previousInitErr
		userMailOnce = previousOnce
	})
	view, err := PrepareUserMail(context.Background(), 1, model.UserMailAudience{Mode: "selected", IDs: []int{2, 3, 4}}, "Important", "<script>plain text</script>")
	require.NoError(t, err)
	require.Equal(t, 1, view.Counts["total"])
	require.Equal(t, 2, view.Skipped)
	_, err = ActUserMail(2, view.ID, "send")
	require.Error(t, err)
	_, err = ActUserMail(1, view.ID, "send")
	require.NoError(t, err)
	_, err = ActUserMail(1, view.ID, "send")
	require.NoError(t, err)
	require.Len(t, q.jobs, 1)
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 2).Update("email", "changed@example.com").Error)
	status, reason := sendUserMailRecipient(*q.jobs[0], q.jobs[0].Recipients[0])
	require.Equal(t, "skipped", status)
	require.Equal(t, "Recipient email changed", reason)
	rows, err := ListUserMail(2)
	require.NoError(t, err)
	require.Empty(t, rows)
}
