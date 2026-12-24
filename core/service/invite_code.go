package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

// Crockford-style base32 without 0, 1, I and O, so codes survive being read
// aloud or typed from a screenshot. Twelve characters give 60 bits.
const (
	inviteCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	inviteCodeGroups   = 3
	inviteCodeGroupLen = 4
	maxInviteCodeUses  = 10000
	maxInviteCodeTTL   = 365 * 24 * time.Hour
)

var ErrInvalidCode = errors.New("that invite code is invalid, expired or used up")

type InviteCodeView struct {
	model.InviteCode
	Roles []RoleRef `json:"roles"`
}

type InviteCodeInput struct {
	RoleIDs   []string   `json:"role_ids"`
	ExpiresAt *time.Time `json:"expires_at"`
	MaxUses   *int       `json:"max_uses"`
}

// InviteCodePreview is what someone holding a code sees before joining.
type InviteCodePreview struct {
	Org    OrgRef    `json:"org"`
	Roles  []RoleRef `json:"roles"`
	Member bool      `json:"member"`
}

func ListInviteCodes(actor Actor, orgID string) ([]InviteCodeView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return nil, err
	}
	var codes []model.InviteCode
	if err := database.DB.Where("org_id = ? AND revoked_at IS NULL", orgID).
		Order("created_at DESC").Find(&codes).Error; err != nil {
		return nil, fmt.Errorf("list invite codes: %w", err)
	}
	return withInviteCodeRoles(database.DB, codes)
}

func CreateInviteCode(actor Actor, orgID string, in InviteCodeInput) (*InviteCodeView, error) {
	if in.ExpiresAt != nil {
		if !in.ExpiresAt.After(time.Now()) {
			return nil, invalid("expires_at must be in the future")
		}
		if in.ExpiresAt.After(time.Now().Add(maxInviteCodeTTL)) {
			return nil, invalid("expires_at must be within a year")
		}
	}
	if in.MaxUses != nil && (*in.MaxUses < 1 || *in.MaxUses > maxInviteCodeUses) {
		return nil, invalid("max_uses must be between 1 and %d", maxInviteCodeUses)
	}
	code, err := newInviteCode()
	if err != nil {
		return nil, err
	}
	invite := model.InviteCode{ID: id.New(id.InviteCode), OrgID: orgID, Code: code, CreatedBy: &actor.ID, ExpiresAt: in.ExpiresAt, MaxUses: in.MaxUses}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		access, err := requirePermission(tx, orgID, actor, permission.MembersInvite)
		if err != nil {
			return err
		}
		grant, err := grantableRoles(tx, orgID, access, in.RoleIDs, false)
		if err != nil {
			return err
		}
		if err := tx.Create(&invite).Error; err != nil {
			return fmt.Errorf("create invite code: %w", err)
		}
		for _, roleID := range grant {
			if err := tx.Create(&model.InviteCodeRole{OrgID: orgID, CodeID: invite.ID, RoleID: roleID}).Error; err != nil {
				return fmt.Errorf("attach invite code role: %w", err)
			}
		}
		return tx.Where("id = ?", invite.ID).Take(&invite).Error
	})
	if err != nil {
		return nil, err
	}
	views, err := withInviteCodeRoles(database.DB, []model.InviteCode{invite})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func RevokeInviteCode(actor Actor, orgID, codeID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.MembersInvite); err != nil {
		return err
	}
	result := database.DB.Exec(`
		UPDATE core.invite_codes SET revoked_at = now()
		WHERE id = ? AND org_id = ? AND revoked_at IS NULL`, codeID, orgID)
	if result.Error != nil {
		return fmt.Errorf("revoke invite code: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func PreviewInviteCode(actor Actor, raw string) (*InviteCodePreview, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	code, err := usableInviteCode(database.DB, raw, false)
	if err != nil {
		return nil, err
	}
	org, err := getOrg(code.OrgID)
	if err != nil {
		return nil, err
	}
	views, err := withInviteCodeRoles(database.DB, []model.InviteCode{*code})
	if err != nil {
		return nil, err
	}
	_, err = memberType(database.DB, code.OrgID, actor.ID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	return &InviteCodePreview{
		Org:    OrgRef{ID: org.ID, Slug: org.Slug, Name: org.Name, LogoURL: org.LogoURL},
		Roles:  views[0].Roles,
		Member: err == nil,
	}, nil
}

// RedeemInviteCode joins the organization with the code's current roles.
func RedeemInviteCode(actor Actor, raw string) (*model.Organization, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	var orgID string
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		code, err := usableInviteCode(tx, raw, true)
		if err != nil {
			return err
		}
		orgID = code.OrgID
		if err := lockOrg(tx, orgID); err != nil {
			return err
		}
		var roleIDs []string
		if err := tx.Raw(`SELECT role_id FROM core.invite_code_roles WHERE code_id = ?`, code.ID).Scan(&roleIDs).Error; err != nil {
			return fmt.Errorf("load invite code roles: %w", err)
		}
		if err := addMember(tx, orgID, actor, roleIDs); err != nil {
			return err
		}
		// Leaving and rejoining with the same code counts as one use.
		redeemed := tx.Exec(`
			INSERT INTO core.invite_code_redemptions (code_id, entity_id) VALUES (?, ?)
			ON CONFLICT (code_id, entity_id) DO NOTHING`, code.ID, actor.ID)
		if redeemed.Error != nil {
			return fmt.Errorf("record redemption: %w", redeemed.Error)
		}
		if redeemed.RowsAffected == 0 {
			return nil
		}
		if err := tx.Exec(`UPDATE core.invite_codes SET uses = uses + 1 WHERE id = ?`, code.ID).Error; err != nil {
			return fmt.Errorf("count redemption: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getOrg(orgID)
}

// usableInviteCode finds a code that is not revoked, expired or used up,
// accepting it with or without dashes and in any case.
func usableInviteCode(tx *gorm.DB, raw string, lock bool) (*model.InviteCode, error) {
	code, ok := normalizeInviteCode(raw)
	if !ok {
		return nil, ErrInvalidCode
	}
	query := `
		SELECT * FROM core.invite_codes
		WHERE code = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
			AND (max_uses IS NULL OR uses < max_uses)`
	if lock {
		query += " FOR UPDATE"
	}
	var invite model.InviteCode
	if err := tx.Raw(query, code).Scan(&invite).Error; err != nil {
		return nil, fmt.Errorf("load invite code: %w", err)
	}
	if invite.ID == "" {
		return nil, ErrInvalidCode
	}
	return &invite, nil
}

func normalizeInviteCode(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch {
		case r == '-' || r == ' ':
			continue
		case strings.ContainsRune(inviteCodeAlphabet, r):
			b.WriteRune(r)
		default:
			return "", false
		}
	}
	plain := b.String()
	if len(plain) != inviteCodeGroups*inviteCodeGroupLen {
		return "", false
	}
	groups := make([]string, inviteCodeGroups)
	for i := range groups {
		groups[i] = plain[i*inviteCodeGroupLen : (i+1)*inviteCodeGroupLen]
	}
	return strings.Join(groups, "-"), true
}

func newInviteCode() (string, error) {
	buf := make([]byte, inviteCodeGroups*inviteCodeGroupLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate invite code: %w", err)
	}
	// 256 is a multiple of the 32-letter alphabet, so this has no modulo bias.
	for i, b := range buf {
		buf[i] = inviteCodeAlphabet[int(b)%len(inviteCodeAlphabet)]
	}
	code, _ := normalizeInviteCode(string(buf))
	return code, nil
}

func withInviteCodeRoles(db *gorm.DB, codes []model.InviteCode) ([]InviteCodeView, error) {
	views := make([]InviteCodeView, len(codes))
	if len(codes) == 0 {
		return views, nil
	}
	ids := make([]string, len(codes))
	for i, c := range codes {
		ids[i] = c.ID
		views[i] = InviteCodeView{InviteCode: c, Roles: []RoleRef{}}
	}
	var rows []struct {
		CodeID string
		ID     string
		Name   string
		System bool
	}
	if err := db.Raw(`
		SELECT cr.code_id, r.id, r.name, r.system
		FROM core.invite_code_roles cr JOIN core.roles r ON r.id = cr.role_id
		WHERE cr.code_id IN ?
		ORDER BY r.system DESC, r.name`, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list invite code roles: %w", err)
	}
	for _, r := range rows {
		i := slices.Index(ids, r.CodeID)
		views[i].Roles = append(views[i].Roles, RoleRef{ID: r.ID, Name: r.Name, System: r.System})
	}
	return views, nil
}
