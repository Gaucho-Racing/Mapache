package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
	"github.com/valkey-io/valkey-go"
)

// Usage is tokens spent and not yet refilled for a rate, or slots held for a concurrency limit.
type Usage struct {
	Used  int64
	Limit int64
}

func (u Usage) Percent() float64 {
	if u.Limit == 0 {
		return 0
	}
	return math.Min(100, float64(u.Used)/float64(u.Limit)*100)
}

type LimitUsage struct {
	Usage
	Busiest *KeyUsage
	Total   int64
}

type KeyUsage struct {
	KeyID       string
	DeviceID    string
	DeviceName  string
	VehicleName string
	Limits      map[string]Usage
}

func (k KeyUsage) Idle() bool {
	for _, u := range k.Limits {
		if u.Used > 0 {
			return false
		}
	}
	return true
}

type OrgUsage struct {
	Configured bool
	Err        error
	Limits     map[string]LimitUsage
	Keys       []KeyUsage
}

func GetOrgRateLimitUsage(ctx context.Context, orgID string, limits []OrgRateLimit) *OrgUsage {
	client, err := database.Valkey()
	if client == nil && err == nil {
		return &OrgUsage{}
	}
	usage := &OrgUsage{Configured: true, Limits: map[string]LimitUsage{}}
	if err != nil {
		usage.Err = fmt.Errorf("connect to valkey: %w", err)
		return usage
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var rows []struct{ KeyID, DeviceID, DeviceName, VehicleName string }
	err = database.DB.WithContext(ctx).Raw(`
		SELECT dv.api_key_id AS key_id, d.entity_id AS device_id, d.name AS device_name, v.name AS vehicle_name
		FROM core.device_vehicles dv
		JOIN core.devices d ON d.entity_id = dv.device_id
		JOIN core.vehicles v ON v.id = dv.vehicle_id
		WHERE dv.org_id = ?`, orgID).Scan(&rows).Error
	if err != nil {
		usage.Err = fmt.Errorf("list keys of %s: %w", orgID, err)
		return usage
	}
	keys := make([]KeyUsage, len(rows))
	for i, r := range rows {
		keys[i] = KeyUsage{KeyID: r.KeyID, DeviceID: r.DeviceID, DeviceName: r.DeviceName, VehicleName: r.VehicleName, Limits: map[string]Usage{}}
	}

	now, err := serverTimeMs(ctx, client)
	if err != nil {
		usage.Err = fmt.Errorf("read valkey time: %w", err)
		return usage
	}

	type read struct {
		limit OrgRateLimit
		key   *KeyUsage
	}
	var reads []read
	var cmds valkey.Commands
	for _, l := range limits {
		state := func(keyID string) string { return ratelimit.StateKey(l.Limit, orgID, keyID) }
		if l.Limit.Scope == ratelimit.ScopeOrg {
			reads = append(reads, read{limit: l})
			cmds = append(cmds, client.B().Hmget().Key(state("")).Field("tokens", "ts").Build())
			continue
		}
		for i := range keys {
			reads = append(reads, read{limit: l, key: &keys[i]})
			if l.Limit.Kind == ratelimit.KindConcurrency {
				since := strconv.FormatInt(now-ratelimit.StaleSlot.Milliseconds(), 10)
				cmds = append(cmds, client.B().Zcount().Key(state(keys[i].KeyID)).Min(since).Max("+inf").Build())
			} else {
				cmds = append(cmds, client.B().Hmget().Key(state(keys[i].KeyID)).Field("tokens", "ts").Build())
			}
		}
	}

	results := client.DoMulti(ctx, cmds...)
	for i, r := range reads {
		var u Usage
		if r.limit.Limit.Kind == ratelimit.KindConcurrency {
			held, err := results[i].AsInt64()
			if err != nil {
				usage.Err = fmt.Errorf("read %s: %w", r.limit.Limit.Key, err)
				return usage
			}
			u = Usage{Used: held, Limit: r.limit.Effective.Burst}
		} else {
			level, err := bucketLevel(results[i], r.limit.Effective, now)
			if err != nil {
				usage.Err = fmt.Errorf("read %s: %w", r.limit.Limit.Key, err)
				return usage
			}
			u = Usage{Used: int64(math.Round(float64(r.limit.Effective.Burst) - level)), Limit: r.limit.Effective.Burst}
		}

		if r.key == nil {
			usage.Limits[r.limit.Limit.Key] = LimitUsage{Usage: u}
			continue
		}
		r.key.Limits[r.limit.Limit.Key] = u
		agg := usage.Limits[r.limit.Limit.Key]
		agg.Total += u.Used
		if agg.Busiest == nil || u.Percent() > agg.Percent() {
			agg.Usage, agg.Busiest = u, r.key
		}
		usage.Limits[r.limit.Limit.Key] = agg
	}
	for _, l := range limits {
		if _, ok := usage.Limits[l.Limit.Key]; !ok {
			usage.Limits[l.Limit.Key] = LimitUsage{Usage: Usage{Limit: l.Effective.Burst}}
		}
	}

	for _, k := range keys {
		if !k.Idle() {
			usage.Keys = append(usage.Keys, k)
		}
	}
	sort.Slice(usage.Keys, func(i, j int) bool { return busiest(usage.Keys[i]) > busiest(usage.Keys[j]) })
	return usage
}

func busiest(k KeyUsage) float64 {
	top := 0.0
	for _, u := range k.Limits {
		top = math.Max(top, u.Percent())
	}
	return top
}

func serverTimeMs(ctx context.Context, client valkey.Client) (int64, error) {
	parts, err := client.Do(ctx, client.B().Time().Build()).AsStrSlice()
	if err != nil {
		return 0, err
	}
	if len(parts) != 2 {
		return 0, fmt.Errorf("unexpected TIME reply %v", parts)
	}
	sec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}
	usec, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, err
	}
	return sec*1000 + usec/1000, nil
}

func bucketLevel(result valkey.ValkeyResult, v ratelimit.Value, now int64) (float64, error) {
	fields, err := result.ToArray()
	if err != nil {
		return 0, err
	}
	if len(fields) != 2 || fields[0].IsNil() || fields[1].IsNil() {
		return ratelimit.Level(v, 0, 0, now, false), nil
	}
	rawTokens, err := fields[0].ToString()
	if err != nil {
		return 0, err
	}
	rawTS, err := fields[1].ToString()
	if err != nil {
		return 0, err
	}
	tokens, err := strconv.ParseFloat(rawTokens, 64)
	if err != nil {
		return 0, err
	}
	ts, err := strconv.ParseInt(rawTS, 10, 64)
	if err != nil {
		return 0, err
	}
	return ratelimit.Level(v, tokens, ts, now, true), nil
}
