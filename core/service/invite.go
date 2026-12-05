package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

const InviteTTL = 7 * 24 * time.Hour

type InviteView struct {
	model.Invite
	Roles []RoleRef `json:"roles"`
}

// CreatedInvite carries the secret token, which is only ever returned once.
type CreatedInvite struct {
	InviteView
	Token string `json:"token"`
}

type InviteInput struct {
	Email   string   `json:"email"`
	RoleIDs []string `json:"role_ids"`
}

func ListInvites(actor Actor, orgID string) ([]InviteView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return nil, err
	}
	var invites []model.Invite
	if err := database.DB.Where("org_id = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()", orgID).
		Order("created_at DESC").Find(&invites).Error; err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	return withInviteRoles(database.DB, invites)
}

func CreateInvite(actor Actor, orgID string, in InviteInput) (*CreatedInvite, error) {
	address, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || address.Name != "" || len(address.Address) > 254 {
		return nil, invalid("email must be a valid email address")
	}
	email := address.Address

	invite := model.Invite{ID: id.New(id.Invite), OrgID: orgID, Email: email, InvitedBy: &actor.ID, ExpiresAt: time.Now().Add(InviteTTL)}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate invite token: %w", err)
	}
	token := invite.ID + "." + base64.RawURLEncoding.EncodeToString(secret)
	sum := sha256.Sum256([]byte(token))
	invite.TokenHash = sum[:]

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.MembersInvite)
		if err != nil {
			return err
		}
		roles, err := listRoles(tx, orgID, nil)
		if err != nil {
			return err
		}
		var grant []string
		for _, roleID := range in.RoleIDs {
			i := slices.IndexFunc(roles, func(r RoleView) bool { return r.ID == roleID })
			if i < 0 {
				return invalid("unknown role %q", roleID)
			}
			if !access.canGrant(roles[i].System, roles[i].Permissions) {
				return ErrForbidden
			}
			if !slices.Contains(grant, roleID) {
				grant = append(grant, roleID)
			}
		}
		var members int64
		if err := tx.Raw(`
			SELECT count(*) FROM core.memberships m JOIN auth.entities e ON e.id = m.entity_id
			WHERE m.org_id = ? AND e.email = ?`, orgID, email).Scan(&members).Error; err != nil {
			return fmt.Errorf("check existing member: %w", err)
		}
		if members > 0 {
			return ErrAlreadyIn
		}
		// An expired invite would otherwise block a fresh one for the same email.
		if err := tx.Exec(`
			UPDATE core.invites SET revoked_at = now()
			WHERE org_id = ? AND email = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at <= now()`,
			orgID, email).Error; err != nil {
			return fmt.Errorf("retire expired invite: %w", err)
		}
		if err := tx.Create(&invite).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrInviteExists
			}
			return fmt.Errorf("create invite: %w", err)
		}
		for _, roleID := range grant {
			if err := tx.Create(&model.InviteRole{OrgID: orgID, InviteID: invite.ID, RoleID: roleID}).Error; err != nil {
				return fmt.Errorf("attach invite role: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	views, err := withInviteRoles(database.DB, []model.Invite{invite})
	if err != nil {
		return nil, err
	}
	return &CreatedInvite{InviteView: views[0], Token: token}, nil
}

func RevokeInvite(actor Actor, orgID, inviteID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return err
	}
	result := database.DB.Exec(`
		UPDATE core.invites SET revoked_at = now()
		WHERE id = ? AND org_id = ? AND accepted_at IS NULL AND revoked_at IS NULL`, inviteID, orgID)
	if result.Error != nil {
		return fmt.Errorf("revoke invite: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// AcceptInvite joins the organization with the roles the invite grants. Roles
// deleted since the invite was sent are simply not granted.
func AcceptInvite(actor Actor, token string) (*model.Organization, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	inviteID, _, ok := strings.Cut(token, ".")
	if !ok {
		return nil, ErrInvalidToken
	}
	var orgID string
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var invite model.Invite
		err := tx.Raw(`SELECT * FROM core.invites WHERE id = ? FOR UPDATE`, inviteID).Scan(&invite).Error
		if err != nil {
			return fmt.Errorf("load invite: %w", err)
		}
		sum := sha256.Sum256([]byte(token))
		if invite.ID == "" || subtle.ConstantTimeCompare(sum[:], invite.TokenHash) != 1 ||
			invite.AcceptedAt != nil || invite.RevokedAt != nil || time.Now().After(invite.ExpiresAt) {
			return ErrInvalidToken
		}
		orgID = invite.OrgID
		if err := lockOrg(tx, orgID); err != nil {
			return err
		}
		if _, err := memberType(tx, orgID, actor.ID); err == nil {
			return ErrAlreadyIn
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := tx.Create(&model.Membership{OrgID: orgID, EntityID: actor.ID, EntityType: actor.Type}).Error; err != nil {
			return fmt.Errorf("add member: %w", err)
		}
		var roleIDs []string
		if err := tx.Raw(`SELECT role_id FROM core.invite_roles WHERE invite_id = ?`, invite.ID).Scan(&roleIDs).Error; err != nil {
			return fmt.Errorf("load invite roles: %w", err)
		}
		if err := assignRoles(tx, orgID, actor.ID, roleIDs); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE core.invites SET accepted_at = now(), accepted_by = ? WHERE id = ?`, actor.ID, invite.ID).Error; err != nil {
			return fmt.Errorf("mark invite accepted: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getOrg(orgID)
}

func withInviteRoles(db *gorm.DB, invites []model.Invite) ([]InviteView, error) {
	views := make([]InviteView, len(invites))
	if len(invites) == 0 {
		return views, nil
	}
	ids := make([]string, len(invites))
	for i, inv := range invites {
		ids[i] = inv.ID
		views[i] = InviteView{Invite: inv, Roles: []RoleRef{}}
	}
	var rows []struct {
		InviteID string
		ID       string
		Name     string
		System   bool
	}
	if err := db.Raw(`
		SELECT ir.invite_id, r.id, r.name, r.system
		FROM core.invite_roles ir JOIN core.roles r ON r.id = ir.role_id
		WHERE ir.invite_id IN ?
		ORDER BY r.system DESC, r.name`, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list invite roles: %w", err)
	}
	for _, r := range rows {
		i := slices.Index(ids, r.InviteID)
		views[i].Roles = append(views[i].Roles, RoleRef{ID: r.ID, Name: r.Name, System: r.System})
	}
	return views, nil
}
