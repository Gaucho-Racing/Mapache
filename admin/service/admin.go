package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidAdmin  = errors.New("invalid admin")
	ErrRemoveSelf    = errors.New("you can't remove yourself")
	ErrBootstrapOnly = errors.New("bootstrap admins come from ADMIN_BOOTSTRAP_EMAILS and can't be removed here")
)

type Admin struct {
	Email          string
	AddedBy        string
	CreatedAt      *time.Time
	Bootstrap      bool
	FirstName      string
	LastName       string
	PictureURL     *string
	LastSignedInAt *time.Time
}

func (a Admin) Name() string {
	return strings.TrimSpace(a.FirstName + " " + a.LastName)
}

func isBootstrap(email string) bool {
	return slices.Contains(config.BootstrapEmails, email)
}

// IsAdmin checks bootstrap emails before the table, so they can still sign in
// while the admin schema's migration is pending.
func IsAdmin(ctx context.Context, email string) (bool, error) {
	email = strings.ToLower(email)
	if isBootstrap(email) {
		return true, nil
	}
	var n int64
	if err := database.DB.WithContext(ctx).Model(&model.Admin{}).Where("email = ?", email).Count(&n).Error; err != nil {
		return false, fmt.Errorf("look up admin %s: %w", email, err)
	}
	return n > 0, nil
}

func ListAdmins(ctx context.Context) ([]Admin, error) {
	var rows []model.Admin
	if err := database.DB.WithContext(ctx).Order("created_at").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list admins: %w", err)
	}
	var profiles []model.AdminProfile
	if err := database.DB.WithContext(ctx).Find(&profiles).Error; err != nil {
		return nil, fmt.Errorf("list admin profiles: %w", err)
	}
	byEmail := make(map[string]model.AdminProfile, len(profiles))
	for _, p := range profiles {
		byEmail[strings.ToLower(p.Email)] = p
	}
	withProfile := func(a Admin) Admin {
		if p, ok := byEmail[a.Email]; ok {
			a.FirstName, a.LastName, a.PictureURL, a.LastSignedInAt = p.FirstName, p.LastName, p.PictureURL, &p.LastSignedInAt
		}
		return a
	}
	admins := make([]Admin, 0, len(config.BootstrapEmails)+len(rows))
	for _, email := range config.BootstrapEmails {
		admins = append(admins, withProfile(Admin{Email: email, Bootstrap: true}))
	}
	for _, r := range rows {
		email := strings.ToLower(r.Email)
		if isBootstrap(email) {
			continue
		}
		admins = append(admins, withProfile(Admin{Email: email, AddedBy: r.AddedBy, CreatedAt: &r.CreatedAt}))
	}
	return admins, nil
}

// RecordProfile saves what Google reported at sign-in. A failed write is
// logged rather than returned, so it never blocks signing in.
func RecordProfile(ctx context.Context, email, firstName, lastName, pictureURL string) {
	profile := model.AdminProfile{Email: strings.ToLower(email), FirstName: firstName, LastName: lastName, LastSignedInAt: time.Now()}
	if pictureURL != "" {
		profile.PictureURL = &pictureURL
	}
	err := database.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "email"}},
		DoUpdates: clause.AssignmentColumns([]string{"first_name", "last_name", "picture_url", "last_signed_in_at"}),
	}).Create(&profile).Error
	if err != nil {
		slog.Error("failed to record admin profile", "email", email, "error", err)
	}
}

// AddAdmin returns the normalized email and whether it was newly added.
func AddAdmin(ctx context.Context, email, addedBy string) (string, bool, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || addr.Name != "" {
		return "", false, fmt.Errorf("%w: %q is not an email address", ErrInvalidAdmin, email)
	}
	email = strings.ToLower(addr.Address)
	if isBootstrap(email) {
		return email, false, nil
	}
	res := database.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&model.Admin{Email: email, AddedBy: addedBy})
	if res.Error != nil {
		return "", false, fmt.Errorf("add admin %s: %w", email, res.Error)
	}
	return email, res.RowsAffected > 0, nil
}

// RemoveAdmin returns the normalized email it removed.
func RemoveAdmin(ctx context.Context, email, removedBy string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == strings.ToLower(removedBy) {
		return "", ErrRemoveSelf
	}
	if isBootstrap(email) {
		return "", ErrBootstrapOnly
	}
	res := database.DB.WithContext(ctx).Where("email = ?", email).Delete(&model.Admin{})
	if res.Error != nil {
		return "", fmt.Errorf("remove admin %s: %w", email, res.Error)
	}
	if res.RowsAffected == 0 {
		return "", ErrNotFound
	}
	return email, nil
}

// Audit records an admin action after it succeeds. A failed write is logged
// rather than returned, since the action has already happened.
func Audit(ctx context.Context, actor string, action model.AdminAction, target, ip, userAgent string) {
	err := database.DB.WithContext(ctx).Create(&model.AdminAuditEvent{
		ID:        id.New(id.AdminAuditEvent),
		Actor:     actor,
		Action:    action,
		Target:    target,
		IP:        ip,
		UserAgent: userAgent,
	}).Error
	if err != nil {
		slog.Error("failed to record admin action", "actor", actor, "action", action, "target", target, "error", err)
	}
}

func ListAuditEvents(ctx context.Context, actor string, page int) ([]model.AdminAuditEvent, bool, error) {
	var rows []model.AdminAuditEvent
	q := database.DB.WithContext(ctx).Order("created_at DESC").Limit(PageSize + 1).Offset(offset(page))
	if actor != "" {
		q = q.Where("actor = ?", actor)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, false, fmt.Errorf("list admin audit events: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}
