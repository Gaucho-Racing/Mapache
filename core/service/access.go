package service

import (
	"errors"
	"fmt"
	"slices"

	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("you do not have permission to do that")
	ErrUsersOnly    = errors.New("only users can do that")
	ErrLastOwner    = errors.New("an organization must keep at least one owner")
	ErrSystemRole   = errors.New("the owner role cannot be changed")
	ErrSlugTaken    = errors.New("that slug is already taken")
	ErrRoleTaken    = errors.New("a role with that name already exists")
	ErrAlreadyIn    = errors.New("already a member of this organization")
	ErrInviteExists = errors.New("there is already a pending invite for that email")
	ErrInvalidToken = errors.New("invite is invalid or has expired")
)

// ValidationError is a problem with the request itself.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// Actor is the authenticated caller.
type Actor struct {
	ID   string
	Type model.EntityType
}

func (a Actor) requireUser() error {
	if a.Type != model.EntityTypeUser {
		return ErrUsersOnly
	}
	return nil
}

// Access is what an entity may do in one organization: the union of the
// permissions of every role it holds. Holding the system role grants all.
type Access struct {
	Owner       bool
	permissions map[string]bool
}

func (a *Access) Has(p permission.Permission) bool {
	return a.Owner || a.permissions[string(p)]
}

// Permissions lists the effective permissions, expanding the system role to
// the whole catalog.
func (a *Access) Permissions() []string {
	var out []string
	for _, p := range permission.All() {
		if a.Has(p) {
			out = append(out, string(p))
		}
	}
	return out
}

// canGrant reports whether the holder may hand out, edit or take away a role
// with these permissions. Nobody can give away more than they hold, and only
// owners can touch the system role.
func (a *Access) canGrant(system bool, perms []string) bool {
	if a.Owner {
		return true
	}
	if system {
		return false
	}
	return !slices.ContainsFunc(perms, func(p string) bool { return !a.permissions[p] })
}

// loadAccess returns ErrNotFound for non-members so organizations stay
// invisible to outsiders.
func loadAccess(db *gorm.DB, orgID, entityID string) (*Access, error) {
	var member int64
	if err := db.Raw(`SELECT count(*) FROM core.memberships WHERE org_id = ? AND entity_id = ?`, orgID, entityID).
		Scan(&member).Error; err != nil {
		return nil, fmt.Errorf("check membership: %w", err)
	}
	if member == 0 {
		return nil, ErrNotFound
	}
	var rows []struct {
		System     bool
		Permission *string
	}
	if err := db.Raw(`
		SELECT r.system, rp.permission
		FROM core.membership_roles mr
		JOIN core.roles r ON r.id = mr.role_id
		LEFT JOIN core.role_permissions rp ON rp.role_id = r.id
		WHERE mr.org_id = ? AND mr.entity_id = ?`, orgID, entityID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load permissions: %w", err)
	}
	access := &Access{permissions: map[string]bool{}}
	for _, r := range rows {
		access.Owner = access.Owner || r.System
		if r.Permission != nil {
			access.permissions[*r.Permission] = true
		}
	}
	return access, nil
}

func requirePermission(db *gorm.DB, orgID string, actor Actor, p permission.Permission) (*Access, error) {
	access, err := loadAccess(db, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	if !access.Has(p) {
		return nil, ErrForbidden
	}
	return access, nil
}

// lockOrg serializes every change to an organization's members and roles, so
// the last-owner check cannot race.
func lockOrg(tx *gorm.DB, orgID string) error {
	var id string
	if err := tx.Raw(`SELECT id FROM core.organizations WHERE id = ? FOR UPDATE`, orgID).Scan(&id).Error; err != nil {
		return fmt.Errorf("lock organization: %w", err)
	}
	if id == "" {
		return ErrNotFound
	}
	return nil
}

func ensureOwnerRemains(tx *gorm.DB, orgID string) error {
	var owners int64
	if err := tx.Raw(`
		SELECT count(*) FROM core.membership_roles mr
		JOIN core.roles r ON r.id = mr.role_id
		WHERE mr.org_id = ? AND r.system`, orgID).Scan(&owners).Error; err != nil {
		return fmt.Errorf("count owners: %w", err)
	}
	if owners == 0 {
		return ErrLastOwner
	}
	return nil
}
