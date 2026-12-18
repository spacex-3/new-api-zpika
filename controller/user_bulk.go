package controller

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

type disableRequest struct {
	Audience model.UserMailAudience `json:"audience"`
	Digest   string                 `json:"digest"`
}

func readDisableRequest(c *gin.Context, req *disableRequest) bool {
	if c.GetInt("role") < common.RoleAdminUser || c.GetInt("id") <= 0 {
		c.AbortWithStatus(http.StatusForbidden)
		return false
	}
	if common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 262144), req) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return false
	}
	return true
}

func PreviewDisableUsers(c *gin.Context) {
	var req disableRequest
	if !readDisableRequest(c, &req) {
		return
	}
	ids, digest, err := model.DisableTargets(model.DB.WithContext(c.Request.Context()), c.GetInt("id"), req.Audience, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"count": len(ids), "digest": digest})
}

func DisableUsers(c *gin.Context) {
	var req disableRequest
	if !readDisableRequest(c, &req) {
		return
	}
	proof := requireAdminUserProof(c, service.VerificationScopeAdminUserManage, service.BatchDisableContext{Action: "batch_disable", Digest: req.Digest})
	if proof == nil {
		return
	}
	ids, err := model.DisableUsers(c.Request.Context(), c.GetInt("id"), req.Audience, req.Digest)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	failed := 0
	for _, id := range ids {
		_, revokeErr := model.RevokeAllUserSessions(id, "admin_disable")
		syncErr := errors.Join(revokeErr, model.PublishUserAuthCache(id), model.InvalidateUserTokensCache(id))
		if syncErr != nil {
			failed++
		}
		recordManageAuditFor(c, id, "user.manage", map[string]any{"action": "disable", "id": id, "batch": true, "verification_method": proof.Method, "sync_failed": syncErr != nil})
	}
	common.ApiSuccess(c, gin.H{"count": len(ids), "sync_failed": failed})
}

func BatchUserGroup(c *gin.Context) {
	var req struct {
		IDs   []int  `json:"ids"`
		Group string `json:"group"`
	}
	if common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 32768), &req) != nil || len(req.IDs) == 0 || len(req.IDs) > 100 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if _, ok := ratio_setting.GetGroupRatioCopy()[req.Group]; !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	for _, id := range req.IDs {
		if id <= 0 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
	}
	type result struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	results := make([]result, 0, len(req.IDs))
	seen := make(map[int]bool)
	batchContext, cancelBatch := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancelBatch()
	for _, id := range req.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ctx, cancel := context.WithTimeout(batchContext, 5*time.Second)
		changed, err := model.ChangeUserGroup(ctx, id, c.GetInt("role"), req.Group)
		cancel()
		status := "unchanged"
		if changed {
			status = "updated"
		}
		if err != nil {
			status = "failed"
			if changed {
				status = "updated_sync_failed"
			}
		}
		results = append(results, result{id, status})
		if changed {
			recordManageAuditFor(c, id, "user.group_update", map[string]any{"group": req.Group, "status": status})
		}
	}
	common.ApiSuccess(c, results)
}

func PreviewUserMail(c *gin.Context) {
	var req struct {
		Audience model.UserMailAudience `json:"audience"`
		Subject  string                 `json:"subject"`
		Body     string                 `json:"body"`
	}
	if common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 262144), &req) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	job, err := service.PrepareUserMail(c.Request.Context(), c.GetInt("id"), req.Audience, req.Subject, req.Body)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, job)
}

func ListUserMail(c *gin.Context) {
	jobs, err := service.ListUserMail(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, jobs)
}

func ActUserMail(c *gin.Context) {
	var req struct {
		Action string `json:"action"`
	}
	if common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 1024), &req) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	job, err := service.ActUserMail(c.GetInt("id"), c.Param("job"), req.Action)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "user.email_"+req.Action, map[string]any{"job": job.ID})
	common.ApiSuccess(c, job)
}
