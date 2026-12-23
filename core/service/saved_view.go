package service

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"gorm.io/gorm"
)

const maxStateBytes = 64 << 10

var ErrSavedViewTaken = errors.New("you already have a saved view with this name")

type SavedViewInput struct {
	Name        string          `json:"name"`
	DashboardID *string         `json:"dashboard_id"`
	State       json.RawMessage `json:"state"`
}

type ShareLinkInput struct {
	Version int             `json:"version"`
	State   json.RawMessage `json:"state"`
}

// ShareLinkView carries the pinned document, so a link opens for members who
// cannot see the personal dashboard it was made from.
type ShareLinkView struct {
	model.ShareLink
	Title     string          `json:"title"`
	DocSchema int             `json:"doc_schema"`
	Doc       json.RawMessage `json:"doc"`
}

func ListSavedViews(actor Actor, orgID string) ([]model.SavedView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	views := []model.SavedView{}
	if err := database.DB.Where("org_id = ? AND owner_id = ?", orgID, actor.ID).Order("name").Find(&views).Error; err != nil {
		return nil, fmt.Errorf("list saved views: %w", err)
	}
	return views, nil
}

func CreateSavedView(actor Actor, orgID string, in SavedViewInput) (*model.SavedView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	name, err := cleanName("name", in.Name, 100)
	if err != nil {
		return nil, err
	}
	if err := checkState(in.State); err != nil {
		return nil, err
	}
	view := model.SavedView{
		ID: id.New(id.SavedView), OrgID: orgID, DashboardID: in.DashboardID, OwnerID: actor.ID, Name: name, State: in.State,
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := loadAccess(tx, orgID, actor.ID); err != nil {
			return err
		}
		if in.DashboardID != nil {
			if _, err := visibleDashboard(tx, orgID, actor, *in.DashboardID, false); err != nil {
				return err
			}
		}
		if err := tx.Create(&view).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrSavedViewTaken
			}
			return fmt.Errorf("create saved view: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func DeleteSavedView(actor Actor, orgID, viewID string) error {
	if err := actor.requireUser(); err != nil {
		return err
	}
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return err
	}
	res := database.DB.Exec(`DELETE FROM core.saved_views WHERE org_id = ? AND owner_id = ? AND id = ?`, orgID, actor.ID, viewID)
	if res.Error != nil {
		return fmt.Errorf("delete saved view: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func CreateShareLink(actor Actor, orgID, dashboardID string, in ShareLinkInput) (*model.ShareLink, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	if err := checkState(in.State); err != nil {
		return nil, err
	}
	link := model.ShareLink{
		ID: id.New(id.ShareLink), OrgID: orgID, DashboardID: dashboardID, DashboardVersion: in.Version, State: in.State, CreatedBy: &actor.ID,
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := loadAccess(tx, orgID, actor.ID); err != nil {
			return err
		}
		if _, err := visibleDashboard(tx, orgID, actor, dashboardID, false); err != nil {
			return err
		}
		current, err := currentVersion(tx, dashboardID)
		if err != nil {
			return err
		}
		if in.Version < 1 || in.Version > current {
			return invalid("version must be a version of this dashboard")
		}
		if err := tx.Create(&link).Error; err != nil {
			return fmt.Errorf("create share link: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &link, nil
}

// GetShareLink opens for any member of the organization who has the link.
func GetShareLink(actor Actor, orgID, linkID string) (*ShareLinkView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	var link model.ShareLink
	err := database.DB.Where("org_id = ? AND id = ?", orgID, linkID).Take(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get share link: %w", err)
	}
	pinned, err := getDashboardView(database.DB, link.DashboardID, link.DashboardVersion)
	if err != nil {
		return nil, err
	}
	return &ShareLinkView{ShareLink: link, Title: pinned.Title, DocSchema: pinned.DocSchema, Doc: pinned.Doc}, nil
}

// checkState checks the shape only: the client owns the view state's format
// and checks it when a view is opened.
func checkState(state json.RawMessage) error {
	var object map[string]json.RawMessage
	if len(state) == 0 || json.Unmarshal(state, &object) != nil || object == nil {
		return invalid("state must be a JSON object")
	}
	if len(state) > maxStateBytes {
		return invalid("state must be at most %d KiB", maxStateBytes>>10)
	}
	return nil
}
