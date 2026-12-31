package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

const (
	maxDocBytes = 256 << 10
	maxEditors  = 100
)

var (
	ErrDashboardArchived = errors.New("this dashboard is archived; unarchive it to make changes")
	ErrStaleVersion      = errors.New("this dashboard has a newer version; reload it before saving")
)

// DashboardView is a dashboard with its current version and whether the
// caller may edit it.
type DashboardView struct {
	model.Dashboard
	Version   int             `json:"version"`
	DocSchema int             `json:"doc_schema"`
	Message   string          `json:"message"`
	Doc       json.RawMessage `json:"doc"`
	Editors   []string        `json:"editors" gorm:"-"`
	CanEdit   bool            `json:"can_edit" gorm:"-"`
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
}

type DashboardUpdate struct {
	Title      *string   `json:"title"`
	Restricted *bool     `json:"restricted"`
	Editors    *[]string `json:"editors"`
}

// ListDashboards returns every dashboard in the organization with its
// current version, archived ones last.
func ListDashboards(actor Actor, orgID string) ([]DashboardView, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	dashboards := []DashboardView{}
	err = database.DB.Raw(`
		SELECT d.*, v.version, v.doc_schema, v.message, v.doc
		FROM core.dashboards d
		JOIN LATERAL (
			SELECT version, doc_schema, message, doc FROM core.dashboard_versions
			WHERE dashboard_id = d.id ORDER BY version DESC LIMIT 1
		) v ON true
		WHERE d.org_id = ?
		ORDER BY d.archived_at IS NOT NULL, d.updated_at DESC`, orgID).Scan(&dashboards).Error
	if err != nil {
		return nil, fmt.Errorf("list dashboards: %w", err)
	}
	var rows []model.DashboardEditor
	if err := database.DB.Where("org_id = ?", orgID).Order("added_at, entity_id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list dashboard editors: %w", err)
	}
	editors := map[string][]string{}
	for _, r := range rows {
		editors[r.DashboardID] = append(editors[r.DashboardID], r.EntityID)
	}
	for i := range dashboards {
		dashboards[i].Editors = orEmpty(editors[dashboards[i].ID])
		dashboards[i].CanEdit = canEdit(&dashboards[i].Dashboard, dashboards[i].Editors, actor, access)
	}
	return dashboards, nil
}

func GetDashboard(actor Actor, orgID, dashboardID string) (*DashboardView, error) {
	return GetDashboardVersion(actor, orgID, dashboardID, 0)
}

// GetDashboardVersion reads one version, or the current one when version is 0.
func GetDashboardVersion(actor Actor, orgID, dashboardID string, version int) (*DashboardView, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	if _, err := orgDashboard(database.DB, orgID, dashboardID, false); err != nil {
		return nil, err
	}
	return dashboardView(database.DB, actor, access, dashboardID, version)
}

func ListDashboardVersions(actor Actor, orgID, dashboardID string) ([]VersionSummary, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := orgDashboard(database.DB, orgID, dashboardID, false); err != nil {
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

// CreateDashboard adds a dashboard every member can see and everyone who can
// create dashboards can edit.
func CreateDashboard(actor Actor, orgID string, in DashboardInput) (*DashboardView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	if !canCreate(access) {
		return nil, ErrForbidden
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
	d := model.Dashboard{ID: id.New(id.Dashboard), OrgID: orgID, Title: title, CreatedBy: &actor.ID, UpdatedBy: &actor.ID}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&d).Error; err != nil {
			return fmt.Errorf("create dashboard: %w", err)
		}
		return appendVersion(tx, d.ID, 1, actor, version)
	})
	if err != nil {
		return nil, err
	}
	return dashboardView(database.DB, actor, access, d.ID, 0)
}

// SaveDashboardVersion appends a version. BaseVersion must be the current
// one, so two people saving from the same version can't overwrite each other
// unseen.
func SaveDashboardVersion(actor Actor, orgID, dashboardID string, in VersionInput) (*DashboardView, error) {
	version, err := cleanVersion(in.Doc, in.DocSchema, in.Message)
	if err != nil {
		return nil, err
	}
	return changeDashboard(actor, orgID, dashboardID, func(tx *gorm.DB, d *model.Dashboard) error {
		if d.ArchivedAt != nil {
			return ErrDashboardArchived
		}
		current, err := currentVersion(tx, d.ID)
		if err != nil {
			return err
		}
		if in.BaseVersion != current {
			return ErrStaleVersion
		}
		return appendVersion(tx, d.ID, current+1, actor, version)
	})
}

// UpdateDashboard renames a dashboard or changes who may edit it. Only its
// creator and people with dashboards.manage can restrict it or choose its
// editors.
func UpdateDashboard(actor Actor, orgID, dashboardID string, in DashboardUpdate) (*DashboardView, error) {
	if in.Title == nil && in.Restricted == nil && in.Editors == nil {
		return nil, invalid("title, restricted or editors is required")
	}
	var editors []string
	if in.Editors != nil {
		editors = unique(*in.Editors)
		if len(editors) > maxEditors {
			return nil, invalid("a dashboard can have at most %d editors", maxEditors)
		}
	}
	var title string
	if in.Title != nil {
		clean, err := cleanName("title", *in.Title, 100)
		if err != nil {
			return nil, err
		}
		title = clean
	}
	return changeDashboard(actor, orgID, dashboardID, func(tx *gorm.DB, d *model.Dashboard) error {
		if d.ArchivedAt != nil {
			return ErrDashboardArchived
		}
		updates := map[string]any{"updated_at": gorm.Expr("now()"), "updated_by": actor.ID}
		if in.Title != nil {
			updates["title"] = title
		}
		if in.Restricted != nil || in.Editors != nil {
			access, err := loadAccess(tx, orgID, actor.ID)
			if err != nil {
				return err
			}
			if !canManageEditing(d, actor, access) {
				return ErrForbidden
			}
		}
		if in.Restricted != nil {
			updates["restricted"] = *in.Restricted
		}
		if in.Editors != nil {
			if err := setEditors(tx, d, editors, actor); err != nil {
				return err
			}
		}
		return tx.Model(&model.Dashboard{}).Where("id = ?", d.ID).Updates(updates).Error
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

// setEditors replaces a dashboard's editors, keeping when and by whom the
// ones that stay were added. Only new editors must be able to create
// dashboards, so someone who lost that permission doesn't block changes to
// the rest of the list.
func setEditors(tx *gorm.DB, d *model.Dashboard, editors []string, actor Actor) error {
	current, err := dashboardEditors(tx, d.ID)
	if err != nil {
		return err
	}
	if len(editors) > 0 {
		var users int64
		if err := tx.Raw(`SELECT count(*) FROM core.memberships WHERE org_id = ? AND entity_id IN ? AND entity_type = 'user'`,
			d.OrgID, editors).Scan(&users).Error; err != nil {
			return fmt.Errorf("check editors: %w", err)
		}
		if int(users) != len(editors) {
			return invalid("editors must be people in the organization")
		}
		for _, entityID := range editors {
			if slices.Contains(current, entityID) {
				continue
			}
			access, err := loadAccess(tx, d.OrgID, entityID)
			if err != nil {
				return err
			}
			if !canCreate(access) {
				return invalid("editors must have permission to create dashboards")
			}
		}
	}
	remove := tx.Where("dashboard_id = ?", d.ID)
	if len(editors) > 0 {
		remove = remove.Where("entity_id NOT IN ?", editors)
	}
	if err := remove.Delete(&model.DashboardEditor{}).Error; err != nil {
		return fmt.Errorf("remove dashboard editors: %w", err)
	}
	for _, entityID := range editors {
		if err := tx.Exec(`INSERT INTO core.dashboard_editors (dashboard_id, org_id, entity_id, added_by) VALUES (?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, d.ID, d.OrgID, entityID, actor.ID).Error; err != nil {
			return fmt.Errorf("add dashboard editor: %w", err)
		}
	}
	return nil
}

// changeDashboard runs change on a dashboard the caller may edit, holding a
// row lock so versions are numbered one at a time.
func changeDashboard(actor Actor, orgID, dashboardID string, change func(*gorm.DB, *model.Dashboard) error) (*DashboardView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	var access *Access
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		a, err := loadAccess(tx, orgID, actor.ID)
		if err != nil {
			return err
		}
		access = a
		d, err := orgDashboard(tx, orgID, dashboardID, true)
		if err != nil {
			return err
		}
		editors, err := dashboardEditors(tx, d.ID)
		if err != nil {
			return err
		}
		if !canEdit(d, editors, actor, access) {
			return ErrForbidden
		}
		return change(tx, d)
	})
	if err != nil {
		return nil, err
	}
	return dashboardView(database.DB, actor, access, dashboardID, 0)
}

// The web app mirrors these. dashboards.manage allows everything on every
// dashboard; dashboards.create allows creating and editing, but a restricted
// dashboard only by its creator and its editors.
func canCreate(access *Access) bool {
	return access.Has(permission.DashboardsCreate) || access.Has(permission.DashboardsManage)
}

func canEdit(d *model.Dashboard, editors []string, actor Actor, access *Access) bool {
	if access.Has(permission.DashboardsManage) {
		return true
	}
	return access.Has(permission.DashboardsCreate) &&
		(!d.Restricted || is(d.CreatedBy, actor.ID) || slices.Contains(editors, actor.ID))
}

func canManageEditing(d *model.Dashboard, actor Actor, access *Access) bool {
	return access.Has(permission.DashboardsManage) || (access.Has(permission.DashboardsCreate) && is(d.CreatedBy, actor.ID))
}

func dashboardEditors(db *gorm.DB, dashboardID string) ([]string, error) {
	editors := []string{}
	if err := db.Model(&model.DashboardEditor{}).Where("dashboard_id = ?", dashboardID).
		Order("added_at, entity_id").Pluck("entity_id", &editors).Error; err != nil {
		return nil, fmt.Errorf("list dashboard editors: %w", err)
	}
	return editors, nil
}

func orgDashboard(tx *gorm.DB, orgID, dashboardID string, lock bool) (*model.Dashboard, error) {
	query := `SELECT * FROM core.dashboards WHERE org_id = ? AND id = ?`
	if lock {
		query += ` FOR UPDATE`
	}
	var d model.Dashboard
	if err := tx.Raw(query, orgID, dashboardID).Scan(&d).Error; err != nil {
		return nil, fmt.Errorf("get dashboard: %w", err)
	}
	if d.ID == "" {
		return nil, ErrNotFound
	}
	return &d, nil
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

func currentVersion(tx *gorm.DB, dashboardID string) (int, error) {
	var current int
	if err := tx.Raw(`SELECT COALESCE(max(version), 0) FROM core.dashboard_versions WHERE dashboard_id = ?`, dashboardID).
		Scan(&current).Error; err != nil {
		return 0, fmt.Errorf("get current version: %w", err)
	}
	return current, nil
}

func dashboardView(db *gorm.DB, actor Actor, access *Access, dashboardID string, version int) (*DashboardView, error) {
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
	editors, err := dashboardEditors(db, dashboardID)
	if err != nil {
		return nil, err
	}
	view.Editors = editors
	view.CanEdit = canEdit(&view.Dashboard, editors, actor, access)
	return &view, nil
}

// cleanVersion checks the document's shape only; widgets are the web app's
// concern.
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

func unique(ids []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func orEmpty(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

func is(got *string, want string) bool {
	return got != nil && *got == want
}
