package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/require"
)

func TestMusePricingAndMedia(t *testing.T) {
	src, err := os.ReadFile("optional/muse/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(src), jsplugin.Options{})
	require.NoError(t, err)
	for _, tc := range []struct {
		model           string
		duration, units int
		field           string
	}{
		{"muse-video-2.0", 0, 4, "seconds"}, {"muse-video-2.0", 30, 30, "seconds"},
		{"muse-video-2.0", 3, 0, ""}, {"muse-video-2.0", 31, 0, ""},
		{"muse-video-60s", 1, 1, "jobs"}, {"muse-video-60s", 60, 1, "jobs"}, {"muse-video-60s", 61, 0, ""},
		{"muse-image-2.0", 0, 1, "jobs"},
	} {
		proto := "openai_video"
		body := map[string]any{"prompt": "fruits", "jobs": 100, "metadata": map[string]any{"duration": 100}}
		if tc.model == "muse-image-2.0" {
			proto = "openai_image"
			body["images"] = []any{"https://example.org/ref.jpg"}
		}
		if tc.duration != 0 {
			body["duration"] = tc.duration
		}
		ctx := map[string]any{"model": tc.model, "body": map[string]any{"kind": "json", "value": body}}
		v, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{proto, "decodeRequest"}, ctx)
		if tc.units == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		x := v.(map[string]any)
		req := x["requestBody"].(map[string]any)
		require.NotContains(t, req, "metadata")
		require.NotContains(t, req, "jobs")
		if proto == "openai_image" {
			require.Equal(t, "image_edit", x["action"])
			require.Equal(t, true, req["async"])
		}
		facts, err := plugin.Engine.Call(t.Context(), "extractUsage", v)
		require.NoError(t, err)
		require.EqualValues(t, tc.units, facts.(map[string]any)[tc.field])
	}
}

func TestMuseVideoReferencesAndDelivery(t *testing.T) {
	src, err := os.ReadFile("optional/muse/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(src), jsplugin.Options{})
	require.NoError(t, err)
	const short = "muse-video-2.0"
	const long = "muse-video-60s"
	const ref = "https://example.org/ref.jpg"
	decode := func(model string, body map[string]any) (any, error) {
		body["prompt"] = "fruit"
		return plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "decodeRequest"}, map[string]any{
			"model": model, "body": map[string]any{"kind": "json", "value": body}})
	}
	for _, invalid := range []map[string]any{
		{"duration": 4.5}, {"duration": 4, "seconds": 10}, {"reference_image_urls": []string{"http://example.org/ref.jpg"}},
		{"previous_video": "https://example.org/in.mp4"}, {"reference_audios": []string{"https://example.org/in.wav"}},
		{"aspect_ratio": "21:9"}, {"reference_image_urls": []string{ref, ref, ref, ref, ref}},
	} {
		_, err = decode(long, invalid)
		require.Error(t, err)
	}
	req, err := decode(short, map[string]any{"aspect_ratio": "21:9", "seconds": 5, "reference_image_urls": []string{ref}, "mute_voice": true})
	require.NoError(t, err)
	ctx := req.(map[string]any)
	require.Equal(t, "image_to_video", ctx["action"])
	require.EqualValues(t, 5, ctx["requestBody"].(map[string]any)["duration"])
	ctx["baseUrl"] = "https://direct-api.cangyuansuanli.cn"
	ctx["taskId"] = "private"
	query, err := plugin.Engine.Call(t.Context(), "buildQueryRequest", ctx)
	require.NoError(t, err)
	require.Equal(t, "https://direct-api.cangyuansuanli.cn/v1/videos/private", query.(map[string]any)["url"])
	for _, state := range []string{"failed", "expired", "completed"} {
		parsed, err := plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, map[string]any{"status": state})
		require.NoError(t, err)
		require.Equal(t, "FAILURE", parsed.(map[string]any)["status"])
	}
	result := map[string]any{"id": "private", "status": "completed", "video_url": "https://example.org/private.mp4"}
	parsed, err := plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, result)
	require.NoError(t, err)
	require.Equal(t, "SUCCESS", parsed.(map[string]any)["status"])
	task := map[string]any{"task_id": "public", "status": "SUCCESS", "data": result, "action": "image_to_video"}
	arts, err := plugin.Engine.Call(t.Context(), "listArtifacts", task)
	require.NoError(t, err)
	require.Len(t, arts, 1)
	ctx["artifacts"] = map[string]any{"video": map[string]any{"url": "signed"}}
	out, err := plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_video", "render"}, ctx, task)
	require.NoError(t, err)
	require.Equal(t, "public", out.(map[string]any)["id"])
	require.Equal(t, "signed", out.(map[string]any)["video_url"])
	ctx["data"] = result
	ctx["artifactKey"] = "video"
	ctx["clientRequest"] = map[string]any{"method": "GET"}
	download, err := plugin.Engine.Call(t.Context(), "buildContentRequest", ctx)
	require.NoError(t, err)
	require.Equal(t, true, download.(map[string]any)["credentialless"])
	require.NotContains(t, download, "headers")
}
