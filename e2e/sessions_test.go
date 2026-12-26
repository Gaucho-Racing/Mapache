package e2e

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type vehicleSession struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Origin      string     `json:"origin"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     time.Time  `json:"ended_at"`
	DistanceM   *float64   `json:"distance_m"`
	MaxSpeed    *float64   `json:"max_speed"`
	EditedAt    *time.Time `json:"edited_at"`
	DismissedAt *time.Time `json:"dismissed_at"`
	Locked      bool       `json:"locked"`
}

func sessionsPath(o org, v vehicle) string {
	return "/api/sessions/orgs/" + o.ID + "/vehicles/" + v.ID + "/sessions"
}

func sessionPath(o org, id string) string { return "/api/sessions/orgs/" + o.ID + "/sessions/" + id }

// listSessions returns a vehicle's sessions oldest first.
func listSessions(t *testing.T, o org, v vehicle, u user, query string) []vehicleSession {
	t.Helper()
	var list []vehicleSession
	call(t, http.MethodGet, sessionsPath(o, v)+query, nil, u.Token).expect(t, http.StatusOK).decode(t, &list)
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list
}

func waitForSessions(t *testing.T, o org, v vehicle, u user, what string, done func([]vehicleSession) bool) []vehicleSession {
	t.Helper()
	var list []vehicleSession
	waitFor(t, what, 60*time.Second, func() (bool, error) {
		list = listSessions(t, o, v, u, "")
		return done(list), nil
	})
	return list
}

// drive uploads 1 Hz phone GPS, moving north at about 11 m/s except where
// parked, which holds the position.
func drive(t *testing.T, key string, start time.Time, from, to int, parked func(int) bool) {
	t.Helper()
	var sigs []sig
	lat := 34.4
	for s := from; s < to; s++ {
		speed := 11.0
		if parked != nil && parked(s) {
			speed = 0
		} else {
			lat += 0.0001
		}
		ts := start.Add(time.Duration(s) * time.Second).UnixMicro()
		sigs = append(sigs,
			sig{Name: "phone.gps.latitude", TS: ts, Value: lat},
			sig{Name: "phone.gps.longitude", TS: ts, Value: -119.8},
			sig{Name: "phone.gps.speed", TS: ts, Value: speed},
		)
	}
	uploadOK(t, key, sigs)
}

func nearTime(got, want time.Time, slack time.Duration) bool {
	d := got.Sub(want)
	return d <= slack && d >= -slack
}

func describeSessions(list []vehicleSession) string {
	out := ""
	for _, s := range list {
		out += fmt.Sprintf("\n  %s %s→%s locked=%v", s.ID, s.StartedAt.Format(time.TimeOnly), s.EndedAt.Format(time.TimeOnly), s.Locked)
	}
	return out
}

func TestSessionsAreDetectedAndEdited(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	member := join(t, o, owner)
	start := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return start.Add(time.Duration(s) * time.Second) }

	drive(t, c.APIKey, start, 0, 300, nil)
	drive(t, c.APIKey, start, 1500, 2500, func(s int) bool { return s >= 1800 && s <= 2200 })

	list := waitForSessions(t, o, v, member, "three detected sessions", func(l []vehicleSession) bool { return len(l) == 3 })
	a, b1, b2 := list[0], list[1], list[2]
	if !a.StartedAt.Equal(at(0)) || !a.EndedAt.Equal(at(300)) || a.Origin != "inferred" || a.Locked {
		t.Errorf("first session = %+v", a)
	}
	if !b1.StartedAt.Equal(at(1500)) || !nearTime(b1.EndedAt, at(1800), 5*time.Second) ||
		!nearTime(b2.StartedAt, at(2200), 5*time.Second) || !b2.EndedAt.Equal(at(2500)) {
		t.Errorf("parking did not split the second drive:%s", describeSessions(list))
	}
	if a.DistanceM == nil || *a.DistanceM < 3000 || *a.DistanceM > 3700 || a.MaxSpeed == nil || *a.MaxSpeed != 11 {
		t.Errorf("first session stats: distance %v, max speed %v", a.DistanceM, a.MaxSpeed)
	}

	name := map[string]string{"name": "Morning laps"}
	call(t, http.MethodPatch, sessionPath(o, a.ID), name, member.Token).expect(t, http.StatusForbidden)
	var renamed vehicleSession
	call(t, http.MethodPatch, sessionPath(o, a.ID), name, owner.Token).expect(t, http.StatusOK).decode(t, &renamed)
	if renamed.Name != "Morning laps" || renamed.Locked {
		t.Errorf("renamed = %+v", renamed)
	}

	trimmed := map[string]any{"ended_at": at(2450)}
	call(t, http.MethodPatch, sessionPath(o, b2.ID), trimmed, owner.Token).expect(t, http.StatusOK).decode(t, &b2)
	if !b2.Locked || b2.EditedAt == nil || !b2.EndedAt.Equal(at(2450)) {
		t.Errorf("trimmed = %+v", b2)
	}

	settings := map[string]any{"gap_seconds": 600, "stationary_seconds": nil, "stationary_meters": 25, "jump_meters": 2000, "min_seconds": 60}
	call(t, http.MethodPut, "/api/sessions/orgs/"+o.ID+"/vehicles/"+v.ID+"/settings", settings, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, "/api/sessions/orgs/"+o.ID+"/vehicles/"+v.ID+"/settings", settings, owner.Token).expect(t, http.StatusOK)
	list = waitForSessions(t, o, v, member, "parking to stop splitting", func(l []vehicleSession) bool {
		return len(l) == 3 && l[1].EndedAt.Equal(l[2].StartedAt)
	})
	if list[0].ID != a.ID || list[0].Name != "Morning laps" || list[1].ID != b1.ID || !list[1].StartedAt.Equal(at(1500)) {
		t.Errorf("sessions lost their identity:%s", describeSessions(list))
	}
	if list[2].ID != b2.ID || !list[2].EndedAt.Equal(at(2450)) {
		t.Errorf("detection moved the edited session:%s", describeSessions(list))
	}

	var halves []vehicleSession
	call(t, http.MethodPost, sessionPath(o, a.ID)+"/split", map[string]any{"at": at(400)}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, sessionPath(o, a.ID)+"/split", map[string]any{"at": at(150)}, owner.Token).expect(t, http.StatusOK).decode(t, &halves)
	if len(halves) != 2 || halves[0].ID != a.ID || !halves[0].EndedAt.Equal(at(150)) || !halves[1].StartedAt.Equal(at(150)) ||
		!halves[0].Locked || !halves[1].Locked || halves[1].Name != "Morning laps" {
		t.Errorf("split = %+v", halves)
	}
	var merged vehicleSession
	call(t, http.MethodPost, sessionPath(o, halves[1].ID)+"/merge", map[string]string{"session_id": a.ID}, owner.Token).
		expect(t, http.StatusOK).decode(t, &merged)
	if merged.ID != a.ID || !merged.StartedAt.Equal(at(0)) || !merged.EndedAt.Equal(at(300)) {
		t.Errorf("merged = %+v", merged)
	}
	call(t, http.MethodGet, sessionPath(o, halves[1].ID), nil, member.Token).expect(t, http.StatusNotFound)

	call(t, http.MethodPost, sessionPath(o, b1.ID)+"/dismiss", nil, owner.Token).expect(t, http.StatusNoContent)
	if l := listSessions(t, o, v, member, ""); len(l) != 2 {
		t.Errorf("after dismissing:%s", describeSessions(l))
	}
	if l := listSessions(t, o, v, member, "?dismissed=true"); len(l) != 1 || l[0].ID != b1.ID {
		t.Errorf("dismissed:%s", describeSessions(l))
	}
	call(t, http.MethodPatch, sessionPath(o, b1.ID), name, owner.Token).expect(t, http.StatusConflict)
	var near struct{ Previous, Next *vehicleSession }
	call(t, http.MethodGet, sessionPath(o, a.ID)+"/neighbors", nil, member.Token).expect(t, http.StatusOK).decode(t, &near)
	if near.Previous != nil || near.Next == nil || near.Next.ID != b2.ID {
		t.Errorf("neighbors of the first session skip the removed one: %+v", near)
	}
	call(t, http.MethodGet, sessionPath(o, b2.ID)+"/neighbors", nil, member.Token).expect(t, http.StatusOK).decode(t, &near)
	if near.Previous == nil || near.Previous.ID != a.ID || near.Next != nil {
		t.Errorf("neighbors of the last session: %+v", near)
	}

	drive(t, c.APIKey, start, 2500, 2505, nil)
	time.Sleep(3 * time.Second)
	if l := listSessions(t, o, v, member, ""); len(l) != 2 {
		t.Errorf("detection brought back a dismissed session:%s", describeSessions(l))
	}
	call(t, http.MethodPost, sessionPath(o, b1.ID)+"/reset", nil, owner.Token).expect(t, http.StatusOK)
	waitForSessions(t, o, v, member, "the restored session", func(l []vehicleSession) bool { return len(l) == 3 })

	overlap := map[string]any{"started_at": at(2300), "ended_at": at(2600)}
	call(t, http.MethodPost, sessionsPath(o, v), overlap, owner.Token).expect(t, http.StatusConflict)
	manual := map[string]any{"name": "Pit stop", "started_at": at(5000), "ended_at": at(5600)}
	call(t, http.MethodPost, sessionsPath(o, v), manual, member.Token).expect(t, http.StatusForbidden)
	var created vehicleSession
	call(t, http.MethodPost, sessionsPath(o, v), manual, owner.Token).expect(t, http.StatusCreated).decode(t, &created)
	if created.Origin != "manual" || !created.Locked || created.Name != "Pit stop" {
		t.Errorf("manual session = %+v", created)
	}
	call(t, http.MethodPost, sessionPath(o, created.ID)+"/reset", nil, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, sessionPath(o, created.ID)+"/dismiss", nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, sessionPath(o, created.ID), nil, owner.Token).expect(t, http.StatusNotFound)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, sessionsPath(o, v), manual, owner.Token).expect(t, http.StatusConflict)

	outsider := newUser(t)
	call(t, http.MethodGet, sessionsPath(o, v), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, sessionPath(outsiderOrg(t, outsider), a.ID), nil, outsider.Token).expect(t, http.StatusNotFound)
}

func outsiderOrg(t *testing.T, u user) org {
	t.Helper()
	return createOrg(t, u)
}

func TestSessionsFollowTheUniversalGPSMapping(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	start := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

	var sigs []sig
	for s := range 200 {
		ts := start.Add(time.Duration(s) * time.Second).UnixMicro()
		sigs = append(sigs,
			sig{Name: "tcm.lat_e7", TS: ts, Value: 344_000_000 + float64(s)*1000},
			sig{Name: "tcm.lon_e7", TS: ts, Value: -1_198_000_000},
		)
	}
	uploadOK(t, c.APIKey, sigs)
	list := waitForSessions(t, o, v, owner, "a session without GPS", func(l []vehicleSession) bool { return len(l) == 1 })
	if list[0].DistanceM != nil {
		t.Errorf("distance without a GPS mapping = %v", *list[0].DistanceM)
	}

	for _, m := range []struct{ universal, source string }{{"mapache.location.latitude", "tcm.lat_e7"}, {"mapache.location.longitude", "tcm.lon_e7"}} {
		call(t, http.MethodPut, signalsVehiclePath(o, v)+"/universal/"+m.universal,
			map[string]any{"source": m.source, "scale": 1e-7}, owner.Token).expect(t, http.StatusOK)
	}
	list = waitForSessions(t, o, v, owner, "distance from the mapped GPS", func(l []vehicleSession) bool {
		return len(l) == 1 && l[0].DistanceM != nil
	})
	if d := *list[0].DistanceM; d < 2000 || d > 2400 {
		t.Errorf("distance from mapped GPS = %v", d)
	}
}
