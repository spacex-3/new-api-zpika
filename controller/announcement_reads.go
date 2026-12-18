package controller

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/gin-gonic/gin"
)

var announcementLocks [64]sync.Mutex

func UnreadAnnouncements(c *gin.Context) { announcementInbox(c, "") }

func MarkAnnouncementRead(c *gin.Context) {
	var req struct {
		Key string `json:"key"`
	}
	if common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 1024), &req) != nil || len(req.Key) != 64 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	announcementInbox(c, req.Key)
}

// Keep a bounded, per-account receipt file on the persistent data volume.
// The client supplies only a key from the server's current list.
func announcementInbox(c *gin.Context, mark string) {
	id := c.GetInt("id")
	if id <= 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	common.OptionMapRWMutex.RLock()
	enabled := console_setting.GetConsoleSetting().AnnouncementsEnabled
	entries := console_setting.GetAnnouncements()
	common.OptionMapRWMutex.RUnlock()
	unread := make([]gin.H, 0, 5)
	if !enabled || len(entries) == 0 {
		common.ApiSuccess(c, unread)
		return
	}
	dir := common.GetEnvOrDefaultString("ANNOUNCEMENT_READ_DIR", "announcement-reads")
	path := filepath.Join(dir, strconv.Itoa(id)+".json")
	lock := &announcementLocks[id%len(announcementLocks)]
	lock.Lock()
	defer lock.Unlock()
	read := map[string]bool{}
	raw, err := os.ReadFile(path)
	if (err != nil && !os.IsNotExist(err)) || (err == nil && common.Unmarshal(raw, &read) != nil) {
		common.ApiErrorT(c, "Failed to load announcements")
		return
	}
	keep := map[string]bool{}
	for i, item := range entries {
		data, err := common.Marshal([]any{item["id"], item["publishDate"], item["content"], item["extra"], item["type"]})
		if err != nil {
			common.ApiError(c, err)
			return
		}
		key := fmt.Sprintf("%x", sha256.Sum256(data))
		if read[key] || key == mark {
			keep[key] = true
			continue
		}
		if i < 5 {
			unread = append(unread, gin.H{"key": key, "item": item})
		}
	}
	if mark != "" {
		if !keep[mark] {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		if err := writeAnnouncementReads(dir, path, keep); err != nil {
			common.ApiErrorT(c, "Failed to mark announcement as read")
			return
		}
	}
	common.ApiSuccess(c, unread)
}

func writeAnnouncementReads(dir, path string, read map[string]bool) error {
	data, err := common.Marshal(read)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".receipts-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
