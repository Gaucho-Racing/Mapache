package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/signal"
	"github.com/gaucho-racing/mapache/sessions/config"
	"gorm.io/gorm"
)

type SessionView struct {
	model.VehicleSession
	Locked bool `json:"locked"`
}

func viewOf(s model.VehicleSession) SessionView {
	return SessionView{VehicleSession: s, Locked: s.Locked()}
}

type ListFilter struct {
	Before    *time.Time
	Limit     int
	Dismissed bool
}

// ListSessions is a vehicle's sessions, newest first.
func ListSessions(ctx context.Context, db *gorm.DB, orgID, vehicleID string, f ListFilter) ([]SessionView, error) {
	q := db.WithContext(ctx).Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID)
	if f.Before != nil {
		q = q.Where("started_at < ?", *f.Before)
	}
	if f.Dismissed {
		q = q.Where("dismissed_at IS NOT NULL")
	} else {
		q = q.Where("dismissed_at IS NULL")
	}
	var rows []model.VehicleSession
	if err := q.Order("started_at DESC").Limit(f.Limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	out := make([]SessionView, len(rows))
	for i, s := range rows {
		out[i] = viewOf(s)
	}
	return out, nil
}

func GetSession(ctx context.Context, db *gorm.DB, orgID, sessionID string) (*SessionView, error) {
	s, err := getSession(db.WithContext(ctx), orgID, sessionID)
	if err != nil {
		return nil, err
	}
	v := viewOf(*s)
	return &v, nil
}

type Neighbors struct {
	Previous *SessionView `json:"previous"`
	Next     *SessionView `json:"next"`
}

// SessionNeighbors are the current sessions just before and after one on the
// same vehicle.
func SessionNeighbors(ctx context.Context, db *gorm.DB, orgID, sessionID string) (*Neighbors, error) {
	db = db.WithContext(ctx)
	s, err := getSession(db, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	nearest := func(cmp, order string) (*SessionView, error) {
		var rows []model.VehicleSession
		err := db.Where("org_id = ? AND vehicle_id = ? AND dismissed_at IS NULL AND id <> ?", orgID, s.VehicleID, s.ID).
			Where("started_at "+cmp+" ?", s.StartedAt).
			Order("started_at " + order).Limit(1).Find(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("session neighbors: %w", err)
		}
		if len(rows) == 0 {
			return nil, nil
		}
		v := viewOf(rows[0])
		return &v, nil
	}
	out := &Neighbors{}
	if out.Previous, err = nearest("<", "DESC"); err != nil {
		return nil, err
	}
	if out.Next, err = nearest(">", "ASC"); err != nil {
		return nil, err
	}
	return out, nil
}

func getSession(db *gorm.DB, orgID, sessionID string) (*model.VehicleSession, error) {
	var s model.VehicleSession
	err := db.Where("org_id = ? AND id = ?", orgID, sessionID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	return &s, nil
}

type SessionInput struct {
	Name      *string    `json:"name"`
	StartedAt *time.Time `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

func cleanName(name *string) (string, error) {
	if name == nil {
		return "", nil
	}
	n := strings.TrimSpace(*name)
	if len([]rune(n)) > 100 {
		return "", invalid("name is longer than 100 characters")
	}
	return n, nil
}

func checkSpan(start, end time.Time) error {
	switch {
	case !end.After(start):
		return invalid("ended_at must be after started_at")
	case start.Before(signal.Floor):
		return invalid("started_at is before 2000")
	}
	return nil
}

// overlapsLocked refuses spans that would overlap another session someone
// owns; inferred ones simply give way on the next inference.
func overlapsLocked(tx *gorm.DB, vehicleID string, start, end time.Time, except ...string) error {
	var clash model.VehicleSession
	q := tx.Where(`vehicle_id = ? AND dismissed_at IS NULL AND (origin = 'manual' OR edited_at IS NOT NULL)
		AND started_at < ? AND ended_at > ?`, vehicleID, end, start)
	if len(except) > 0 {
		q = q.Where("id NOT IN ?", except)
	}
	err := q.Take(&clash).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check overlap: %w", err)
	}
	return &ConflictError{Message: "overlaps " + describe(clash) + ", which someone has already edited"}
}

func describe(s model.VehicleSession) string {
	if s.Name != "" {
		return `"` + s.Name + `"`
	}
	return "the session starting " + s.StartedAt.UTC().Format("2006-01-02 15:04:05 UTC")
}

// stats reads what a span covered. It is best effort: a session someone
// edits keeps its new bounds even when the signals service is down.
func (d Deps) stats(ctx context.Context, orgID, vehicleID string, start, end time.Time, jumpMeters float64) Stats {
	if end.Sub(start) > config.MaxStatsSpan {
		return Stats{}
	}
	series, err := d.Signals.Series(ctx, orgID, vehicleID,
		[]string{signal.Latitude, signal.Longitude, signal.Speed}, start, end, config.Bucket)
	if err != nil {
		slog.Warn("session stats", "vehicle_id", vehicleID, "error", err)
		return Stats{}
	}
	return statsFor(Span{start.UnixMilli(), end.UnixMilli()}, fixesOf(series[0].Points, series[1].Points), series[2].Points, jumpMeters)
}

func (d Deps) jumpMeters(ctx context.Context, orgID, vehicleID string) float64 {
	s, err := GetSettings(ctx, d.DB, orgID, vehicleID)
	if err != nil || s.JumpMeters == nil {
		return 0
	}
	return *s.JumpMeters
}

// reshape has inference fit the vehicle's inferred sessions around an edit.
func (d Deps) reshape(ctx context.Context, orgID, vehicleID string, start, end time.Time) {
	p := jobs.InferSessionsPayload{OrgID: orgID, VehicleID: vehicleID, From: &start, To: &end}
	if err := d.EnqueueInfer(ctx, p); err != nil {
		slog.Error("reshape sessions", "vehicle_id", vehicleID, "error", err)
	}
}

func (d Deps) CreateSession(ctx context.Context, orgID, vehicleID, actorID string, in SessionInput) (*SessionView, error) {
	if in.StartedAt == nil || in.EndedAt == nil {
		return nil, invalid("started_at and ended_at are required")
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	start, end := in.StartedAt.UTC(), in.EndedAt.UTC()
	if err := checkSpan(start, end); err != nil {
		return nil, err
	}
	stats := d.stats(ctx, orgID, vehicleID, start, end, d.jumpMeters(ctx, orgID, vehicleID))
	now := time.Now().UTC()
	s := model.VehicleSession{
		ID: id.New(id.VehicleSession), OrgID: orgID, VehicleID: vehicleID, Name: name, Origin: model.SessionManual,
		StartedAt: start, EndedAt: end, DistanceM: stats.DistanceM, MaxSpeed: stats.MaxSpeed,
		CreatedBy: &actorID, CreatedAt: now, UpdatedAt: now,
	}
	err = d.tx(ctx, vehicleID, func(tx *gorm.DB) error {
		if err := overlapsLocked(tx, vehicleID, start, end); err != nil {
			return err
		}
		return tx.Create(&s).Error
	})
	if err != nil {
		return nil, err
	}
	d.reshape(ctx, orgID, vehicleID, start, end)
	v := viewOf(s)
	return &v, nil
}

// UpdateSession renames or trims a session. Changing its times locks it, so
// inference stops moving it.
func (d Deps) UpdateSession(ctx context.Context, orgID, sessionID, actorID string, in SessionInput) (*SessionView, error) {
	var out model.VehicleSession
	var moved bool
	var before Span
	err := d.edit(ctx, orgID, sessionID, func(tx *gorm.DB, s *model.VehicleSession) error {
		if in.Name != nil {
			name, err := cleanName(in.Name)
			if err != nil {
				return err
			}
			s.Name = name
		}
		start, end := s.StartedAt, s.EndedAt
		if in.StartedAt != nil {
			start = in.StartedAt.UTC()
		}
		if in.EndedAt != nil {
			end = in.EndedAt.UTC()
		}
		if !start.Equal(s.StartedAt) || !end.Equal(s.EndedAt) {
			if err := checkSpan(start, end); err != nil {
				return err
			}
			if err := overlapsLocked(tx, s.VehicleID, start, end, s.ID); err != nil {
				return err
			}
			before, moved = spanOf(*s), true
			stats := d.stats(ctx, orgID, s.VehicleID, start, end, d.jumpMeters(ctx, orgID, s.VehicleID))
			now := time.Now().UTC()
			s.StartedAt, s.EndedAt, s.DistanceM, s.MaxSpeed = start, end, stats.DistanceM, stats.MaxSpeed
			s.EditedAt, s.EditedBy = &now, &actorID
		}
		s.UpdatedAt = time.Now().UTC()
		out = *s
		return tx.Save(s).Error
	})
	if err != nil {
		return nil, err
	}
	if moved {
		after := spanOf(out)
		d.reshape(ctx, orgID, out.VehicleID, time.UnixMilli(min(before.Start, after.Start)), time.UnixMilli(max(before.End, after.End)))
	}
	v := viewOf(out)
	return &v, nil
}

// SplitSession cuts a session in two at a moment inside it. Both halves are
// locked; the later one gets a new ID.
func (d Deps) SplitSession(ctx context.Context, orgID, sessionID, actorID string, at time.Time) ([]SessionView, error) {
	var first, second model.VehicleSession
	err := d.edit(ctx, orgID, sessionID, func(tx *gorm.DB, s *model.VehicleSession) error {
		at = at.UTC()
		if !at.After(s.StartedAt) || !at.Before(s.EndedAt) {
			return invalid("at must fall inside the session")
		}
		jump := d.jumpMeters(ctx, orgID, s.VehicleID)
		now := time.Now().UTC()
		second = *s
		second.ID = id.New(id.VehicleSession)
		second.StartedAt, second.CreatedAt = at, now
		st := d.stats(ctx, orgID, s.VehicleID, at, s.EndedAt, jump)
		second.DistanceM, second.MaxSpeed = st.DistanceM, st.MaxSpeed
		second.EditedAt, second.EditedBy, second.UpdatedAt = &now, &actorID, now

		st = d.stats(ctx, orgID, s.VehicleID, s.StartedAt, at, jump)
		s.EndedAt, s.DistanceM, s.MaxSpeed = at, st.DistanceM, st.MaxSpeed
		s.EditedAt, s.EditedBy, s.UpdatedAt = &now, &actorID, now
		first = *s
		if err := tx.Save(s).Error; err != nil {
			return err
		}
		return tx.Create(&second).Error
	})
	if err != nil {
		return nil, err
	}
	return []SessionView{viewOf(first), viewOf(second)}, nil
}

// MergeSessions joins two sessions of one vehicle into the earlier one,
// covering both and anything between them, and removes the other.
func (d Deps) MergeSessions(ctx context.Context, orgID, sessionID, otherID, actorID string) (*SessionView, error) {
	if otherID == "" || otherID == sessionID {
		return nil, invalid("session_id must name another session")
	}
	var out model.VehicleSession
	err := d.edit(ctx, orgID, sessionID, func(tx *gorm.DB, s *model.VehicleSession) error {
		other, err := getSession(tx, orgID, otherID)
		if err != nil {
			return err
		}
		if other.VehicleID != s.VehicleID {
			return invalid("both sessions must belong to the same vehicle")
		}
		if other.DismissedAt != nil {
			return ErrDismissed
		}
		keep, drop := s, other
		if other.StartedAt.Before(s.StartedAt) {
			keep, drop = other, s
		}
		start, end := keep.StartedAt, keep.EndedAt
		if drop.EndedAt.After(end) {
			end = drop.EndedAt
		}
		if err := overlapsLocked(tx, s.VehicleID, start, end, s.ID, other.ID); err != nil {
			return err
		}
		if keep.Name == "" {
			keep.Name = drop.Name
		}
		st := d.stats(ctx, orgID, s.VehicleID, start, end, d.jumpMeters(ctx, orgID, s.VehicleID))
		now := time.Now().UTC()
		keep.EndedAt, keep.DistanceM, keep.MaxSpeed = end, st.DistanceM, st.MaxSpeed
		keep.EditedAt, keep.EditedBy, keep.UpdatedAt = &now, &actorID, now
		if err := tx.Delete(&model.VehicleSession{}, "id = ?", drop.ID).Error; err != nil {
			return err
		}
		out = *keep
		return tx.Save(keep).Error
	})
	if err != nil {
		return nil, err
	}
	d.reshape(ctx, orgID, out.VehicleID, out.StartedAt, out.EndedAt)
	v := viewOf(out)
	return &v, nil
}

// DismissSession removes a session. A manual one is deleted; an inferred one
// is kept as dismissed so inference does not find it again.
func (d Deps) DismissSession(ctx context.Context, orgID, sessionID, actorID string) error {
	return d.edit(ctx, orgID, sessionID, func(tx *gorm.DB, s *model.VehicleSession) error {
		if s.Origin == model.SessionManual {
			return tx.Delete(&model.VehicleSession{}, "id = ?", s.ID).Error
		}
		now := time.Now().UTC()
		s.DismissedAt, s.DismissedBy, s.UpdatedAt = &now, &actorID, now
		return tx.Save(s).Error
	})
}

// ResetSession hands an inferred session back to inference, undoing edits
// and dismissal; inference reshapes it shortly after.
func (d Deps) ResetSession(ctx context.Context, orgID, sessionID string) (*SessionView, error) {
	var out model.VehicleSession
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		s, err := getSession(tx, orgID, sessionID)
		if err != nil {
			return err
		}
		if err := lockVehicle(tx, s.VehicleID); err != nil {
			return err
		}
		if s.Origin == model.SessionManual {
			return invalid("sessions created by hand can't be handed back to detection")
		}
		s.EditedAt, s.EditedBy, s.DismissedAt, s.DismissedBy, s.UpdatedAt = nil, nil, nil, nil, time.Now().UTC()
		out = *s
		return tx.Save(s).Error
	})
	if err != nil {
		return nil, err
	}
	d.reshape(ctx, orgID, out.VehicleID, out.StartedAt, out.EndedAt)
	v := viewOf(out)
	return &v, nil
}

// edit loads a session under its vehicle's lock and refuses dismissed ones.
func (d Deps) edit(ctx context.Context, orgID, sessionID string, f func(tx *gorm.DB, s *model.VehicleSession) error) error {
	return d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		s, err := getSession(tx, orgID, sessionID)
		if err != nil {
			return err
		}
		if err := lockVehicle(tx, s.VehicleID); err != nil {
			return err
		}
		if err := tx.Where("id = ?", s.ID).Take(s).Error; err != nil {
			return err
		}
		if s.DismissedAt != nil {
			return ErrDismissed
		}
		return f(tx, s)
	})
}
