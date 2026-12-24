// Package notify sends email through Gaucho Racing's Notify service.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	// URL is Notify's API base, e.g. https://notify.gauchoracing.com/api.
	URL string
	// Token is a Sentinel service account token whose application has a
	// Notify policy allowing EMAIL to addresses.
	Token string
	// SenderID picks a Notify email sender; empty uses Notify's default.
	SenderID string
}

type Email struct {
	To       string
	Category string
	Subject  string
	Text     string
	HTML     string
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func (c Client) Configured() bool {
	return c.Token != ""
}

// Send hands one email to Notify, which queues and delivers it
// asynchronously, so success only means Notify accepted it.
func (c Client) Send(ctx context.Context, email Email) error {
	body, err := json.Marshal(map[string]any{
		"channel":  "EMAIL",
		"category": email.Category,
		"recipients": map[string]any{
			"entity_ids": []string{},
			"group_ids":  []string{},
			"emails":     []string{email.To},
		},
		"email": map[string]any{
			"sender_id": c.SenderID,
			"subject":   email.Subject,
			"body":      email.Text,
			"html":      email.HTML,
		},
	})
	if err != nil {
		return fmt.Errorf("encode notify message: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.URL, "/")+"/messages", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build notify request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send to notify: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("notify answered %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	return nil
}
