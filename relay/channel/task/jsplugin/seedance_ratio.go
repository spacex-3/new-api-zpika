package jsplugin

import (
	"context"
	"errors"
	"image"
	"io"
	"maps"
	"math"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// Only the selected channel probes media. Neither candidate decoding nor
// usage extraction performs I/O. Never mutate the stored request or its URLs.
func resolveSeedanceRatio(ctx context.Context, key string, driver map[string]any, probe func(context.Context, string) (image.Config, error)) error {
	if key != "maitoken-sdj" && key != "seedance-jimeng" {
		return nil
	}
	body, _ := driver["requestBody"].(map[string]any)
	payload, _ := body["payload"].(map[string]any)
	if payload["ratio"] != "adaptive" {
		return nil
	}
	items, _ := payload["content"].([]any)
	var first image.Config
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var last string
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if item["type"] != "image_url" {
			continue
		}
		ref, _ := item["image_url"].(map[string]any)
		url, _ := ref["url"].(string)
		if item["role"] == "last_frame" {
			last = url
			continue
		}
		if first.Width != 0 {
			continue
		}
		cfg, err := probe(ctx, url)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return errors.New("Cannot read image dimensions for adaptive ratio. Check the image URL or set ratio explicitly (e.g. 16:9 or 9:16).")
		}
		first = cfg
		if item["role"] != "first_frame" {
			break
		}
	}
	if first.Width == 0 {
		return nil
	}
	if last != "" {
		end, err := probe(ctx, last)
		if err != nil {
			return errors.New("Cannot read the last frame dimensions. Check its URL or set ratio explicitly.")
		}
		if first.Width != end.Width || first.Height != end.Height {
			return errors.New("First and last frames must have the same pixel dimensions for adaptive ratio.")
		}
	}
	// Minimize proportional error among supported shapes without resizing the input.
	shape := float64(first.Width) / float64(first.Height)
	best := math.Inf(1)
	var ratio string
	for _, r := range []struct {
		name  string
		value float64
	}{
		{"9:16", 9.0 / 16}, {"3:4", 3.0 / 4}, {"1:1", 1},
		{"4:3", 4.0 / 3}, {"16:9", 16.0 / 9}, {"21:9", 21.0 / 9},
	} {
		if distance := math.Abs(math.Log(shape / r.value)); distance < best {
			best, ratio = distance, r.name
		}
	}
	resolved := maps.Clone(payload)
	resolved["ratio"] = ratio
	request := maps.Clone(body)
	request["payload"] = resolved
	driver["requestBody"] = request
	return nil
}

func seedanceImageHeader(ctx context.Context, raw string) (image.Config, error) {
	var empty image.Config
	fail := errors.New("image header unavailable")
	// Require DNS/IP validation at dial time even when an operator has relaxed
	// the site's download policy. No cookies, credentials or channel proxy.
	settings := system_setting.GetFetchSetting()
	if !settings.EnableSSRFProtection || settings.AllowPrivateIp || !settings.ApplyIPFilterForDomain {
		return empty, fail
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || req.URL.User != nil || req.URL.Hostname() == "" || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return empty, fail
	}
	if proxy, err := http.ProxyFromEnvironment(req); err != nil || proxy != nil {
		return empty, fail
	}
	req.Header.Set("Range", "bytes=0-262143")
	protected := service.GetSSRFProtectedHTTPClient()
	if protected == nil {
		return empty, fail
	}
	client := *protected
	client.Jar = nil
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 3 || next.URL.User != nil || (via[len(via)-1].URL.Scheme == "https" && next.URL.Scheme != "https") {
			return http.ErrUseLastResponse
		}
		if proxy, err := http.ProxyFromEnvironment(next); err != nil || proxy != nil {
			return http.ErrUseLastResponse
		}
		next.Header.Del("Referer")
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return empty, fail
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return empty, fail
	}
	cfg, _, err := image.DecodeConfig(io.LimitReader(resp.Body, 256<<10))
	return cfg, err
}
