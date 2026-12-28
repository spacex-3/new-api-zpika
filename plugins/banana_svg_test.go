package plugins_test

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/stretchr/testify/require"
)

func TestBananaSVGIsolation(t *testing.T) {
	src, err := os.ReadFile("optional/banana-svg/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.NewRegistry().Register(string(src), jsplugin.Options{})
	require.NoError(t, err)
	const model = "gemini-nano-banana-3-svg"
	decode := func(body map[string]any) (any, error) {
		body["prompt"] = "poster"
		return plugin.Engine.CallPath(t.Context(), "protocols", []string{"openai_image", "decodeRequest"}, map[string]any{
			"model": model, "body": map[string]any{"kind": "json", "value": body}})
	}
	for _, invalid := range []map[string]any{
		{"quality": "8k"}, {"task": "UPSCALE"}, {"n": 2}, {"background": "transparent", "task": "svg_layering"},
		{"image": "https://example.org/art.svg"}, {"images": make([]string, 15)}, {"background": "transparent", "output_format": "jpeg"},
	} {
		_, err := decode(invalid)
		require.Error(t, err)
	}
	for _, mode := range []map[string]any{{"background": "transparent"}, {"task": "bitmap_layers"}} {
		decoded, err := decode(mode)
		require.NoError(t, err)
		require.NotContains(t, decoded.(map[string]any)["requestBody"], "task")
	}
	value, err := decode(map[string]any{"quality": "2K", "images": []string{"https://example.org/a.png"}})
	require.NoError(t, err)
	ctx := value.(map[string]any)
	ctx["baseUrl"] = "https://direct-api.cangyuansuanli.cn"
	request, err := plugin.Engine.Call(t.Context(), "buildSubmitRequest", ctx)
	require.NoError(t, err)
	body := request.(map[string]any)["body"].(map[string]any)
	require.Equal(t, "gemini-nano-banana-3@ID38675", body["model"])
	require.Equal(t, "svg_layering", body["task"])
	require.Equal(t, true, body["async"])
	require.Equal(t, "image_edit", ctx["action"])
	facts, err := plugin.Engine.Call(t.Context(), "extractUsage", ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, facts.(map[string]any)["jobs"])
	submit, err := plugin.Engine.Call(t.Context(), "parseSubmitResponse", ctx, map[string]any{"body": map[string]any{"id": "private"}})
	require.NoError(t, err)
	ctx["state"] = submit.(map[string]any)["state"]
	result := map[string]any{"status": "completed", "data": []any{map[string]any{"url": "https://example.org/art.svg"}}}
	parsed, err := plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, result)
	require.NoError(t, err)
	require.Equal(t, "FAILURE", parsed.(map[string]any)["status"])
	result["data"] = append(result["data"].([]any), map[string]any{"url": "https://example.org/art.png"})
	parsed, err = plugin.Engine.Call(t.Context(), "parseTaskResult", ctx, result)
	require.NoError(t, err)
	require.Equal(t, "SUCCESS", parsed.(map[string]any)["status"])
	task := map[string]any{"task_id": "public", "status": "SUCCESS", "data": result, "state": ctx["state"]}
	arts, err := plugin.Engine.Call(t.Context(), "listArtifacts", task)
	require.NoError(t, err)
	require.Len(t, arts, 2)
	ctx["artifacts"] = map[string]any{"image-1": map[string]any{"url": "signed1"}, "image-2": map[string]any{"url": "signed2"}}
	out, err := plugin.Engine.CallPath(t.Context(), "native", []string{"imageTask"}, ctx, task)
	require.NoError(t, err)
	require.Equal(t, model, out.(map[string]any)["model"])
	require.Equal(t, []any{map[string]any{"url": "signed1"}, map[string]any{"url": "signed2"}}, out.(map[string]any)["data"])
}
