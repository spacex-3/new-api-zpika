package plugins_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	builtinplugins "github.com/QuantumNous/new-api/plugins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeedanceAdaptiveRatio(t *testing.T) {
	const model = "doubao-seedance-2-5-260628"
	for _, key := range []string{"maitoken-sdj", "seedance-jimeng"} {
		t.Run(key, func(t *testing.T) {
			source, err := os.ReadFile("optional/" + key + "/plugin.js")
			require.NoError(t, err)
			plugin, err := jsplugin.NewRegistry().RegisterFactory(string(source), jsplugin.Options{Key: key})
			require.NoError(t, err)
			for _, tc := range []struct {
				name           string
				params         map[string]any
				ratio, problem string
			}{
				{"text", map[string]any{"ratio": "adaptive"}, "16:9", ""},
				{"explicit size", map[string]any{"ratio": "adaptive", "size": "720x1280"}, "9:16", ""},
				{"fixed frame", map[string]any{"first_frame": "https://media.example/first", "ratio": "3:4"}, "3:4", ""},
				{"unresolved", map[string]any{"first_frame": "https://media.example/first", "last_frame": "https://media.example/last", "aspect_ratio": "adaptive"}, "", "unreadable"},
				{"bad ratio", map[string]any{"ratio": "2:7"}, "", "invalid"},
				{"missing ratio", map[string]any{"first_frame": "https://media.example/first"}, "", "invalid"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					ctx := map[string]any{"model": model, "body": map[string]any{"kind": "json", "value": map[string]any{"model": model, "prompt": "lake", "metadata": tc.params}}}
					decoded, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, ctx)
					require.NoError(t, err)
					native, err := plugin.Engine.CallPath(t.Context(), "native", []string{"createArkTask"}, ctx)
					require.NoError(t, err)
					assert.Equal(t, decoded, native)
					driver := map[string]any{"model": model, "requestBody": decoded.(map[string]any)["requestBody"]}
					desc, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", driver)
					if tc.problem != "" {
						require.NoError(t, err)
						assert.Equal(t, "https://dimensions.example.invalid/v1/ratio-error/"+tc.problem, desc.(map[string]any)["url"])
						return
					}
					require.NoError(t, err)
					assert.Equal(t, tc.ratio, desc.(map[string]any)["body"].(map[string]any)["ratio"])
					facts, err := plugin.Engine.Call(t.Context(), "extractUsage", driver)
					require.NoError(t, err)
					assert.EqualValues(t, 108000, facts.(map[string]any)["tokens"])
					assert.Equal(t, "none", facts.(map[string]any)["video_input"])
				})
			}
		})
	}
}

func TestSeedanceRelayDimensions(t *testing.T) {
	const model = "doubao-seedance-2-5-260628"
	const start = "https://media.example/start?name=图&v=1"
	const end = "https://media.example/end"
	mac := func(message, key string) string {
		h := hmac.New(sha256.New, []byte(key))
		h.Write([]byte(message))
		return hex.EncodeToString(h.Sum(nil))
	}
	for _, key := range []string{"maitoken-sdj", "seedance-jimeng"} {
		source, err := os.ReadFile("optional/" + key + "/plugin.js")
		require.NoError(t, err)
		plugin, err := jsplugin.NewRegistry().RegisterFactory(string(source), jsplugin.Options{Key: key})
		require.NoError(t, err)
		require.Equal(t, []string{"dimensions.example.invalid"}, plugin.Meta.AllowedHosts)
		for _, tc := range []struct {
			name  string
			w, h  int
			ratio string
		}{
			{"portrait", 720, 1280, "9:16"}, {"near portrait", 765, 1024, "3:4"}, {"square", 1024, 1024, "1:1"},
			{"landscape", 1280, 720, "16:9"}, {"ultrawide", 2100, 900, "21:9"}, {"landscape 4:3", 800, 600, "4:3"},
			{"references", 720, 1280, "9:16"}, {"same URL", 720, 1280, "9:16"},
			{"different frames", 720, 1280, "frames"}, {"bad header", 0, 1280, "unreadable"},
			{"offline", 0, 0, "unreadable"}, {"unauthorized", 0, 0, "unreadable"},
		} {
			t.Run(key+"/"+tc.name, func(t *testing.T) {
				last := end
				if tc.name == "same URL" {
					last = start
				}
				meta := map[string]any{"ratio": "adaptive", "content": []any{
					map[string]any{"type": "image_url", "role": "last_frame", "image_url": map[string]any{"url": last}},
					map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": start}},
				}}
				if tc.name == "references" {
					meta = map[string]any{"aspect_ratio": "adaptive", "reference_image_urls": []string{start, end}}
				}
				body := map[string]any{"prompt": "lake", "model": model, "metadata": meta}
				var urls []string
				ctx := jsplugin.WithFetcher(t.Context(), func(_ context.Context, r jsplugin.FetchRequest) (jsplugin.FetchResponse, error) {
					assert.Equal(t, "buildSubmitRequest", r.Hook)
					assert.Equal(t, "GET", r.Method)
					assert.Equal(t, "https://dimensions.example.invalid/v1/dimensions", r.URL)
					assert.Len(t, r.Headers, 3)
					encoded := r.Headers["X-Reference-Source"]
					raw, err := base64.RawURLEncoding.DecodeString(encoded)
					assert.NoError(t, err)
					urls = append(urls, string(raw))
					stamp := r.Headers["X-Reference-Timestamp"]
					assert.Regexp(t, "^[0-9]{10}$", stamp)
					assert.Equal(t, mac("GET /v1/dimensions\n"+stamp+"\n"+encoded, mac("zpika/seedance/image-dimensions/v1", "test-only")), r.Headers["X-Reference-Signature"])
					if tc.name == "offline" {
						return jsplugin.FetchResponse{}, errors.New("offline")
					}
					if tc.name == "unauthorized" {
						return jsplugin.FetchResponse{Status: 401}, nil
					}
					w, h := tc.w, tc.h
					if tc.name == "different frames" && string(raw) == end {
						w /= 2
						h /= 2
					}
					return jsplugin.FetchResponse{Status: 200, Body: []byte(fmt.Sprintf(`{"width":%d,"height":%d}`, w, h))}, nil
				})
				decoded, err := plugin.Engine.CallPath(ctx, "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": model, "body": map[string]any{"kind": "json", "value": body}})
				require.NoError(t, err)
				original := decoded.(map[string]any)["requestBody"].(map[string]any)
				driver := map[string]any{"model": model, "requestBody": original, "apiKey": "test-only", "baseUrl": "https://vendor.example"}
				desc, err := plugin.Engine.Call(ctx, "buildSubmitRequest", driver)
				require.NoError(t, err)
				d := desc.(map[string]any)
				assert.Equal(t, "adaptive", original["payload"].(map[string]any)["ratio"])
				if tc.ratio == "frames" || tc.ratio == "unreadable" {
					assert.Equal(t, map[string]any{"url": "https://dimensions.example.invalid/v1/ratio-error/" + tc.ratio, "method": "POST", "body": map[string]any{}}, d)
				} else {
					assert.Equal(t, "https://vendor.example/v1/videos", d["url"])
					submitted := d["body"].(map[string]any)
					assert.Equal(t, tc.ratio, submitted["ratio"])
					assert.Equal(t, original["payload"].(map[string]any)["content"], submitted["content"])
					facts, err := plugin.Engine.Call(ctx, "extractUsage", driver)
					require.NoError(t, err)
					assert.EqualValues(t, 108000, facts.(map[string]any)["tokens"])
					_, err = plugin.Engine.Call(ctx, "parseSubmitResponse", driver, map[string]any{"body": map[string]any{"id": "job"}})
					require.NoError(t, err)
				}
				if tc.name == "references" || tc.name == "same URL" || tc.ratio == "unreadable" {
					assert.Equal(t, []string{start}, urls)
				} else {
					assert.Equal(t, []string{start, end}, urls)
				}
			})
		}
	}
}

func TestMAITokenSDJStandaloneContracts(t *testing.T) {
	testOutputSecondsVideoPlugin(t, "maitoken-sdj", "https://api-direct.mai-token.com", []string{"sdj-2.0", "sdj-2.0-fast", "sdj-2.0-mini", "sdj-2.5"})
}

func TestSeedanceSelectStandaloneContracts(t *testing.T) {
	testOutputSecondsVideoPlugin(t, "seedance-select", "https://zexitongxue.com", []string{"seedance-select-2.0", "seedance-select-fast", "seedance-select-mini", "seedance-select-2.5"})
	source, err := os.ReadFile("optional/seedance-select/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(string(source), jsplugin.Options{Key: "seedance-select"})
	require.NoError(t, err)
	data := map[string]any{"content": map[string]any{"video_url": "https://cdn.example/video.mp4", "last_frame_url": "https://zexitongxue.com/seedance-media/last.png"}}
	v, err := plugin.Engine.Call(t.Context(), "listArtifacts", map[string]any{"status": "SUCCESS", "data": data})
	require.NoError(t, err)
	assert.Len(t, v, 2)
	v, err = plugin.Engine.Call(t.Context(), "buildContentRequest", map[string]any{"data": data, "artifactKey": "last_frame", "baseUrl": "https://zexitongxue.com", "apiKey": "test-only", "clientRequest": map[string]any{"method": "GET"}})
	require.NoError(t, err)
	assert.Equal(t, "https://zexitongxue.com/seedance-media/last.png", v.(map[string]any)["url"])
	assert.Equal(t, "Bearer test-only", v.(map[string]any)["headers"].(map[string]any)["Authorization"])
	v, err = plugin.Engine.CallPath(t.Context(), "native", []string{"arkTaskStatus"}, map[string]any{"model": "doubao-seedance-2-5-260628", "artifacts": map[string]any{"video": map[string]any{"url": "https://gateway.example/artifact"}}}, map[string]any{"task_id": "task_public", "status": "SUCCESS", "data": data})
	require.NoError(t, err)
	assert.Equal(t, "https://gateway.example/artifact", v.(map[string]any)["content"].(map[string]any)["video_url"])
}

func testOutputSecondsVideoPlugin(t *testing.T, key, baseURL string, upstreamModels []string) {
	t.Helper()
	source, err := os.ReadFile("optional/" + key + "/plugin.js")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	plugin, err := registry.RegisterFactory(string(source), jsplugin.Options{Key: key})
	require.NoError(t, err)
	originalSource, err := builtinplugins.Source("maitoken")
	require.NoError(t, err)
	original, err := registry.RegisterFactory(originalSource, jsplugin.Options{Key: "maitoken"})
	require.NoError(t, err)
	assert.Equal(t, original.Meta.Models, plugin.Meta.Models)
	assert.Equal(t, original.Meta.UsageSchema, plugin.Meta.UsageSchema)
	assert.Equal(t, original.Meta.UsageProfiles, plugin.Meta.UsageProfiles)

	decode := func(model string, body map[string]any) (map[string]any, error) {
		v, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": model, "body": map[string]any{"kind": "json", "value": body},
		})
		if err != nil {
			return nil, err
		}
		return v.(map[string]any), nil
	}
	const flagship = "doubao-seedance-2-5-260628"
	for _, tc := range []struct{ model, upstream string }{
		{"doubao-seedance-2-0-260128", upstreamModels[0]},
		{"doubao-seedance-2-0-fast-260128", upstreamModels[1]},
		{"doubao-seedance-2-0-mini-260615", upstreamModels[2]},
		{flagship, upstreamModels[3]},
	} {
		t.Run(tc.upstream, func(t *testing.T) {
			decoded, err := decode(tc.model, map[string]any{"prompt": "lake", "seconds": "5", "duration": 5,
				"metadata": map[string]any{"resolution": "480P", "referenceVideos": []any{"https://media.example/ref.mp4"}, "generateAudio": false}})
			require.NoError(t, err)
			assert.Equal(t, tc.model, decoded["model"])
			ctx := map[string]any{"model": tc.model, "baseUrl": baseURL + "/", "apiKey": "test-only", "requestBody": decoded["requestBody"]}
			for _, mapping := range []string{tc.model, tc.upstream} {
				ctx["upstreamModel"] = mapping
				v, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
				require.NoError(t, err)
				descriptor := v.(map[string]any)
				assert.Equal(t, baseURL+"/v1/videos", descriptor["url"])
				body := descriptor["body"].(map[string]any)
				assert.Equal(t, tc.upstream, body["model"])
				assert.Equal(t, false, body["generate_audio"])
				assert.NotContains(t, body, "metadata")
				assert.NotContains(t, body, "seconds")
				assert.Len(t, body["content"], 2)
			}
			v, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
			require.NoError(t, err)
			facts := v.(map[string]any)
			assert.EqualValues(t, 48037.5, facts["tokens"])
			assert.EqualValues(t, 5, facts["output_seconds"])
			assert.EqualValues(t, 0, facts["reference_seconds"])
			assert.Equal(t, "video", facts["video_input"])
		})
	}

	t.Run("native text and fixed frames", func(t *testing.T) {
		body := map[string]any{"model": flagship, "ratio": "9:16", "content": []any{
			map[string]any{"type": "text", "text": "preserve this prompt"},
			map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "http://media.example/first.png"}},
		}}
		v, err := plugin.Engine.CallPath(t.Context(), "native", []string{"createArkTask"}, map[string]any{"body": map[string]any{"kind": "json", "value": body}})
		require.NoError(t, err)
		payload := v.(map[string]any)["requestBody"].(map[string]any)["payload"].(map[string]any)
		assert.EqualValues(t, 5, payload["duration"])
		assert.Equal(t, "9:16", payload["ratio"])
		assert.Equal(t, body["content"], payload["content"])
	})
	for _, mode := range []string{"edit", "extend"} {
		t.Run(mode, func(t *testing.T) {
			v, err := decode(flagship, map[string]any{"prompt": "continue", "omni_reference_task_type": mode, "referenceVideos": "https://media.example/ref.mp4"})
			require.NoError(t, err)
			p := v["requestBody"].(map[string]any)["payload"].(map[string]any)
			assert.Equal(t, mode, p["omni_reference_task_type"])
			assert.NotContains(t, p, "ratio")
		})
	}
	t.Run("reject unsafe and unsupported requests", func(t *testing.T) {
		if key == "seedance-select" {
			_, err := decode(flagship, map[string]any{"prompt": "test", "ratio": "adaptive"})
			require.Error(t, err)
			_, err = decode(flagship, map[string]any{"prompt": "test", "first_image_url": "https://media.example/first.png"})
			require.Error(t, err)
		}
		for _, patch := range []map[string]any{
			{"duration": -1}, {"duration": 31}, {"duration": 1e100}, {"duration": true}, {"duration": 4.5},
			{"extra": map[string]any{"duration": -10}}, {"metadata": map[string]any{"frames": 999999999}},
			{"metadata": map[string]any{"resolution": "4k"}},
			{"last_image_url": "https://media.example/last.png"}, {"draft_task_id": "task_unowned"},
			{"seconds": "7", "duration": 5}, {"omni_reference_task_type": "edit"},
		} {
			body := map[string]any{"prompt": "test"}
			for key, value := range patch {
				body[key] = value
			}
			_, err := decode(flagship, body)
			require.Error(t, err, "%v", patch)
		}
		_, err := decode("doubao-seedance-2-0-fast-260128", map[string]any{"prompt": "test", "duration": 16})
		require.Error(t, err)
		_, err = decode("doubao-seedance-2-0-mini-260615", map[string]any{"prompt": "test", "duration": 4, "referenceVideos": "https://media.example/ref.mp4"})
		require.Error(t, err)
		_, err = plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{"model": flagship, "requestBody": map[string]any{"payload": map[string]any{"prompt": "bypass", "metadata": map[string]any{"duration": 9000}}}})
		require.Error(t, err)
	})

	t.Run("poll settlement and artifacts", func(t *testing.T) {
		ctx := map[string]any{"model": flagship, "state": map[string]any{"resolution": "720p"}}
		decoded, err := decode(flagship, map[string]any{"prompt": "lake", "resolution": "720p"})
		require.NoError(t, err)
		accepted, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"model": flagship, "requestBody": decoded["requestBody"]}, map[string]any{"body": map[string]any{"id": "task_vendor", "status": "queued"}})
		require.NoError(t, err)
		assert.Equal(t, "task_vendor", accepted.(map[string]any)["taskId"])
		assert.Equal(t, ctx["state"], accepted.(map[string]any)["state"])
		for _, tc := range []struct{ status, want string }{{"queued", "QUEUED"}, {"in_progress", "IN_PROGRESS"}, {"completed", "SUCCESS"}, {"succeeded", "SUCCESS"}, {"running", "IN_PROGRESS"}, {"failed", "FAILURE"}, {"unknown", "UNKNOWN"}} {
			v, err := plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"status": tc.status, "error": map[string]any{"message": "generation failed"}})
			require.NoError(t, err)
			assert.Equal(t, tc.want, v.(map[string]any)["status"])
		}
		for _, tc := range []struct {
			seconds any
			want    float64
		}{{4.25, 91800}, {"6", 129600}, {nil, 0}, {false, 0}, {"", 0}, {-1, 0}, {999999999, 0}} {
			v, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", ctx, nil, map[string]any{"status": "succeeded", "usage": map[string]any{"billing_seconds": tc.seconds, "total_tokens": 999999}})
			require.NoError(t, err)
			if tc.want == 0 {
				assert.Empty(t, v)
			} else {
				assert.EqualValues(t, tc.want, v.(map[string]any)["tokens"])
			}
		}
		v, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{"taskId": "task_upstream", "baseUrl": baseURL, "apiKey": "test-only"})
		require.NoError(t, err)
		assert.Equal(t, baseURL+"/v1/videos/task_upstream", v.(map[string]any)["url"])
		v, err = plugin.Engine.Call(t.Context(), "buildContentRequest", map[string]any{"data": map[string]any{"video_url": "https://cdn.example/output.mp4"}, "baseUrl": baseURL, "apiKey": "test-only", "clientRequest": map[string]any{"method": "GET"}})
		require.NoError(t, err)
		assert.Equal(t, true, v.(map[string]any)["credentialless"])
		assert.NotContains(t, v.(map[string]any), "headers")
		v, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, map[string]any{"model": flagship, "artifacts": map[string]any{"video": map[string]any{"url": "https://gateway.example/artifact"}}}, map[string]any{"task_id": "task_public", "status": "SUCCESS", "data": map[string]any{"model": upstreamModels[3], "video_url": "https://cdn.example/output.mp4"}})
		require.NoError(t, err)
		assert.Equal(t, flagship, v.(map[string]any)["model"])
		assert.Equal(t, "https://gateway.example/artifact", v.(map[string]any)["video_url"])
		v, err = plugin.Engine.CallPath(t.Context(), "native", []string{"arkTaskStatus"}, map[string]any{"model": flagship}, map[string]any{"task_id": "task_public", "status": "FAILURE", "fail_reason": "poll timed out", "data": map[string]any{"model": upstreamModels[3], "status": "in_progress"}})
		require.NoError(t, err)
		assert.Equal(t, "failed", v.(map[string]any)["status"])
		assert.Equal(t, flagship, v.(map[string]any)["model"])
		assert.Equal(t, "poll timed out", v.(map[string]any)["error"].(map[string]any)["message"])
	})
}

func TestMAITokenVideoEditAndArkContracts(t *testing.T) {
	source, err := builtinplugins.Source("maitoken")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "maitoken"})
	require.NoError(t, err)
	assert.Equal(t, "1.1.5", plugin.Meta.Version)
	assert.ElementsMatch(t, []string{
		"doubao-seedance-2-0-260128",
		"doubao-seedance-2-0-fast-260128",
		"doubao-seedance-2-0-mini-260615",
		"doubao-seedance-2-5-260628",
	}, plugin.Meta.Models)

	editContext := map[string]any{
		"model":         "doubao-seedance-2-5-260628",
		"upstreamModel": "doubao-seedance-2-5",
		"body": map[string]any{
			"kind": "json",
			"value": map[string]any{
				"model":          "doubao-seedance-2-5-260628",
				"mode":           "video_edit",
				"prompt":         "change daylight to night",
				"video_urls":     []any{"https://media.example/source.mp4"},
				"image_urls":     []any{"https://media.example/reference.png"},
				"resolution":     "720p",
				"duration":       8,
				"generate_audio": true,
			},
		},
	}
	decodedValue, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, editContext)
	require.NoError(t, err)
	decoded := decodedValue.(map[string]any)
	requestBody := decoded["requestBody"].(map[string]any)
	payload := requestBody["payload"].(map[string]any)
	assert.Equal(t, "video_edit", requestBody["transport"])
	assert.Equal(t, "video-v1", payload["contract_version"])
	editUsageValue, err := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
		"model": "doubao-seedance-2-5-260628", "upstreamModel": "doubao-seedance-2-5", "requestBody": requestBody,
	})
	require.NoError(t, err)
	editUsage := editUsageValue.(map[string]any)
	assert.EqualValues(t, 172800, editUsage["tokens"])
	assert.EqualValues(t, 8, editUsage["output_seconds"])
	assert.EqualValues(t, 0, editUsage["reference_seconds"])
	assert.Equal(t, "video", editUsage["video_input"])

	submitValue, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"baseUrl": "https://api.mai-token.com", "apiKey": "secret", "model": "doubao-seedance-2-5-260628",
		"upstreamModel": "doubao-seedance-2-5", "action": "image_to_video", "requestBody": requestBody,
	})
	require.NoError(t, err)
	submit := submitValue.(map[string]any)
	assert.Equal(t, "https://api.mai-token.com/v1/videos", submit["url"])
	assert.Equal(t, "doubao-seedance-2-5", submit["body"].(map[string]any)["model"])

	parsedValue, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", map[string]any{"requestBody": requestBody}, map[string]any{
		"status": 202, "body": map[string]any{"id": "upstream-edit", "status": "queued"},
	})
	require.NoError(t, err)
	parsed := parsedValue.(map[string]any)
	assert.Equal(t, "upstream-edit", parsed["taskId"])
	assert.Equal(t, "video_edit", parsed["state"].(map[string]any)["transport"])

	queryValue, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", map[string]any{
		"baseUrl": "https://api.mai-token.com", "apiKey": "secret", "taskId": "upstream/edit", "state": parsed["state"],
	})
	require.NoError(t, err)
	assert.Equal(t, "https://api.mai-token.com/v1/videos/upstream%2Fedit", queryValue.(map[string]any)["url"])

	resultValue, err := plugin.Engine.Call(t.Context(), "parseTaskResult", map[string]any{}, map[string]any{
		"status": "completed", "progress": 100,
		"result": map[string]any{"url": "https://api.mai-token.com/v1/videos/upstream-edit/content"},
	})
	require.NoError(t, err)
	assert.Equal(t, "SUCCESS", resultValue.(map[string]any)["status"])

	usageValue, err := plugin.Engine.Call(t.Context(), "extractUsageOnComplete", map[string]any{}, map[string]any{}, map[string]any{
		"status":  "completed",
		"billing": map[string]any{"billing_tokens": 543210, "output_seconds": 8, "reference_seconds": 8, "resolution": "720p"},
		"usage":   map[string]any{"completion_tokens": 1},
	})
	require.NoError(t, err)
	usage := usageValue.(map[string]any)
	assert.EqualValues(t, 543210, usage["tokens"], "MAI duration-conversion billing must override raw usage")
	assert.EqualValues(t, 8, usage["output_seconds"])
	assert.EqualValues(t, 8, usage["reference_seconds"])

	contentValue, err := plugin.Engine.Call(t.Context(), "buildContentRequest", map[string]any{
		"baseUrl": "https://api.mai-token.com", "apiKey": "secret", "artifactKey": "video",
		"clientRequest": map[string]any{"method": "GET"},
		"data":          map[string]any{"video_url": "/v1/videos/upstream-edit/content"},
	})
	require.NoError(t, err)
	content := contentValue.(map[string]any)
	assert.Equal(t, "https://api.mai-token.com/v1/videos/upstream-edit/content", content["url"])
	assert.Equal(t, map[string]any{"Authorization": "Bearer secret"}, content["headers"])

	arkValue, err := plugin.Engine.CallPath(t.Context(), "native", []string{"createArkTask"}, map[string]any{
		"body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "doubao-seedance-2-5-260628", "content": []any{map[string]any{"type": "text", "text": "lake"}},
			"resolution": "720p", "duration": 4,
		}},
	})
	require.NoError(t, err)
	arkRequest := arkValue.(map[string]any)["requestBody"].(map[string]any)
	arkSubmitValue, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
		"baseUrl": "https://api.mai-token.com", "apiKey": "secret", "model": "doubao-seedance-2-5-260628",
		"upstreamModel": "doubao-seedance-2-5", "action": "text_to_video", "requestBody": arkRequest,
	})
	require.NoError(t, err)
	assert.Equal(t, "https://api.mai-token.com/api/v3/contents/generations/tasks", arkSubmitValue.(map[string]any)["url"])
}

func TestMAITokenVideoGenerationModelsAndUsage(t *testing.T) {
	source, err := builtinplugins.Source("maitoken")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "maitoken"})
	require.NoError(t, err)

	tests := []struct {
		name            string
		model           string
		upstreamModel   string
		resolution      string
		duration        int
		referenceVideos []any
		wantTokens      float64
		wantVideoInput  string
	}{
		{"2.0 4k", "doubao-seedance-2-0-260128", "doubao-seedance-2-0-260128", "4k", 4, nil, 777600, "none"},
		{"2.5 reference video", "doubao-seedance-2-5-260628", "doubao-seedance-2-5", "1080p", 5, []any{"https://media.example/reference.mp4"}, 243000, "video"},
		{"fast", "doubao-seedance-2-0-fast-260128", "doubao-seedance-2.0-fast", "720p", 6, nil, 129600, "none"},
		{"mini auto duration", "doubao-seedance-2-0-mini-260615", "doubao-seedance-2.0-mini", "480p", -1, nil, 144112.5, "none"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := map[string]any{
				"model": test.model, "prompt": "lake at sunrise", "duration": test.duration,
				"metadata": map[string]any{"resolution": test.resolution, "ratio": "16:9", "reference_videos": test.referenceVideos},
			}
			decodedValue, callErr := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
				"model": test.model, "upstreamModel": test.upstreamModel, "body": map[string]any{"kind": "json", "value": body},
			})
			require.NoError(t, callErr)
			decoded := decodedValue.(map[string]any)
			requestBody := decoded["requestBody"].(map[string]any)
			assert.Equal(t, "ark", requestBody["transport"])
			payload := requestBody["payload"].(map[string]any)
			assert.Equal(t, test.resolution, payload["resolution"])
			assert.Equal(t, "16:9", payload["ratio"])
			assert.NotContains(t, payload, "metadata")
			assert.NotContains(t, payload, "prompt")
			content := payload["content"].([]any)
			assert.Equal(t, map[string]any{"type": "text", "text": "lake at sunrise"}, content[0])
			if len(test.referenceVideos) > 0 {
				require.Len(t, content, 2)
				assert.Equal(t, map[string]any{
					"type": "video_url", "role": "reference_video",
					"video_url": map[string]any{"url": "https://media.example/reference.mp4"},
				}, content[1])
			} else {
				assert.Len(t, content, 1)
			}

			submitValue, callErr := plugin.Engine.Call(t.Context(), "buildSubmitRequest", map[string]any{
				"baseUrl": "https://api.mai-token.com", "apiKey": "secret", "model": test.model,
				"upstreamModel": test.upstreamModel, "action": decoded["action"], "requestBody": requestBody,
			})
			require.NoError(t, callErr)
			submit := submitValue.(map[string]any)
			assert.Equal(t, "https://api.mai-token.com/api/v3/contents/generations/tasks", submit["url"])
			assert.Equal(t, test.upstreamModel, submit["body"].(map[string]any)["model"])

			usageValue, callErr := plugin.Engine.Call(t.Context(), "extractUsage", map[string]any{
				"model": test.model, "upstreamModel": test.upstreamModel, "requestBody": requestBody,
			})
			require.NoError(t, callErr)
			usage := usageValue.(map[string]any)
			assert.InDelta(t, test.wantTokens, usage["tokens"], 0.001)
			assert.EqualValues(t, 0, usage["reference_seconds"])
			assert.Equal(t, test.wantVideoInput, usage["video_input"])
		})
	}

	_, err = plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
		"model": "doubao-seedance-2-0-fast-260128",
		"body": map[string]any{"kind": "json", "value": map[string]any{
			"model": "doubao-seedance-2-0-fast-260128", "prompt": "lake", "duration": 16, "resolution": "1080p",
		}},
	})
	require.Error(t, err)
}

func TestMAITokenConvertsCanvasSeedanceReferences(t *testing.T) {
	source, err := builtinplugins.Source("maitoken")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().RegisterFactory(source, jsplugin.Options{Key: "maitoken"})
	require.NoError(t, err)

	decode := func(content []any) map[string]any {
		value, callErr := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": "doubao-seedance-2-5-260628",
			"body": map[string]any{"kind": "json", "value": map[string]any{
				"model": "doubao-seedance-2-5-260628", "prompt": "follow the references", "duration": 5, "seconds": "5",
				"metadata": map[string]any{"resolution": "720p", "ratio": "16:9", "generate_audio": true, "content": content},
			}},
		})
		require.NoError(t, callErr)
		return value.(map[string]any)
	}

	ordinary := decode([]any{
		map[string]any{"type": "image_url", "role": "reference_image", "image_url": map[string]any{"url": "https://media.example/image.png"}},
		map[string]any{"type": "video_url", "role": "reference_video", "video_url": map[string]any{"url": "https://media.example/video.mp4"}},
		map[string]any{"type": "audio_url", "role": "reference_audio", "audio_url": map[string]any{"url": "https://media.example/audio.mp3"}},
	})
	assert.Equal(t, "image_to_video", ordinary["action"])
	requestBody := ordinary["requestBody"].(map[string]any)
	assert.Equal(t, "ark", requestBody["transport"])
	payload := requestBody["payload"].(map[string]any)
	assert.Equal(t, "16:9", payload["ratio"])
	assert.Equal(t, []any{
		map[string]any{"type": "text", "text": "follow the references"},
		map[string]any{"type": "image_url", "role": "reference_image", "image_url": map[string]any{"url": "https://media.example/image.png"}},
		map[string]any{"type": "video_url", "role": "reference_video", "video_url": map[string]any{"url": "https://media.example/video.mp4"}},
		map[string]any{"type": "audio_url", "role": "reference_audio", "audio_url": map[string]any{"url": "https://media.example/audio.mp3"}},
	}, payload["content"])
	assert.NotContains(t, payload, "metadata")
	assert.NotContains(t, payload, "seconds")
	assert.NotContains(t, payload, "reference_videos")

	frames := decode([]any{
		map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "https://media.example/first.png"}},
		map[string]any{"type": "image_url", "role": "last_frame", "image_url": map[string]any{"url": "https://media.example/last.png"}},
	})
	framePayload := frames["requestBody"].(map[string]any)["payload"].(map[string]any)
	assert.Equal(t, "adaptive", framePayload["ratio"])
	assert.Equal(t, []any{
		map[string]any{"type": "text", "text": "follow the references"},
		map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "https://media.example/first.png"}},
		map[string]any{"type": "image_url", "role": "last_frame", "image_url": map[string]any{"url": "https://media.example/last.png"}},
	}, framePayload["content"])
	assert.NotContains(t, framePayload, "first_image_url")
	assert.NotContains(t, framePayload, "last_image_url")
}

func TestSeedanceJimengStandalone(t *testing.T) {
	source, err := os.ReadFile("optional/seedance-jimeng/plugin.js")
	require.NoError(t, err)
	p, err := jsplugin.NewRegistry().RegisterFactory(string(source), jsplugin.Options{Key: "seedance-jimeng"})
	require.NoError(t, err)
	const base = "https://upstream.example"
	const flagship = "doubao-seedance-2-5-260628"
	dec := func(m string, b map[string]any) (any, error) {
		return p.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{"model": m, "body": map[string]any{"kind": "json", "value": b}})
	}
	for model, target := range map[string]string{flagship: "2.5", "doubao-seedance-2-0-260128": "2.0", "doubao-seedance-2-0-fast-260128": "fast", "doubao-seedance-2-0-mini-260615": "mini"} {
		for _, video := range []bool{false, true} {
			req := map[string]any{"prompt": "lake", "duration": 15, "resolution": "720p", "ratio": "16:9", "images": []any{"https://media.example/a.jpg"}, "generate_audio": false}
			if video {
				req["referenceVideos"] = "https://media.example/a.mp4"
			}
			v, err := dec(model, req)
			require.NoError(t, err)
			ctx := map[string]any{"model": model, "upstreamModel": "seedance-jimeng-" + target, "baseUrl": base, "requestBody": v.(map[string]any)["requestBody"]}
			v, err = p.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
			require.NoError(t, err)
			desc := v.(map[string]any)
			assert.Equal(t, base+"/v1/videos", desc["url"])
			body := desc["body"].(map[string]any)
			assert.Equal(t, ctx["upstreamModel"], body["model"])
			assert.Equal(t, false, body["generate_audio"])
			v, err = p.Engine.Call(t.Context(), "extractUsage", ctx)
			require.NoError(t, err)
			facts := v.(map[string]any)
			assert.EqualValues(t, 324000, facts["tokens"])
			assert.Equal(t, map[bool]string{true: "video", false: "none"}[video], facts["video_input"])
		}
	}
	for _, params := range []map[string]any{
		{"metadata": map[string]any{"video_urls": "https://media.example/x.mp4", "duration": 5, "ratio": "16:9"}},
		{"videos": "https://media.example/x.mp4", "duration": 30, "ratio": "1:1"},
		{"duration": 31}, {"duration": -1}, {"frames": 100}, {"extra": map[string]any{"draft_task_id": "unowned"}},
		{"parameters": map[string]any{"duration": 30}}, {"fps": 48},
	} {
		params["prompt"] = "lake"
		_, err = dec(flagship, params)
		require.Error(t, err)
	}
	ctx := map[string]any{"model": flagship, "taskId": "task_vendor", "state": map[string]any{"resolution": "720p"}}
	for _, st := range []string{"not_start", "submitted", "queued", "pending"} {
		v, err := p.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"status": st, "pending": true})
		require.NoError(t, err)
		assert.Equal(t, "QUEUED", v.(map[string]any)["status"])
	}
	for _, tc := range []struct {
		res     string
		minimum int
	}{{"480p", 26}, {"720p", 12}, {"1080p", 14}} {
		req := map[string]any{"model": flagship, "resolution": tc.res, "duration": tc.minimum, "ratio": "16:9", "content": []any{
			map[string]any{"type": "text", "text": "lake"},
			map[string]any{"type": "video_url", "role": "reference_video", "video_url": map[string]any{"url": "https://media.example/video.mp4"}},
		}}
		native := map[string]any{"body": map[string]any{"kind": "json", "value": req}}
		_, err = p.Engine.CallPath(t.Context(), "native", []string{"createArkTask"}, native)
		require.NoError(t, err)
		req["duration"] = tc.minimum - 1
		_, err = p.Engine.CallPath(t.Context(), "native", []string{"createArkTask"}, native)
		require.ErrorContains(t, err, "unsupported reference video")
	}
	data := map[string]any{"status": "completed", "usage": map[string]any{"reference_tokens": 972000, "output_video_duration": 15, "billing_seconds": 45}, "metadata": map[string]any{"url": "/video.mp4", "jm_video_url": "https://cdn.example/private"}}
	v, err := p.Engine.Call(t.Context(), "extractUsageOnComplete", ctx, nil, data)
	require.NoError(t, err)
	assert.EqualValues(t, 324000, v.(map[string]any)["tokens"])
	v, err = p.Engine.Call(t.Context(), "parseTaskResult", ctx, data)
	require.NoError(t, err)
	assert.Equal(t, "SUCCESS", v.(map[string]any)["status"])
	for _, url := range []string{"/video.mp4", "https://cdn.example/file.mp4", ""} {
		v, err = p.Engine.Call(t.Context(), "buildContentRequest", map[string]any{"upstreamTaskId": "task_vendor", "artifactKey": "video", "baseUrl": base, "apiKey": "test-only", "clientRequest": map[string]any{"method": "GET"}, "data": map[string]any{"metadata": map[string]any{"url": url}}})
		require.NoError(t, err)
		d := v.(map[string]any)
		if url == "https://cdn.example/file.mp4" {
			assert.NotContains(t, d, "headers")
			assert.Equal(t, true, d["credentialless"])
		} else {
			assert.Equal(t, "Bearer test-only", d["headers"].(map[string]any)["Authorization"])
			if url == "" {
				assert.Equal(t, base+"/v1/videos/task_vendor/content", d["url"])
			}
		}
	}
	v, err = p.Engine.Call(t.Context(), "buildContentRequest", map[string]any{
		"upstreamTaskId": "task_vendor", "artifactKey": "video", "baseUrl": base, "apiKey": "test-only",
		"clientRequest": map[string]any{"method": "GET"},
		"data":          map[string]any{"jm_video_url": base + "/direct.mp4"},
	})
	require.NoError(t, err)
	assert.Equal(t, true, v.(map[string]any)["credentialless"])
	assert.NotContains(t, v, "headers")
	ctx["artifacts"] = map[string]any{"video": map[string]any{"url": "https://gateway.example/video"}}
	v, err = p.Engine.CallPath(t.Context(), "native", []string{"arkTaskStatus"}, ctx, map[string]any{"task_id": "task_public", "status": "SUCCESS", "data": data})
	require.NoError(t, err)
	assert.NotContains(t, v, "metadata")
	assert.Equal(t, "https://gateway.example/video", v.(map[string]any)["content"].(map[string]any)["video_url"])
	v, err = p.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"status": "failed", "error": map[string]any{"message": "invalid https://cdn.example/private"}})
	require.NoError(t, err)
	assert.Equal(t, "FAILURE", v.(map[string]any)["status"])
	assert.NotContains(t, v.(map[string]any)["reason"], "cdn.example")
}
