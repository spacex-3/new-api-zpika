package controller

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// This read-only projection deliberately excludes private_data and output URLs.
// It never records requests or fetches upstream resources to reconstruct inputs.
type taskRecordedInputs struct {
	Prompt        string   `json:"prompt"`
	Images        []string `json:"images"`
	Videos        []string `json:"videos"`
	Limited       bool     `json:"limited"`
	RetentionDays int      `json:"retention_days,omitempty"`
}

func GetDashboardTaskInputs(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if c.GetInt("role") < common.RoleAdminUser || c.GetInt("token_id") != 0 {
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("Unauthorized, insufficient privileges"))
		return
	}
	task, exists, err := model.GetUniqueByOnlyTaskId(c.Param("task_id"))
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Failed to query task"))
		return
	}
	if !exists || task == nil {
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("Task not found"))
		return
	}
	input := recordedTaskInputs(task)
	if taskInputStore != nil {
		input.RetentionDays = taskInputStore.Days
		saved, readErr := taskInputStore.Read(taskInputIdentity(task), time.Now())
		if readErr != nil {
			common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Failed to load task inputs"))
			return
		}
		if saved != nil {
			input.Prompt, input.Images, input.Videos, input.Limited = saved.Prompt, saved.Images, saved.Videos, saved.Limited
		}
	}
	common.ApiSuccess(c, input)
}

func recordedTaskInputs(task *model.Task) taskRecordedInputs {
	out := taskRecordedInputs{Prompt: task.Properties.Input, Images: []string{}, Videos: []string{}}
	var data map[string]any
	// Large snapshots can contain inline generated files. Do not decode them
	// just to render this optional panel; existing artifact retrieval is separate.
	if len(task.Data) > 2*1024*1024 {
		out.Limited = true
	} else {
		_ = common.Unmarshal(task.Data, &data)
	}
	if out.Prompt == "" {
		out.Prompt, _ = data["prompt"].(string)
	}
	if len(out.Prompt) > 65536 {
		out.Prompt = out.Prompt[:65536]
		for !utf8.ValidString(out.Prompt) {
			out.Prompt = out.Prompt[:len(out.Prompt)-1]
		}
		out.Limited = true
	}
	metadata, _ := data["metadata"].(map[string]any)
	for _, source := range []map[string]any{data, metadata} {
		for _, field := range []string{"reference_image_url", "reference_image_urls", "reference_images", "first_image_url", "last_image_url"} {
			out.addReferences(source[field], "image")
		}
		for _, field := range []string{"reference_video_url", "reference_video_urls", "reference_videos"} {
			out.addReferences(source[field], "video")
		}
		// A provider's output content.video_url must never become a reference.
		// Only typed content with a declared input role is accepted here.
		content, _ := source["content"].([]any)
		if len(content) > 64 {
			content = content[:64]
			out.Limited = true
		}
		for _, value := range content {
			item, _ := value.(map[string]any)
			role, _ := item["role"].(string)
			if item["type"] == "image_url" && slices.Contains([]string{"reference_image", "first_frame", "last_frame"}, role) {
				out.addReferences(item["image_url"], "image")
			} else if item["type"] == "video_url" && role == "reference_video" {
				out.addReferences(item["video_url"], "video")
			}
		}
	}
	return out
}

func (out *taskRecordedInputs) addReferences(value any, kind string) {
	values, ok := value.([]any)
	if !ok {
		values = []any{value}
	}
	if len(values) > 64 {
		values = values[:64]
		out.Limited = true
	}
	for _, item := range values {
		if object, ok := item.(map[string]any); ok {
			item = object["url"]
		}
		raw, _ := item.(string)
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if len(raw) > 8192 || strings.ContainsAny(raw, "\\\r\n\t") {
			out.Limited = true
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
			out.Limited = true
			continue
		}
		target := &out.Images
		if kind == "video" {
			target = &out.Videos
		}
		if slices.Contains(*target, raw) {
			continue
		}
		if len(*target) >= 32 {
			out.Limited = true
			continue
		}
		*target = append(*target, raw)
	}
}
