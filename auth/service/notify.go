package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/auth/config"
)

var notifyClient = &http.Client{Timeout: 10 * time.Second}

type outboundEmail struct {
	To       string
	Category string
	Subject  string
	Text     string
	HTML     string
}

// sendEmail hands one email to Notify, which queues it and delivers it
// asynchronously, so success only means Notify accepted it.
func sendEmail(ctx context.Context, email outboundEmail) error {
	body, err := json.Marshal(map[string]any{
		"channel":  "EMAIL",
		"category": email.Category,
		"recipients": map[string]any{
			"entity_ids": []string{},
			"group_ids":  []string{},
			"emails":     []string{email.To},
		},
		"email": map[string]any{
			"sender_id": config.NotifyEmailSenderID,
			"subject":   email.Subject,
			"body":      email.Text,
			"html":      email.HTML,
		},
	})
	if err != nil {
		return fmt.Errorf("encode notify message: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(config.NotifyServiceURL, "/")+"/messages", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build notify request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+config.NotifyToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := notifyClient.Do(req)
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
