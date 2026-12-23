package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

const maxDocBytes = 256 << 10

var (
	ErrDashboardArchived = errors.New("this dashboard is archived; unarchive it to make changes")
	ErrStaleVersion      = errors.New("this dashboard has a newer version; reload it before saving")
	ErrStaleTemplate     = errors.New("this template has a version you have not seen; confirm which version you are replacing")
)

// DashboardView is a dashboard with its current version. Doc is only filled
// when a single dashboard is read.
type DashboardView struct {
	model.Dashboard
	Version   int             `json:"version"`
	DocSchema int             `json:"doc_schema,omitempty"`
	Message   string          `json:"message,omitempty"`
	Doc       json.RawMessage `json:"doc,omitempty"`
}

type VersionSummary struct {
	Version   int       `json:"version"`
	DocSchema int       `json:"doc_schema"`
	Message   string    `json:"message"`
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type DashboardInput struct {
	Title     *string         `json:"title"`
	Doc       json.RawMessage `json:"doc"`
	DocSchema int             `json:"doc_schema"`
	Message   string          `json:"message"`
}

type VersionInput struct {
	Doc         json.RawMessage `json:"doc"`
	DocSchema   int             `json:"doc_schema"`
	Message     string          `json:"message"`
	BaseVersion int             `json:"base_version"`
	// ForkedFromVersion records that a copy caught up with a newer version of
	// the template it came from.
	ForkedFromVersion *int `json:"forked_from_version"`
}

// ListDashboards returns the organization's templates and the caller's own
// dashboards; other people's personal dashboards are never visible.
func ListDashboards(actor Actor, orgID string) ([]DashboardView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	dashboards := []DashboardView{}
	err := database.DB.Raw(`
		SELECT d.*, (SELECT max(v.version) FROM core.dashboard_versions v WHERE v.dashboard_id = d.id) AS version
		FROM core.dashboards d
		WHERE d.org_id = ? AND (d.scope = 'template' OR d.owner_id = ?)
		ORDER BY d.archived_at IS NOT NULL, d.scope, d.updated_at DESC`, orgID, actor.ID).Scan(&dashboards).Error
	if err != nil {
		return nil, fmt.Errorf("list dashboards: %w", err)
	}
	return dashboards, nil
}

func GetDashboard(actor Actor, orgID, dashboardID string) (*DashboardView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := visibleDashboard(database.DB, orgID, actor, dashboardID, false); err != nil {
		return nil, err
	}
	return getDashboardView(database.DB, dashboardID, 0)
}

func ListDashboardVersions(actor Actor, orgID, dashboardID string) ([]VersionSummary, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := visibleDashboard(database.DB, orgID, actor, dashboardID, false); err != nil {
		return nil, err
	}
	versions := []VersionSummary{}
	err := database.DB.Raw(`
		SELECT version, doc_schema, message, created_by, created_at
		FROM core.dashboard_versions WHERE dashboard_id = ? ORDER BY version DESC`, dashboardID).Scan(&versions).Error
	if err != nil {
		return nil, fmt.Errorf("list dashboard versions: %w", err)
	}
	return versions, nil
}

func GetDashboardVersion(actor Actor, orgID, dashboardID string, version int) (*DashboardView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := visibleDashboard(database.DB, orgID, actor, dashboardID, false); err != nil {
		return nil, err
	}
	return getDashboardView(database.DB, dashboardID, version)
}

// CreateDashboard always creates a personal dashboard; templates only come
// from publishing one.
func CreateDashboard(actor Actor, orgID string, in DashboardInput) (*DashboardView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if in.Title == nil {
		return nil, invalid("title is required")
	}
	title, err := cleanName("title", *in.Title, 100)
	if err != nil {
		return nil, err
	}
	version, err := cleanVersion(in.Doc, in.DocSchema, in.Message)
	if err != nil {
		return nil, err
	}
	var dashboardID string
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		d, err := createPersonal(tx, orgID, actor, title, nil, nil, version)
		dashboardID = d
		return err
	})
	if err != nil {
		return nil, err
	}
	return getDashboardView(database.DB, dashboardID, 0)
}

// SaveDashboardVersion appends a version to the caller's own dashboard. Saving
// over a template never changes it: the edit becomes a personal copy that
// remembers which template version it started from, and forked reports that.
func SaveDashboardVersion(actor Actor, orgID, dashboardID string, in VersionInput) (view *DashboardView, forked bool, err error) {
	if err := actor.requireUser(); err != nil {
		return nil, false, err
	}
	version, err := cleanVersion(in.Doc, in.DocSchema, in.Message)
	if err != nil {
		return nil, false, err
	}
	resultID := dashboardID
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := loadAccess(tx, orgID, actor.ID); err != nil {
			return err
		}
		d, err := visibleDashboard(tx, orgID, actor, dashboardID, true)
		if err != nil {
			return err
		}
		if d.ArchivedAt != nil {
			return ErrDashboardArchived
		}
		current, err := currentVersion(tx, d.ID)
		if err != nil {
			return err
		}
		if d.Scope == model.DashboardScopeTemplate {
			if in.BaseVersion < 1 || in.BaseVersion > current {
				return invalid("base_version must be a version of this template")
			}
			forked = true
			resultID, err = createPersonal(tx, orgID, actor, d.Title, &d.ID, &in.BaseVersion, version)
			return err
		}
		if in.BaseVersion != current {
			return ErrStaleVersion
		}
		if in.ForkedFromVersion != nil {
			if err := setForkedFromVersion(tx, d, *in.ForkedFromVersion); err != nil {
				return err
			}
		}
		return appendVersion(tx, d.ID, current+1, actor, version)
	})
	if err != nil {
		return nil, false, err
	}
	view, err = getDashboardView(database.DB, resultID, 0)
	return view, forked, err
}

// PublishDashboard copies the current version of the caller's own dashboard
// into a template: a new one, or a new version of templateID. The source then
// records the template version it matches.
// PublishInput names the template to replace; without one, publishing makes a
// new template. BaseVersion is the version being replaced, by default the one
// the published dashboard was copied from.
type PublishInput struct {
	TemplateID  *string `json:"template_id"`
	BaseVersion *int    `json:"base_version"`
}

func PublishDashboard(actor Actor, orgID, dashboardID string, in PublishInput) (view *DashboardView, created bool, err error) {
	if err := actor.requireUser(); err != nil {
		return nil, false, err
	}
	var resultID string
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := loadAccess(tx, orgID, actor.ID)
		if err != nil {
			return err
		}
		source, err := visibleDashboard(tx, orgID, actor, dashboardID, true)
		if err != nil {
			return err
		}
		if source.Scope != model.DashboardScopePersonal {
			return invalid("only your own dashboards can be published")
		}
		if source.ArchivedAt != nil {
			return ErrDashboardArchived
		}
		latest, err := getDashboardView(tx, source.ID, 0)
		if err != nil {
			return err
		}
		content := model.DashboardVersion{Doc: latest.Doc, DocSchema: latest.DocSchema, Message: latest.Message}

		var published int
		if in.TemplateID == nil {
			created = true
			resultID = id.New(id.Dashboard)
			template := model.Dashboard{
				ID: resultID, OrgID: orgID, Scope: model.DashboardScopeTemplate, Title: source.Title,
				CreatedBy: &actor.ID, UpdatedBy: &actor.ID,
			}
			if err := tx.Create(&template).Error; err != nil {
				return fmt.Errorf("create template: %w", err)
			}
			published = 1
		} else {
			template, err := manageableDashboard(tx, orgID, actor, access, *in.TemplateID, true)
			if err != nil {
				return err
			}
			if template.Scope != model.DashboardScopeTemplate {
				return invalid("template_id must be a template")
			}
			if template.ArchivedAt != nil {
				return ErrDashboardArchived
			}
			current, err := currentVersion(tx, template.ID)
			if err != nil {
				return err
			}
			base := in.BaseVersion
			if base == nil && is(source.ForkedFrom, template.ID) {
				base = source.ForkedFromVersion
			}
			if base == nil || *base != current {
				return ErrStaleTemplate
			}
			resultID, published = template.ID, current+1
		}
		if err := appendVersion(tx, resultID, published, actor, content); err != nil {
			return err
		}
		return tx.Exec(`UPDATE core.dashboards SET forked_from = ?, forked_from_version = ? WHERE id = ?`,
			resultID, published, source.ID).Error
	})
	if err != nil {
		return nil, false, err
	}
	view, err = getDashboardView(database.DB, resultID, 0)
	return view, created, err
}

func RenameDashboard(actor Actor, orgID, dashboardID string, title *string) (*DashboardView, error) {
	if title == nil {
		return nil, invalid("title is required")
	}
	clean, err := cleanName("title", *title, 100)
	if err != nil {
		return nil, err
	}
	return changeDashboard(actor, orgID, dashboardID, func(tx *gorm.DB, d *model.Dashboard) error {
		if d.ArchivedAt != nil {
			return ErrDashboardArchived
		}
		return tx.Exec(`UPDATE core.dashboards SET title = ?, updated_at = now(), updated_by = ? WHERE id = ?`, clean, actor.ID, d.ID).Error
	})
}

func SetDashboardArchived(actor Actor, orgID, dashboardID string, archived bool) (*DashboardView, error) {
	return changeDashboard(actor, orgID, dashboardID, func(tx *gorm.DB, d *model.Dashboard) error {
		if archived {
			return tx.Exec(`UPDATE core.dashboards SET archived_at = now(), archived_by = ?, updated_at = now(), updated_by = ?
				WHERE id = ? AND archived_at IS NULL`, actor.ID, actor.ID, d.ID).Error
		}
		return tx.Exec(`UPDATE core.dashboards SET archived_at = NULL, archived_by = NULL, updated_at = now(), updated_by = ?
			WHERE id = ? AND archived_at IS NOT NULL`, actor.ID, d.ID).Error
	})
}

func changeDashboard(actor Actor, orgID, dashboardID string, change func(*gorm.DB, *model.Dashboard) error) (*DashboardView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := loadAccess(tx, orgID, actor.ID)
		if err != nil {
			return err
		}
		d, err := manageableDashboard(tx, orgID, actor, access, dashboardID, true)
		if err != nil {
			return err
		}
		return change(tx, d)
	})
	if err != nil {
		return nil, err
	}
	return getDashboardView(database.DB, dashboardID, 0)
}

// visibleDashboard hides other people's personal dashboards as not found.
// lock takes a row lock so version numbers are assigned one at a time.
func visibleDashboard(tx *gorm.DB, orgID string, actor Actor, dashboardID string, lock bool) (*model.Dashboard, error) {
	query := `SELECT * FROM core.dashboards WHERE org_id = ? AND id = ?`
	if lock {
		query += ` FOR UPDATE`
	}
	var d model.Dashboard
	if err := tx.Raw(query, orgID, dashboardID).Scan(&d).Error; err != nil {
		return nil, fmt.Errorf("get dashboard: %w", err)
	}
	if d.ID == "" || (d.Scope == model.DashboardScopePersonal && (d.OwnerID == nil || *d.OwnerID != actor.ID)) {
		return nil, ErrNotFound
	}
	return &d, nil
}

// manageableDashboard is a dashboard the caller may rename, archive or
// publish into: their own, a template they published, or any template with
// templates.manage.
func manageableDashboard(tx *gorm.DB, orgID string, actor Actor, access *Access, dashboardID string, lock bool) (*model.Dashboard, error) {
	d, err := visibleDashboard(tx, orgID, actor, dashboardID, lock)
	if err != nil {
		return nil, err
	}
	if d.Scope == model.DashboardScopeTemplate && !is(d.CreatedBy, actor.ID) && !access.Has(permission.TemplatesManage) {
		return nil, ErrForbidden
	}
	return d, nil
}

func createPersonal(tx *gorm.DB, orgID string, actor Actor, title string, forkedFrom *string, forkedFromVersion *int, version model.DashboardVersion) (string, error) {
	d := model.Dashboard{
		ID: id.New(id.Dashboard), OrgID: orgID, Scope: model.DashboardScopePersonal, OwnerID: &actor.ID, Title: title,
		ForkedFrom: forkedFrom, ForkedFromVersion: forkedFromVersion, CreatedBy: &actor.ID, UpdatedBy: &actor.ID,
	}
	if err := tx.Create(&d).Error; err != nil {
		return "", fmt.Errorf("create dashboard: %w", err)
	}
	return d.ID, appendVersion(tx, d.ID, 1, actor, version)
}

func appendVersion(tx *gorm.DB, dashboardID string, number int, actor Actor, version model.DashboardVersion) error {
	version.DashboardID, version.Version, version.CreatedBy = dashboardID, number, &actor.ID
	if err := tx.Create(&version).Error; err != nil {
		return fmt.Errorf("save dashboard version: %w", err)
	}
	if err := tx.Exec(`UPDATE core.dashboards SET updated_at = now(), updated_by = ? WHERE id = ?`, actor.ID, dashboardID).Error; err != nil {
		return fmt.Errorf("touch dashboard: %w", err)
	}
	return nil
}

func setForkedFromVersion(tx *gorm.DB, d *model.Dashboard, version int) error {
	if d.ForkedFrom == nil {
		return invalid("this dashboard was not copied from a template")
	}
	current, err := currentVersion(tx, *d.ForkedFrom)
	if err != nil {
		return err
	}
	if version < 1 || version > current {
		return invalid("forked_from_version must be a version of the template")
	}
	return tx.Exec(`UPDATE core.dashboards SET forked_from_version = ? WHERE id = ?`, version, d.ID).Error
}

func currentVersion(tx *gorm.DB, dashboardID string) (int, error) {
	var current int
	if err := tx.Raw(`SELECT COALESCE(max(version), 0) FROM core.dashboard_versions WHERE dashboard_id = ?`, dashboardID).
		Scan(&current).Error; err != nil {
		return 0, fmt.Errorf("get current version: %w", err)
	}
	return current, nil
}

// getDashboardView reads one version, or the current one when version is 0.
func getDashboardView(db *gorm.DB, dashboardID string, version int) (*DashboardView, error) {
	var view DashboardView
	if err := db.Raw(`SELECT * FROM core.dashboards WHERE id = ?`, dashboardID).Scan(&view.Dashboard).Error; err != nil {
		return nil, fmt.Errorf("get dashboard: %w", err)
	}
	if view.ID == "" {
		return nil, ErrNotFound
	}
	query := db.Where("dashboard_id = ?", dashboardID)
	if version > 0 {
		query = query.Where("version = ?", version)
	}
	var v model.DashboardVersion
	err := query.Order("version DESC").Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get dashboard version: %w", err)
	}
	view.Version, view.DocSchema, view.Message, view.Doc = v.Version, v.DocSchema, v.Message, v.Doc
	return &view, nil
}

// cleanVersion checks the document's shape only. Widget params cannot be
// validated until widget versions and their schemas are stored.
func cleanVersion(doc json.RawMessage, docSchema int, message string) (model.DashboardVersion, error) {
	var object map[string]json.RawMessage
	if len(doc) == 0 || json.Unmarshal(doc, &object) != nil || object == nil {
		return model.DashboardVersion{}, invalid("doc must be a JSON object")
	}
	if len(doc) > maxDocBytes {
		return model.DashboardVersion{}, invalid("doc must be at most %d KiB", maxDocBytes>>10)
	}
	if docSchema < 1 {
		return model.DashboardVersion{}, invalid("doc_schema must be a positive integer")
	}
	if len([]rune(message)) > 500 {
		return model.DashboardVersion{}, invalid("message must be at most 500 characters")
	}
	return model.DashboardVersion{Doc: doc, DocSchema: docSchema, Message: message}, nil
}

func is(got *string, want string) bool {
	return got != nil && *got == want
}
