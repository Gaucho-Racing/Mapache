package sim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	orgSlug           = "mapache-development"
	vehicleSlug       = "gr26-sim"
	description       = "Synthetic telemetry from the Mapache simulator (local development)"
	legacyDescription = "Synthetic telemetry from scripts/simulator (local development)"
	deviceName        = "GR26 simulator logger"
	adminDeviceName   = "GR26 admin simulator logger"
)

type gateway struct {
	base  string
	token string
}

// Credentials belong to this local stack. Never forward them to redirects.
var client = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (g gateway) call(ctx context.Context, method, path string, body, out any) error {
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+"/api"+path, &data)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", method, path, res.Status)
	}
	if out == nil {
		return nil
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return json.Unmarshal(envelope.Data, out)
}

type vehicle struct {
	ID, Slug, Description string
	Archived              *time.Time `json:"archived_at"`
}

type device struct {
	ID, Name, Kind string
	Disabled       *time.Time `json:"disabled_at"`
	Connections    []struct {
		VehicleID string `json:"vehicle_id"`
		Key       struct{ ID string }
	}
}

type target struct {
	slug, name, logger, keyFile string
	rotate                      bool
}

type connection struct {
	owner                           gateway
	orgID, vehicleID, deviceID, key string
}

// Keep the owner session open only for provisioning and any read-back checks.
func provision(ctx context.Context, base string, t target, use func(connection) error) error {
	g := gateway{base: base}
	var login struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	credentials := map[string]string{"email": "admin@example.com", "password": "password"}
	if err := g.call(ctx, "POST", "/auth/login", credentials, &login); err != nil {
		return fmt.Errorf("start the local stack and ensure scripts/seed.sh has run: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = g.call(cleanup, "POST", "/auth/logout", map[string]string{"refresh_token": login.Refresh}, nil)
	}()
	g.token = login.Access
	var orgs []struct{ ID, Slug string }
	if err := g.call(ctx, "GET", "/core/orgs", nil, &orgs); err != nil {
		return err
	}
	for _, org := range orgs {
		if org.Slug == orgSlug {
			c, err := g.ensureLogger(ctx, org.ID, t)
			if err != nil {
				return err
			}
			return use(c)
		}
	}
	return fmt.Errorf("missing seeded organization %s", orgSlug)
}

func (g gateway) ensureLogger(ctx context.Context, orgID string, t target) (connection, error) {
	org := "/core/orgs/" + orgID
	var vehicles []vehicle
	if err := g.call(ctx, "GET", org+"/vehicles", nil, &vehicles); err != nil {
		return connection{}, err
	}
	var car vehicle
	for _, v := range vehicles {
		if v.Slug == t.slug {
			legacy := t.slug == vehicleSlug && v.Description == legacyDescription
			if (!legacy && v.Description != description) || v.Archived != nil {
				return connection{}, fmt.Errorf("%s is archived or belongs to another vehicle", t.slug)
			}
			car = v
		}
	}
	var devices []device
	if err := g.call(ctx, "GET", org+"/devices", nil, &devices); err != nil {
		return connection{}, err
	}
	var logger device
	for _, d := range devices {
		if d.Name == t.logger {
			if d.Kind != "custom" || d.Disabled != nil || len(d.Connections) > 1 ||
				(len(d.Connections) == 1 && d.Connections[0].VehicleID != car.ID) {
				return connection{}, fmt.Errorf("%s is disabled or in use elsewhere", t.logger)
			}
			logger = d
		}
	}
	if car.ID == "" {
		body := map[string]string{"name": t.name, "slug": t.slug, "description": description}
		if err := g.call(ctx, "POST", org+"/vehicles", body, &car); err != nil {
			return connection{}, err
		}
	}
	if logger.ID == "" {
		body := map[string]string{"kind": "custom", "name": t.logger}
		if err := g.call(ctx, "POST", org+"/devices", body, &logger); err != nil {
			return connection{}, err
		}
	}
	path := org + "/vehicles/" + car.ID + "/devices/" + logger.ID
	key, err := g.connectionKey(ctx, path, logger, t)
	return connection{g, orgID, car.ID, logger.ID, key}, err
}

func (g gateway) connectionKey(ctx context.Context, path string, logger device, t target) (string, error) {
	keyFile := t.keyFile
	method := "PUT"
	if len(logger.Connections) > 0 {
		if !t.rotate {
			key, err := os.ReadFile(keyFile)
			id, secret, _ := strings.Cut(string(key), ".")
			if err != nil || secret == "" || id != logger.Connections[0].Key.ID {
				if strings.HasPrefix(logger.Name, adminDeviceName) {
					return "", fmt.Errorf("The admin logger key is missing or stale. Disconnect %s from %s in Devices, then start a new simulation.", logger.Name, t.name)
				}
				return "", fmt.Errorf("simulator key missing or stale in %s; use -rotate-key to replace the simulator connection key", keyFile)
			}
			return string(key), nil
		}
		method, path = "POST", path+"/key"
	}

	// Core returns a secret only once. Prepare a private file before requesting it.
	dir := filepath.Dir(keyFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".logger-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	var result struct {
		Key string `json:"api_key"`
	}
	if err := g.call(ctx, method, path, nil, &result); err != nil {
		f.Close()
		return "", err
	}
	if result.Key == "" {
		f.Close()
		return "", fmt.Errorf("core did not return a device key")
	}
	_, err = f.WriteString(result.Key)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return result.Key, os.Rename(f.Name(), keyFile)
}
