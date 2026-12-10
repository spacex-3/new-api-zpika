package controller

import (
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestTaskLogDTOSeparatesUserAdminAndRootDetails(t *testing.T) {
	task := &model.Task{
		TaskID:   "task_public",
		Platform: "document-parser",
		PrivateData: model.TaskPrivateData{
			Key:            "channel-secret-canary",
			UpstreamTaskID: "upstream-private",
			NodeName:       "node-a",
			Execution: &model.TaskExecutionSnapshot{
				RequestID:   "request-public",
				RequestPath: "/v1/documents",
				TaskPlugin: &model.TaskPluginSnapshot{
					Key:     "document-parser",
					Name:    "Document Parser",
					Version: "1.2.3",
					Author: &model.TaskPluginAuthorSnapshot{
						Name: "Community Author",
						URL:  "https://plugins.example/author",
					},
					APIVersion: 1,
					Generation: 42,
				},
			},
		},
	}

	userView := tasksToDto([]*model.Task{task}, false, common.RoleCommonUser)[0]
	assert.Nil(t, userView.AdminInfo)
	assert.Nil(t, userView.RootInfo)

	adminView := tasksToDto([]*model.Task{task}, false, common.RoleAdminUser)[0]
	require.NotNil(t, adminView.AdminInfo)
	require.NotNil(t, adminView.AdminInfo.TaskPlugin)
	assert.Equal(t, "document-parser", adminView.AdminInfo.TaskPlugin.Key)
	assert.Equal(t, "Document Parser", adminView.AdminInfo.TaskPlugin.Name)
	assert.Equal(t, "1.2.3", adminView.AdminInfo.TaskPlugin.Version)
	require.NotNil(t, adminView.AdminInfo.TaskPlugin.Author)
	assert.Equal(t, "Community Author", adminView.AdminInfo.TaskPlugin.Author.Name)
	assert.Equal(t, "https://plugins.example/author", adminView.AdminInfo.TaskPlugin.Author.URL)
	assert.Equal(t, "request-public", adminView.AdminInfo.RequestID)
	assert.Equal(t, "/v1/documents", adminView.AdminInfo.RequestPath)
	assert.Nil(t, adminView.RootInfo)

	rootView := tasksToDto([]*model.Task{task}, false, common.RoleRootUser)[0]
	require.NotNil(t, rootView.AdminInfo)
	require.NotNil(t, rootView.RootInfo)
	require.NotNil(t, rootView.RootInfo.TaskPlugin)
	assert.Equal(t, 1, rootView.RootInfo.TaskPlugin.APIVersion)
	assert.Equal(t, uint64(42), rootView.RootInfo.TaskPlugin.Generation)
	assert.Equal(t, "upstream-private", rootView.RootInfo.UpstreamTaskID)
	assert.Equal(t, "node-a", rootView.RootInfo.NodeName)

	adminJSON, err := common.Marshal(adminView)
	require.NoError(t, err)
	assert.NotContains(t, string(adminJSON), "channel-secret-canary")
	assert.NotContains(t, string(adminJSON), "upstream-private")

	rootJSON, err := common.Marshal(rootView)
	require.NoError(t, err)
	assert.NotContains(t, string(rootJSON), "channel-secret-canary")
	assert.Contains(t, string(rootJSON), "upstream-private")
}

func TestTaskLogDTODoesNotInventHistoricalPluginProvenance(t *testing.T) {
	task := &model.Task{
		TaskID:   "task_without_snapshot",
		Platform: "document-parser",
	}

	adminView := tasksToDto([]*model.Task{task}, false, common.RoleAdminUser)[0]

	assert.Nil(t, adminView.AdminInfo)
	assert.Nil(t, adminView.RootInfo)
}

func TestTaskLogDTOReplacesLegacyVideoURLWithAvailabilityFlag(t *testing.T) {
	task := &model.Task{
		TaskID:     "task_legacy_video",
		Platform:   "jimeng",
		Action:     constant.TaskActionTextToVideo,
		Status:     model.TaskStatusSuccess,
		FailReason: "https://private-upstream.invalid/video.mp4?signature=secret",
	}

	view := tasksToDto([]*model.Task{task}, false, common.RoleCommonUser)[0]
	assert.True(t, view.LegacyVideoAvailable)
	assert.Empty(t, view.ResultURL)
	assert.Empty(t, view.FailReason)
	encoded, err := common.Marshal(view)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "private-upstream.invalid")
	assert.NotContains(t, string(encoded), "result_url")
	assert.Contains(t, string(encoded), "legacy_video_available")
}

func TestTaskLogDTOKeepsFailureReasonAndDoesNotMarkPluginTaskLegacy(t *testing.T) {
	failed := &model.Task{
		TaskID:     "task_failed",
		Platform:   "jimeng",
		Action:     constant.TaskActionTextToVideo,
		Status:     model.TaskStatusFailure,
		FailReason: "provider rejected the request",
	}
	failedView := tasksToDto([]*model.Task{failed}, false, common.RoleCommonUser)[0]
	assert.Equal(t, "provider rejected the request", failedView.FailReason)
	assert.False(t, failedView.LegacyVideoAvailable)

	pluginTask := &model.Task{
		TaskID:     "task_plugin_video",
		Platform:   "community-video",
		Action:     constant.TaskActionTextToVideo,
		Status:     model.TaskStatusSuccess,
		FailReason: "https://stale-upstream.invalid/plugin-video.mp4",
		PrivateData: model.TaskPrivateData{
			ResultURL: "https://private-upstream.invalid/plugin-video.mp4",
			Execution: &model.TaskExecutionSnapshot{
				TaskPlugin: &model.TaskPluginSnapshot{Key: "community-video"},
			},
		},
	}
	pluginView := tasksToDto([]*model.Task{pluginTask}, false, common.RoleCommonUser)[0]
	assert.False(t, pluginView.LegacyVideoAvailable)
	assert.Empty(t, pluginView.ResultURL)
	assert.Empty(t, pluginView.FailReason)
}

func TestTaskLogDTOSeparatesQuotaFailureForUsersAndAdmins(t *testing.T) {
	require.NoError(t, i18n.Init())
	rawReason := "Not enough quota to pre-consume for this request: $1.00 remaining, $1.35 required"
	rawData := []byte(`{"error":{"message":"Not enough quota to pre-consume","remaining":1.00,"required":1.35}}`)
	task := &model.Task{
		TaskID:     "task_quota_failure",
		Status:     model.TaskStatusFailure,
		FailReason: rawReason,
		Data:       rawData,
	}

	userView := tasksToDto([]*model.Task{task}, false, common.RoleCommonUser, "en")[0]
	assert.Equal(t, "Upstream service is temporarily unavailable. Please try again later.", userView.FailReason)
	assert.Empty(t, userView.ResultURL)
	assert.Nil(t, userView.Data)

	adminView := tasksToDto([]*model.Task{task}, false, common.RoleAdminUser, "en")[0]
	assert.Equal(t, rawReason, adminView.FailReason)
	assert.Equal(t, rawData, []byte(adminView.Data))
}

func TestTaskRequestModelDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				if os.Getenv("TEST_MYSQL_DSN") == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
			case "postgres":
				if os.Getenv("TEST_POSTGRES_DSN") == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(os.Getenv("TEST_POSTGRES_DSN"))
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "task_model_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			oldDB, oldRedis := model.DB, common.RedisEnabled
			model.DB, common.RedisEnabled = db, false
			t.Cleanup(func() {
				model.DB, common.RedisEnabled = oldDB, oldRedis
				assert.NoError(t, db.Migrator().DropTable(&model.Task{}, &model.User{}))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&model.Task{}, &model.User{}))
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)
			require.NoError(t, db.Create(&model.User{Id: 98761, Username: "task-model-viewer"}).Error)
			names := []string{"gpt-image-2", "gpt-image-2", "GPT-image-2", "gpt-image-2-fast", "special_%'model", "", ""}
			for i, name := range names {
				task := model.Task{TaskID: "fixture-" + string(rune('a'+i)), UserId: 98761, ChannelId: i + 1, SubmitTime: 100, Properties: model.Properties{OriginModelName: name, UpstreamModelName: "internal-alias"}}
				require.NoError(t, db.Create(&task).Error)
				if i == 6 {
					require.NoError(t, db.Model(&task).Update("properties", nil).Error)
				}
			}
			for _, tc := range []struct {
				name  string
				count int
				ids   []string
			}{
				{"gpt-image-2", 2, []string{"fixture-b", "fixture-a"}},
				{"GPT-image-2", 1, []string{"fixture-c"}},
				{"gpt-image", 0, []string{}},
				{"internal-alias", 0, []string{}},
				{"special_%'model", 1, []string{"fixture-e"}},
				{"' OR 1=1 --", 0, []string{}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					response := taskModelResponse(t, GetAllTask, "?model_name="+url.QueryEscape(" "+tc.name+" "))
					assert.Equal(t, tc.count, response.Data.Total)
					ids := make([]string, 0, len(response.Data.Items))
					for _, item := range response.Data.Items {
						ids = append(ids, item.TaskID)
						assert.Equal(t, tc.name, item.Properties.OriginModelName)
					}
					assert.Equal(t, tc.ids, ids)
				})
			}
			page := taskModelResponse(t, GetAllTask, "?model_name=gpt-image-2&p=2&page_size=1")
			assert.Equal(t, 2, page.Data.Total)
			require.Len(t, page.Data.Items, 1)
			assert.Equal(t, "fixture-a", page.Data.Items[0].TaskID)
			combined := taskModelResponse(t, GetAllTask, "?model_name=gpt-image-2&channel_id=2&start_timestamp=99&end_timestamp=101")
			assert.Equal(t, 1, combined.Data.Total)
			require.Len(t, combined.Data.Items, 1)
			assert.Equal(t, "fixture-b", combined.Data.Items[0].TaskID)
			assert.Equal(t, 0, taskModelResponse(t, GetAllTask, "?model_name=gpt-image-2&start_timestamp=101").Data.Total)
			assert.Equal(t, 7, taskModelResponse(t, GetAllTask, "").Data.Total)
			// An admin-only model parameter must not change the existing self-list contract.
			assert.Equal(t, 7, taskModelResponse(t, GetUserTask, "?model_name=missing").Data.Total)
		})
	}
}

type taskModelListResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Total int `json:"total"`
		Items []struct {
			TaskID     string           `json:"task_id"`
			Properties model.Properties `json:"properties"`
		} `json:"items"`
	} `json:"data"`
}

func taskModelResponse(t *testing.T, handler gin.HandlerFunc, query string) taskModelListResponse {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("GET", "/api/task/"+query, nil)
	ctx.Set("id", 98761)
	ctx.Set("role", common.RoleAdminUser)
	handler(ctx)
	require.Equal(t, 200, recorder.Code)
	var response taskModelListResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	return response
}
