package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}
type Sender interface {
	Send(context.Context, Target, string, string) error
}
type BarkSender struct{ client *http.Client }

func parseTargets(raw string) (map[string]Target, error) {
	var targets []Target
	if raw != "" && json.Unmarshal([]byte(raw), &targets) != nil {
		return nil, errors.New("invalid Bark recipient configuration")
	}
	result := map[string]Target{}
	for _, target := range targets {
		u, err := url.Parse(target.URL)
		if !identifier.MatchString(target.ID) || target.Name == "" || len(target.Name) > 100 || len(target.Key) != 32 || err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") == "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("Bark recipients require an HTTPS device URL and a 32-byte AES key")
		}
		if _, exists := result[target.ID]; exists {
			return nil, errors.New("duplicate Bark recipient ID")
		}
		result[target.ID] = target
	}
	if len(result) > 20 {
		return nil, errors.New("at most 20 Bark recipients are allowed")
	}
	return result, nil
}
func (b BarkSender) Send(ctx context.Context, target Target, title, body string) error {
	block, err := aes.NewCipher([]byte(target.Key))
	if err != nil {
		return errors.New("Bark encryption configuration invalid")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return errors.New("Bark encryption unavailable")
	}
	// Bark accepts a 12-character UTF-8 IV. Random 72 bits, regenerated per send.
	random := make([]byte, 9)
	if _, err := rand.Read(random); err != nil {
		return errors.New("Bark encryption randomness unavailable")
	}
	iv := base64.RawURLEncoding.EncodeToString(random)
	payload, err := json.Marshal(map[string]string{"title": title, "body": body})
	if err != nil {
		return errors.New("Bark message encoding failed")
	}
	ciphertext := gcm.Seal(nil, []byte(iv), payload, nil)
	u, err := url.Parse(target.URL)
	if err != nil {
		return errors.New("Bark recipient unavailable")
	}
	q := u.Query()
	q.Set("iv", iv)
	q.Set("ciphertext", base64.StdEncoding.EncodeToString(ciphertext))
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return errors.New("Bark request creation failed")
	}
	client := b.client
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Bark request failed or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Bark returned HTTP %d", resp.StatusCode)
	}
	var reply struct {
		Code int `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&reply); err != nil || reply.Code != 200 {
		return errors.New("Bark did not confirm delivery")
	}
	return nil
}
