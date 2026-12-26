// Package signals reads a vehicle's data through the signals service's
// internal routes.
package signals

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: time.Minute}}
}

type Extent struct {
	FirstAt *time.Time `json:"first_at"`
	LastAt  *time.Time `json:"last_at"`
}

type Series struct {
	Name   string       `json:"name"`
	Points [][2]float64 `json:"points"`
}

func (c *Client) Extent(ctx context.Context, orgID, vehicleID string) (*Extent, error) {
	var e Extent
	return &e, c.get(ctx, orgID, vehicleID, "extent", nil, &e)
}

// Activity is the start, in unix ms, of every bucket holding any reading.
func (c *Client) Activity(ctx context.Context, orgID, vehicleID string, from, to time.Time, bucket time.Duration) ([]int64, error) {
	var out struct {
		Buckets []int64 `json:"buckets"`
	}
	err := c.get(ctx, orgID, vehicleID, "activity", window(from, to, bucket), &out)
	return out.Buckets, err
}

// Series reads bucket averages of the named signals, universal or not, in the
// order asked for.
func (c *Client) Series(ctx context.Context, orgID, vehicleID string, names []string, from, to time.Time, bucket time.Duration) ([]Series, error) {
	q := window(from, to, bucket)
	q.Set("names", strings.Join(names, ","))
	var out struct {
		Series []Series `json:"series"`
	}
	err := c.get(ctx, orgID, vehicleID, "series", q, &out)
	return out.Series, err
}

func window(from, to time.Time, bucket time.Duration) url.Values {
	return url.Values{
		"from":   {from.UTC().Format(time.RFC3339Nano)},
		"to":     {to.UTC().Format(time.RFC3339Nano)},
		"bucket": {bucket.String()},
	}
}

func (c *Client) get(ctx context.Context, orgID, vehicleID, what string, q url.Values, out any) error {
	target := c.baseURL + "/internal/orgs/" + url.PathEscape(orgID) + "/vehicles/" + url.PathEscape(vehicleID) + "/" + what
	if q != nil {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("signals %s: %w", what, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var body struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return fmt.Errorf("signals %s answered %d: %s", what, resp.StatusCode, body.Message)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode signals %s: %w", what, err)
	}
	return nil
}
