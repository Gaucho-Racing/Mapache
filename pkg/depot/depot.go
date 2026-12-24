// Package depot stores files in Gaucho Racing's Depot service.
package depot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

type Client struct {
	// URL is Depot's API base, e.g. https://depot.gauchoracing.com/api.
	URL string
	// Token is a Sentinel service account token whose application can write
	// to Bucket.
	Token  string
	Bucket string
}

type File struct {
	ID          string `json:"id"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Public      bool   `json:"public"`
}

type Upload struct {
	Name        string
	Path        string
	ContentType string
	Public      bool
	Tags        map[string]string
	Body        []byte
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func (c Client) Configured() bool {
	return c.Token != "" && c.Bucket != ""
}

// PublicURL is where anyone can download a public file without a token.
func (c Client) PublicURL(fileID string) string {
	return strings.TrimSuffix(c.URL, "/") + "/download/" + fileID
}

// Upload sends a small file through Depot's proxy upload, which is simpler
// than the presigned flow for anything well under Depot's proxy limit.
func (c Client) Upload(ctx context.Context, u Upload) (*File, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	fields := map[string]string{
		"original_name": u.Name,
		"path":          u.Path,
		"content_type":  u.ContentType,
		"public":        fmt.Sprint(u.Public),
	}
	if len(u.Tags) > 0 {
		tags, err := json.Marshal(u.Tags)
		if err != nil {
			return nil, fmt.Errorf("encode depot tags: %w", err)
		}
		fields["tags"] = string(tags)
	}
	for k, v := range fields {
		if err := form.WriteField(k, v); err != nil {
			return nil, fmt.Errorf("write depot form: %w", err)
		}
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, u.Name))
	header.Set("Content-Type", u.ContentType)
	part, err := form.CreatePart(header)
	if err != nil {
		return nil, fmt.Errorf("write depot form: %w", err)
	}
	if _, err := part.Write(u.Body); err != nil {
		return nil, fmt.Errorf("write depot form: %w", err)
	}
	if err := form.Close(); err != nil {
		return nil, fmt.Errorf("write depot form: %w", err)
	}

	url := strings.TrimSuffix(c.URL, "/") + "/buckets/" + c.Bucket + "/files"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return nil, fmt.Errorf("build depot request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload to depot: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("depot answered %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	var file File
	if err := json.NewDecoder(resp.Body).Decode(&file); err != nil {
		return nil, fmt.Errorf("decode depot file: %w", err)
	}
	return &file, nil
}
