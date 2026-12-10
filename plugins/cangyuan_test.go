package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCangyuanImageProtocolPreservesSyncAndAsyncClientModes(t *testing.T) {
	source, err := builtinplugins.Source("cangyuan")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "cangyuan"})
	require.NoError(t, err)
	_, hasTokens := plugin.Meta.UsageSchema["tokens"]
	assert.True(t, hasTokens, "Cangyuan must reuse the system Seedance u(\"tokens\") pricing field")
	assert.NotContains(t, plugin.Meta.UsageSchema, "tok")

	requestContext := map[string]any{
		"model":     "gpt-image-2",
		"operation": "generate",
		"body": map[string]any{
			"kind":  "json",
			"value": map[string]any{"model": "gpt-image-2", "prompt": "a cat", "n": 2},
		},
	}
	value, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, requestContext)
	require.NoError(t, err)
	decoded, ok := value.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "image_generation", decoded["action"])
	requestBody, ok := decoded["requestBody"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, requestBody["async"], "the Cangyuan upstream is always submitted asynchronously")

	syncValue, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, requestContext, map[string]any{
		"task_id": "local-task", "status": "SUCCESS", "created_at": 1710000000,
		"data": map[string]any{"data": []any{map[string]any{"url": "https://cdn.example/image.png"}}},
	})
	require.NoError(t, err)
	syncResponse, ok := syncValue.(map[string]any)
	require.True(t, ok)
	assert.Len(t, syncResponse["data"], 1)

	requestContext["body"].(map[string]any)["value"].(map[string]any)["async"] = true
	asyncValue, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "render"}, requestContext, map[string]any{
		"task_id": "local-task", "status": "SUBMITTED", "progress": "0%",
	})
	require.NoError(t, err)
	asyncResponse, ok := asyncValue.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "local-task", asyncResponse["id"])
	assert.Equal(t, "queued", asyncResponse["status"])
	assert.NotContains(t, asyncResponse, "data")

	requestContext["body"].(map[string]any)["value"].(map[string]any)["images"] = []any{"data:image/png;base64,AAAA"}
	_, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, requestContext)
	require.ErrorContains(t, err, "images must contain public HTTPS URLs")
}

func TestCangyuanPollingAndBillingFactsMatchDocumentedFields(t *testing.T) {
	source, err := builtinplugins.Source("cangyuan")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "cangyuan"})
	require.NoError(t, err)

	queryValue, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
		"baseUrl": "https://ai.cangyuansuanli.cn", "apiKey": "secret", "action": "image_generation", "taskId": "vendor/task",
	})
	require.NoError(t, err)
	query, ok := queryValue.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "https://ai.cangyuansuanli.cn/v1/images/generations/vendor%2Ftask", query["url"])
	_, err = plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
		"baseUrl": "https://other.example", "apiKey": "secret", "action": "image_generation", "taskId": "vendor-task",
	})
	require.ErrorContains(t, err, "requires an HTTPS cangyuansuanli.cn channel base URL")

	resultValue, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
		"id": "vendor-task", "status": "completed", "progress": 100,
		"data": []any{map[string]any{"url": "https://cdn.example/image.png"}},
	})
	require.NoError(t, err)
	result, ok := resultValue.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "SUCCESS", result["status"])

	factsValue, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
		"requestBody": map[string]any{
			"n": 2, "duration": 6, "quality": "xhigh", "size": "2048x2048", "resolution": "1080p",
			"reference_image_urls": []any{"https://example.com/1.png"},
			"reference_videos":     []any{"https://example.com/1.mp4"},
		},
		"usagePurpose": "facts",
	})
	require.NoError(t, err)
	facts, ok := factsValue.(map[string]any)
	require.True(t, ok)
	assert.EqualValues(t, 2, facts["n"])
	assert.EqualValues(t, 6, facts["vs"])
	assert.EqualValues(t, 1, facts["vref"])
	assert.EqualValues(t, 2, facts["ref"])
	assert.Equal(t, "1080p", facts["resolution"])
	assert.Equal(t, "xhigh", facts["quality"])
	assert.Equal(t, "2048x2048", facts["size"])

	completionValue, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", map[string]any{}, map[string]any{}, map[string]any{
		"usage": map[string]any{"completion_tokens": 4321},
	})
	require.NoError(t, err)
	completion, ok := completionValue.(map[string]any)
	require.True(t, ok)
	assert.EqualValues(t, 4321, completion["tokens"], "existing Seedance model formulas use u(\"tokens\")")

	artifactsValue, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{
		"status": "SUCCESS",
		"data": map[string]any{"data": []any{
			map[string]any{"url": "https://cdn.example/first.png"},
			map[string]any{"url": "https://cdn.example/second.png"},
		}},
	})
	require.NoError(t, err)
	artifacts, ok := artifactsValue.([]any)
	require.True(t, ok)
	require.Len(t, artifacts, 2)
	assert.Equal(t, map[string]any{"key": "image-1", "type": "image"}, artifacts[0])

	contentValue, err := plugin.Engine.Call(t.Context(), "buildContentRequest", map[string]any{
		"artifactKey":   "image-2",
		"clientRequest": map[string]any{"method": "GET"},
		"data": map[string]any{"data": []any{
			map[string]any{"url": "https://cdn.example/first.png"},
			map[string]any{"url": "https://cdn.example/second.png"},
		}},
	})
	require.NoError(t, err)
	content, ok := contentValue.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "https://cdn.example/second.png", content["url"])
	assert.Equal(t, true, content["credentialless"])

	imageRatios, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
		"model": "gpt-image-2", "requestBody": map[string]any{"n": 2}, "usagePurpose": "billing_ratios",
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"n": int64(2)}, imageRatios)
	generationRatios, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
		"model": "omni-fast", "requestBody": map[string]any{"n": 2}, "usagePurpose": "billing_ratios",
	})
	require.NoError(t, err)
	assert.Empty(t, generationRatios, "per-generation prices must not be multiplied by n")
}

func TestCangyuanMiniMaxH3ResolutionValidation(t *testing.T) {
	source, err := builtinplugins.Source("cangyuan")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "cangyuan"})
	require.NoError(t, err)
	assert.Equal(t, "1.1.2", plugin.Meta.Version)
	assert.Contains(t, plugin.Meta.Models, "MiniMax-H3")
	usageSchema, _ := plugin.Meta.UsageForModel("MiniMax-H3")
	assert.Equal(t, []string{"768P", "2K"}, usageSchema["resolution"].Enum)
	require.NoError(t, billing_setting.SmokeTestTaskExpr(
		`u("resolution") == "2K" ? tier("2K", 30) : tier("768P", 20)`,
		usageSchema,
	))

	hailuoSource, err := builtinplugins.Source("hailuo")
	require.NoError(t, err)
	sharedRegistry := jsplugin.NewRegistry()
	_, err = sharedRegistry.RegisterFactory(hailuoSource, jsplugin.Options{Key: "hailuo"})
	require.NoError(t, err)
	_, err = sharedRegistry.RegisterFactory(source, jsplugin.Options{Key: "cangyuan"})
	require.NoError(t, err)
	providers := sharedRegistry.Generation().PluginsByModel("MiniMax-H3")
	require.Len(t, providers, 2)
	assert.Equal(t, "cangyuan", providers[0].Meta.Key)
	assert.Equal(t, "hailuo", providers[1].Meta.Key)

	decode := func(model, upstreamModel string, body map[string]any) (map[string]any, error) {
		value, callErr := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": model, "upstreamModel": upstreamModel,
			"body": map[string]any{"kind": "json", "value": body},
		})
		if callErr != nil {
			return nil, callErr
		}
		return value.(map[string]any), nil
	}

	for _, tc := range []struct {
		name          string
		model         string
		upstreamModel string
		resolution    string
		want          string
	}{
		{"mm4 direct", "mm4-minimax-h3", "mm4-minimax-h3", "768p", "768P"},
		{"mm5 direct", "mm5-minimax-h3", "mm5-minimax-h3", "2k", "2K"},
		{"mapped public alias", "minimax-h3", "mm5-minimax-h3", "2K", "2K"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"model": tc.model, "prompt": "a lake", "resolution": tc.resolution}
			decoded, callErr := decode(tc.model, tc.upstreamModel, body)
			require.NoError(t, callErr)
			requestBody := decoded["requestBody"].(map[string]any)
			assert.Equal(t, tc.want, requestBody["resolution"])
			assert.Equal(t, tc.model, requestBody["model"], "the client-facing alias stays pinned")

			descriptorValue, callErr := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"baseUrl": "https://direct-api.cangyuansuanli.cn", "apiKey": "secret",
				"model": tc.model, "upstreamModel": tc.upstreamModel, "action": decoded["action"], "requestBody": requestBody,
			})
			require.NoError(t, callErr)
			descriptor := descriptorValue.(map[string]any)
			assert.Equal(t, "https://direct-api.cangyuansuanli.cn/v1/videos", descriptor["url"])
			assert.Equal(t, tc.upstreamModel, descriptor["body"].(map[string]any)["model"])
			assert.Equal(t, tc.want, descriptor["body"].(map[string]any)["resolution"])
		})
	}

	omitted, err := decode("minimax-h3", "mm4-minimax-h3", map[string]any{"model": "minimax-h3", "prompt": "a lake"})
	require.NoError(t, err)
	assert.NotContains(t, omitted["requestBody"], "resolution", "an omitted resolution stays omitted for the upstream default")

	for _, resolution := range []any{"720p", "1080P", "4K", "", nil, 768} {
		_, err = decode("minimax-h3", "mm5-minimax-h3", map[string]any{
			"model": "minimax-h3", "prompt": "a lake", "resolution": resolution,
		})
		require.ErrorContains(t, err, "resolution must be 768P or 2K for MiniMax H3")
	}

	seedance, err := decode("sd17-seedance-2.5", "sd17-seedance-2.5", map[string]any{
		"model": "sd17-seedance-2.5", "prompt": "a lake", "resolution": "1080p",
	})
	require.NoError(t, err)
	assert.Equal(t, "1080p", seedance["requestBody"].(map[string]any)["resolution"], "other video models remain passthrough")
}

// The uploaded variant deliberately keeps Seedance split from image routing.
func TestCangyuanUploadedBananaBillsDeliveredImages(t *testing.T) {
	source, err := os.ReadFile("optional/cangyuan/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(source), jsplugin.Options{})
	require.NoError(t, err)
	for _, name := range plugin.Meta.Models {
		assert.NotContains(t, name, "seedance")
	}
	for _, model := range []struct {
		name  string
		price string
		quota int
	}{
		{"gemini-3-pro-image-preview", "1.35", 675000},
		{"gemini-3.1-flash-image-preview", "1.20", 600000},
		{"gemini-nano-banana-3", "2.70", 1350000},
	} {
		t.Run(model.name, func(t *testing.T) {
			ctx := map[string]any{"model": model.name, "action": "image_edit", "requestBody": map[string]any{"n": 1, "quality": "2k"}}
			reserved, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
			require.NoError(t, err)
			facts := reserved.(map[string]any)
			assert.EqualValues(t, 1, facts["image_count"])
			for _, tc := range []struct {
				name  string
				data  any
				count int
			}{
				{"four payloads", []any{map[string]any{"url": "https://example.com/1"}, map[string]any{"url": "https://example.com/2"}, map[string]any{"url": "https://example.com/3"}, map[string]any{"url": "https://example.com/4"}}, 4},
				{"one object", map[string]any{"url": "https://example.com/1"}, 1},
				{"split payload and prompt", []any{map[string]any{"url": "https://example.com/1"}, map[string]any{"b64_json": "AAAA"}, map[string]any{"revised_prompt": "text only"}}, 1},
				{"no payload keeps reservation", []any{map[string]any{"revised_prompt": "text only"}}, 1},
			} {
				t.Run(tc.name, func(t *testing.T) {
					measured, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", ctx, map[string]any{"status": "SUCCESS"}, map[string]any{"data": tc.data})
					require.NoError(t, err)
					expr := `tier("2k", fixed(` + model.price + `)) * image_count`
					snap := &billingexpr.BillingSnapshot{ExprString: expr, ExprHash: billingexpr.ExprHashString(expr), ExprVersion: 1, GroupRatio: 1, QuotaPerUnit: 500000, UsageFacts: facts}
					actual, _, err := service.EvaluateTaskCompletionUsage(snap, measured.(map[string]any))
					require.NoError(t, err)
					assert.Equal(t, model.quota*tc.count, actual.ActualQuotaAfterGroup)
					assert.EqualValues(t, 1, snap.UsageFacts["n"], "completion must not mutate the frozen estimate")
				})
			}
			failed, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", ctx, map[string]any{"status": "FAILURE"}, map[string]any{"data": []any{map[string]any{"url": "https://example.com/1"}}})
			require.NoError(t, err)
			assert.NotContains(t, failed.(map[string]any), "image_count")
		})
	}
}
