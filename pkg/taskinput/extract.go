package taskinput

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// Extract reads only known client input fields, never headers, credentials,
// arbitrary metadata, output data, uploaded files or Base64 media.
// The already-decoded request stays immutable and is not serialized wholesale.
func Extract(value any, hasFiles bool) Inputs {
	out := extractor{Inputs: Inputs{Images: []string{}, Videos: []string{}, Limited: hasFiles}}
	out.readObject(value, 0)
	return out.Inputs
}

type extractor struct {
	Inputs
	visited        int
	referenceBytes int
}

func (out *extractor) text(value any) {
	s, ok := value.(string)
	if !ok || s == "" {
		return
	}
	if strings.Contains(strings.ToLower(s[:min(len(s), 256)]), ";base64,") {
		out.Limited = true
		return
	}
	remaining := 8192 - len(out.Prompt)
	if out.Prompt != "" {
		remaining--
		if remaining > 0 {
			out.Prompt += "\n"
		}
	}
	if remaining <= 0 {
		out.Limited = true
		return
	}
	if len(s) > remaining {
		s = s[:remaining]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		out.Limited = true
	}
	out.Prompt += s
}

func (out *extractor) references(value any, kind string) {
	out.visited++
	if out.visited > 4096 {
		out.Limited = true
		return
	}
	switch v := value.(type) {
	case []any:
		if len(v) > 16 {
			out.Limited = true
		}
		for _, item := range v[:min(len(v), 16)] {
			out.references(item, kind)
		}
	case []string:
		if len(v) > 16 {
			out.Limited = true
		}
		for _, item := range v[:min(len(v), 16)] {
			out.references(item, kind)
		}
	case map[string]any:
		out.references(v["url"], kind)
	case string:
		if v == "" {
			return
		}
		if len(v) > 2048 || strings.ContainsAny(v, "\\\r\n\t") {
			out.Limited = true
			return
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
			out.Limited = true
			return
		}
		target := &out.Images
		if kind == "video" {
			target = &out.Videos
		}
		if slices.Contains(*target, v) {
			return
		}
		if len(*target) >= 16 || out.referenceBytes+len(v) > 12<<10 {
			out.Limited = true
			return
		}
		out.referenceBytes += len(v)
		*target = append(*target, v)
	}
}

func (out *extractor) readObject(value any, depth int) {
	out.visited++
	if out.visited > 4096 {
		out.Limited = true
		return
	}
	if depth > 5 {
		out.Limited = true
		return
	}
	m, ok := value.(map[string]any)
	if !ok {
		return
	}
	out.text(m["prompt"])
	for _, field := range []string{"image", "images", "image_url", "image_urls", "reference", "reference_image_url", "reference_image_urls", "reference_images", "first_image_url", "last_image_url", "first_frame_image", "last_frame_image", "input_reference"} {
		out.references(m[field], "image")
	}
	for _, field := range []string{"video", "videos", "video_url", "video_urls", "reference_video_url", "reference_video_urls", "reference_videos"} {
		out.references(m[field], "video")
	}
	for _, field := range []string{"input", "metadata", "parameters"} {
		if field == "input" {
			out.text(m[field])
		}
		out.readObject(m[field], depth+1)
	}
	for _, field := range []string{"content", "contents", "messages", "input", "instances", "parts"} {
		values, ok := m[field].([]any)
		if !ok {
			continue
		}
		if len(values) > 64 {
			out.Limited = true
		}
		for _, value := range values[:min(len(values), 64)] {
			part, ok := value.(map[string]any)
			if !ok {
				continue
			}
			if role, _ := part["role"].(string); role == "assistant" || role == "model" || role == "system" || role == "developer" || role == "tool" {
				continue
			}
			out.text(part["text"])
			if text, ok := part["content"].(string); ok {
				out.text(text)
			}
			for _, key := range []string{"inline_data", "inlineData"} {
				if part[key] != nil {
					out.Limited = true
				}
			}
			for _, key := range []string{"file_data", "fileData"} {
				if file, ok := part[key].(map[string]any); ok {
					uri := file["file_uri"]
					if uri == nil {
						uri = file["fileUri"]
					}
					mime, _ := file["mime_type"].(string)
					if mime == "" {
						mime, _ = file["mimeType"].(string)
					}
					if strings.HasPrefix(mime, "image/") {
						out.references(uri, "image")
					} else if strings.HasPrefix(mime, "video/") {
						out.references(uri, "video")
					}
				}
			}
			out.readObject(part, depth+1)
		}
	}
}
