package controller

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/taskinput"
	"github.com/gin-gonic/gin"
)

// Initialized before serving requests; tests use their own temporary store.
var taskInputStore *taskinput.Store

// StartTaskInputRetention runs independently of database-backed scheduled tasks.
// Setting TASK_INPUT_RETENTION_DAYS=0 disables collection and reads; cleanup of
// existing files continues using their original expiry (at most 30 days).
func StartTaskInputRetention() func() {
	days := 7
	if raw, ok := os.LookupEnv("TASK_INPUT_RETENTION_DAYS"); ok {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 30 {
			common.SysError("invalid TASK_INPUT_RETENTION_DAYS; task input recording disabled")
			return func() {}
		}
		days = value
	}
	directory := os.Getenv("TASK_INPUT_DIR")
	if directory == "" {
		directory = taskinput.DefaultDirectory()
	}
	cleanupDays := days
	if days == 0 {
		cleanupDays = 30
	}
	store, err := taskinput.New(directory, cleanupDays)
	if err != nil {
		common.SysError(err.Error())
		return func() {}
	}
	if days > 0 {
		taskInputStore = store
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		store.RunCleanup(ctx, func(err error) { common.SysError(err.Error()) })
	}()
	return func() {
		cancel()
		<-done
		store.Close()
	}
}

func taskInputIdentity(task *model.Task) taskinput.Identity {
	return taskinput.Identity{ID: task.ID, UserID: task.UserId, TaskID: task.TaskID, Submitted: task.SubmitTime}
}

// Capture only the parsed client view of task-plugin requests, before retries
// or channel mapping. No extra body read, mutation, credentials or ordinary LLM capture.
func captureTaskInputs(c *gin.Context) *taskinput.Inputs {
	if taskInputStore == nil {
		return nil
	}
	var request pluginruntime.RouteRequestContext
	if value, ok := c.Get(pluginruntime.ContextKeyProtocolRequest); ok {
		if protocol, ok := value.(pluginruntime.ProtocolRequestContext); ok {
			request = protocol.RouteRequestContext
		}
	}
	if request.Body == nil {
		if value, ok := c.Get(pluginruntime.ContextKeyRouteRequest); ok {
			request, _ = value.(pluginruntime.RouteRequestContext)
		}
	}
	body, ok := request.Body.(map[string]any)
	if !ok {
		return nil
	}
	value := body["value"]
	if fields, ok := body["fields"].(map[string][]string); ok {
		values := make(map[string]any, len(fields))
		for key, items := range fields {
			if len(items) == 1 {
				values[key] = items[0]
			} else {
				values[key] = items
			}
		}
		value = values
	}
	input := taskinput.Extract(value, len(request.Files) > 0)
	return &input
}

func saveTaskInputs(c *gin.Context, task *model.Task, input *taskinput.Inputs) {
	if taskInputStore == nil || input == nil {
		return
	}
	if err := taskInputStore.Save(taskInputIdentity(task), *input, time.Now()); err != nil {
		// Generic error only: never log prompt, URLs, paths, headers or channel secrets.
		logger.LogWarn(c, "task input recording failed; task execution and billing continue")
	}
}
