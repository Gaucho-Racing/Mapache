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

// CreatedInvite reports whether the invite email went out. The invite exists
// either way and shows up for the invitee in Mapache.
type CreatedInvite struct {
	InviteView
	EmailSent bool `json:"email_sent"`
}

type InviteInput struct {
	Email   string   `json:"email"`
	RoleIDs []string `json:"role_ids"`
}

// ReceivedInvite is a pending invite as its invitee sees it.
type ReceivedInvite struct {
	ID        string    `json:"id"`
	Org       OrgRef    `json:"org"`
	Roles     []RoleRef `json:"roles"`
	InvitedBy *string   `json:"invited_by"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type OrgRef struct {
	ID      string  `json:"id"`
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	LogoURL *string `json:"logo_url"`
}

const pendingInvite = "accepted_at IS NULL AND revoked_at IS NULL AND declined_at IS NULL"

func ListInvites(actor Actor, orgID string) ([]InviteView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return nil, err
	}
	var invites []model.Invite
	if err := database.DB.Where("org_id = ? AND "+pendingInvite+" AND expires_at > now()", orgID).
		Order("created_at DESC").Find(&invites).Error; err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	return withInviteRoles(database.DB, invites)
}

func CreateInvite(ctx context.Context, actor Actor, orgID string, in InviteInput) (*CreatedInvite, error) {
	address, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || address.Name != "" || len(address.Address) > 254 {
		return nil, invalid("email must be a valid email address")
	}
	email := address.Address

	invite := model.Invite{ID: id.New(id.Invite), OrgID: orgID, Email: email, InvitedBy: &actor.ID, ExpiresAt: time.Now().Add(InviteTTL)}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.MembersInvite)
		if err != nil {
			return err
		}
		grant, err := grantableRoles(tx, orgID, access, in.RoleIDs, true)
		if err != nil {
			return err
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
			WHERE org_id = ? AND email = ? AND `+pendingInvite+` AND expires_at <= now()`,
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
	sent, err := emailInvite(ctx, views[0])
	if err != nil {
		slog.Error("send invite email", "invite_id", invite.ID, "error", err)
	}
	return &CreatedInvite{InviteView: views[0], EmailSent: sent}, nil
}

func RevokeInvite(actor Actor, orgID, inviteID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return err
	}
	result := database.DB.Exec(`
		UPDATE core.invites SET revoked_at = now()
		WHERE id = ? AND org_id = ? AND `+pendingInvite, inviteID, orgID)
	if result.Error != nil {
		return fmt.Errorf("revoke invite: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ListReceivedInvites returns the pending invites sent to the user's email.
// Access tokens only reach core once the email is verified, so the match
// proves the user owns the address.
func ListReceivedInvites(actor Actor) ([]ReceivedInvite, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	var rows []struct {
		ID           string
		OrgID        string
		OrgSlug      string
		OrgName      string
		OrgLogoURL   *string
		InviterFirst *string
		InviterLast  *string
		InviterEmail *string
		ExpiresAt    time.Time
		CreatedAt    time.Time
	}
	if err := database.DB.Raw(`
		SELECT i.id, o.id AS org_id, o.slug AS org_slug, o.name AS org_name, o.logo_url AS org_logo_url,
			u.first_name AS inviter_first, u.last_name AS inviter_last, ie.email AS inviter_email,
			i.expires_at, i.created_at
		FROM core.invites i
		JOIN auth.entities me ON me.id = ? AND me.email = i.email
		JOIN core.organizations o ON o.id = i.org_id
		LEFT JOIN auth.entities ie ON ie.id = i.invited_by
		LEFT JOIN core.users u ON u.entity_id = i.invited_by
		WHERE i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.declined_at IS NULL AND i.expires_at > now()
			AND NOT EXISTS (SELECT 1 FROM core.memberships m WHERE m.org_id = i.org_id AND m.entity_id = me.id)
		ORDER BY i.created_at DESC`, actor.ID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list received invites: %w", err)
	}
	invites := make([]model.Invite, len(rows))
	for i, r := range rows {
		invites[i] = model.Invite{ID: r.ID}
	}
	withRoles, err := withInviteRoles(database.DB, invites)
	if err != nil {
		return nil, err
	}
	received := make([]ReceivedInvite, len(rows))
	for i, r := range rows {
		received[i] = ReceivedInvite{
			ID:        r.ID,
			Org:       OrgRef{ID: r.OrgID, Slug: r.OrgSlug, Name: r.OrgName, LogoURL: r.OrgLogoURL},
			Roles:     withRoles[i].Roles,
			InvitedBy: personName(r.InviterFirst, r.InviterLast, r.InviterEmail),
			ExpiresAt: r.ExpiresAt,
			CreatedAt: r.CreatedAt,
		}
	}
	return received, nil
}

// AcceptInvite joins the organization with the roles the invite grants. Roles
// deleted since the invite was sent are simply not granted.
func AcceptInvite(actor Actor, inviteID string) (*model.Organization, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	var orgID string
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		invite, err := lockReceivedInvite(tx, actor, inviteID)
		if err != nil {
			return err
		}
		orgID = invite.OrgID
		if err := lockOrg(tx, orgID); err != nil {
			return err
		}
		var roleIDs []string
		if err := tx.Raw(`SELECT role_id FROM core.invite_roles WHERE invite_id = ?`, invite.ID).Scan(&roleIDs).Error; err != nil {
			return fmt.Errorf("load invite roles: %w", err)
		}
		if err := addMember(tx, orgID, actor, roleIDs); err != nil {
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

func DeclineInvite(actor Actor, inviteID string) error {
	if err := actor.requireUser(); err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		invite, err := lockReceivedInvite(tx, actor, inviteID)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE core.invites SET declined_at = now() WHERE id = ?`, invite.ID).Error; err != nil {
			return fmt.Errorf("decline invite: %w", err)
		}
		return nil
	})
}

// lockReceivedInvite loads a pending invite addressed to the actor's email.
// Anything else, including invites for other addresses, is not found.
func lockReceivedInvite(tx *gorm.DB, actor Actor, inviteID string) (*model.Invite, error) {
	var invite model.Invite
	err := tx.Raw(`
		SELECT i.* FROM core.invites i
		JOIN auth.entities me ON me.id = ? AND me.email = i.email
		WHERE i.id = ? AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.declined_at IS NULL AND i.expires_at > now()
		FOR UPDATE OF i`, actor.ID, inviteID).Scan(&invite).Error
	if err != nil {
		return nil, fmt.Errorf("load invite: %w", err)
	}
	if invite.ID == "" {
		return nil, ErrNotFound
	}
	return &invite, nil
}

// addMember joins a user to an organization the caller has already locked.
func addMember(tx *gorm.DB, orgID string, actor Actor, roleIDs []string) error {
	if _, err := memberType(tx, orgID, actor.ID); err == nil {
		return ErrAlreadyIn
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := tx.Create(&model.Membership{OrgID: orgID, EntityID: actor.ID, EntityType: actor.Type}).Error; err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	return assignRoles(tx, orgID, actor.ID, roleIDs)
}

// grantableRoles validates the roles an invite or invite code would grant,
// which the actor must be able to grant themselves.
func grantableRoles(tx *gorm.DB, orgID string, access *Access, roleIDs []string, allowOwner bool) ([]string, error) {
	roles, err := listRoles(tx, orgID, nil)
	if err != nil {
		return nil, err
	}
	var grant []string
	for _, roleID := range roleIDs {
		i := slices.IndexFunc(roles, func(r RoleView) bool { return r.ID == roleID })
		if i < 0 {
			return nil, invalid("unknown role %q", roleID)
		}
		if roles[i].System && !allowOwner {
			return nil, invalid("invite codes cannot grant the %s role", roles[i].Name)
		}
		if !access.canGrant(roles[i].System, roles[i].Permissions) {
			return nil, ErrForbidden
		}
		if !slices.Contains(grant, roleID) {
			grant = append(grant, roleID)
		}
	}
	return grant, nil
}

func personName(first, last, email *string) *string {
	if first != nil && last != nil {
		name := strings.TrimSpace(*first + " " + *last)
		return &name
	}
	return email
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
