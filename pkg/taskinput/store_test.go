package taskinput

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInputExtraction(t *testing.T) {
	for _, tc := range []struct {
		name, body, prompt string
		images, videos     []string
		limited            bool
	}{
		{"image URL and secrets", `{"prompt":"edit it","image":["https://r2.example/a.png","https://r2.example/a.png","data:image/png;base64,DO-NOT-SAVE"],"api_key":"SECRET","metadata":{"token":"SECRET"},"data":{"prompt":"OUTPUT"}}`, "edit it", []string{"https://r2.example/a.png"}, nil, true},
		{"seedance typed content", `{"content":[{"type":"text","text":"move camera"},{"type":"image_url","image_url":{"url":"https://r2.example/a.png"}},{"type":"video_url","video_url":{"url":"https://r2.example/a.mp4"}}]}`, "move camera", []string{"https://r2.example/a.png"}, []string{"https://r2.example/a.mp4"}, false},
		{"minimax", `{"prompt":"animate","first_frame_image":"https://r2.example/a.png"}`, "animate", []string{"https://r2.example/a.png"}, nil, false},
		{"gemini", `{"contents":[{"role":"user","parts":[{"text":"edit"},{"fileData":{"mimeType":"image/png","fileUri":"https://r2.example/a.png"}},{"inlineData":{"data":"DO-NOT-SAVE"}}]}]}`, "edit", []string{"https://r2.example/a.png"}, nil, true},
		{"responses", `{"input":[{"role":"user","content":[{"type":"input_text","text":"edit"},{"type":"input_image","image_url":"https://r2.example/a.png"}]},{"role":"assistant","content":"OUTPUT"}]}`, "edit", []string{"https://r2.example/a.png"}, nil, false},
		{"unsafe references", `{"prompt":"safe","images":["javascript:alert(1)","https://name:password@example/a","file:///etc/passwd"],"reference_videos":["data:video/mp4;base64,NO"]}`, "safe", nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body any
			require.NoError(t, common.Unmarshal([]byte(tc.body), &body))
			before, err := common.Marshal(body)
			require.NoError(t, err)
			got := Extract(body, false)
			assert.Equal(t, tc.prompt, got.Prompt)
			assert.ElementsMatch(t, tc.images, got.Images)
			assert.ElementsMatch(t, tc.videos, got.Videos)
			assert.Equal(t, tc.limited, got.Limited)
			after, err := common.Marshal(body)
			require.NoError(t, err)
			assert.Equal(t, before, after)
			raw, err := common.Marshal(got)
			require.NoError(t, err)
			assert.NotContains(t, string(raw), "SECRET")
			assert.NotContains(t, string(raw), "DO-NOT-SAVE")
			assert.NotContains(t, string(raw), "OUTPUT")
		})
	}
	got := Extract(map[string]any{"prompt": strings.Repeat("图", 4000)}, true)
	assert.LessOrEqual(t, len(got.Prompt), 8192)
	assert.True(t, utf8.ValidString(got.Prompt))
	assert.True(t, got.Limited)
	nested := map[string]any{}
	nested["metadata"] = nested
	assert.True(t, Extract(nested, false).Limited, "bounded traversal must tolerate cycles too")
}

func TestInputFilesRetentionAndIsolation(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir, 7)
	require.NoError(t, err)
	now := time.Now().Truncate(time.Second)
	id := Identity{ID: 10, UserID: 20, TaskID: "../../cannot-escape", Submitted: now.Unix()}
	input := Extract(map[string]any{"prompt": "edit", "image": "https://r2.example/reference.png"}, false)
	require.NoError(t, store.Save(id, input, now))
	require.NoError(t, store.Close())
	store, err = New(dir, 7)
	require.NoError(t, err)
	defer store.Close()
	got, err := store.Read(id, now.Add(6*24*time.Hour))
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, input, *got)
	file, err := os.Stat(filepath.Join(dir, filename(id)))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), file.Mode().Perm())
	for _, other := range []Identity{{ID: 11, UserID: 20, TaskID: id.TaskID, Submitted: id.Submitted}, {ID: 10, UserID: 21, TaskID: id.TaskID, Submitted: id.Submitted}} {
		got, err = store.Read(other, now)
		require.NoError(t, err)
		assert.Nil(t, got)
	}
	got, err = store.Read(id, now.Add(7*24*time.Hour))
	require.NoError(t, err)
	assert.Nil(t, got, "expired files must not be served before the next sweep")
	unrelated := filepath.Join(dir, "keep.json")
	require.NoError(t, os.WriteFile(unrelated, []byte("keep"), 0600))
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.WriteFile(outside, []byte("keep"), 0600))
	link := filepath.Join(dir, strings.Repeat("f", 64)+".json")
	require.NoError(t, os.Symlink(outside, link))
	require.NoError(t, store.Cleanup(now.Add(7*24*time.Hour)))
	_, err = os.Stat(filepath.Join(dir, filename(id)))
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.FileExists(t, unrelated)
	assert.FileExists(t, outside)
	_, err = os.Lstat(link)
	assert.NoError(t, err)
	// Changing the policy to fewer days applies immediately after restart.
	require.NoError(t, store.Save(id, input, now))
	short, err := New(dir, 1)
	require.NoError(t, err)
	defer short.Close()
	got, err = short.Read(id, now.Add(2*24*time.Hour))
	require.NoError(t, err)
	assert.Nil(t, got)
	require.NoError(t, short.Cleanup(now.Add(2*24*time.Hour)))
	_, err = os.Stat(filepath.Join(dir, filename(id)))
	assert.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, store.Save(id, input, now))
	require.NoError(t, os.Remove(filepath.Join(dir, filename(id))))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, filename(id))))
	_, err = store.Read(id, now)
	assert.Error(t, err)
	assert.Error(t, store.Save(id, Inputs{Prompt: strings.Repeat("x", MaxRecordBytes)}, now))
}
