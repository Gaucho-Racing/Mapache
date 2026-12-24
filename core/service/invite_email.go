package service

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"strings"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/notify"
)

//go:embed templates/invite-email.html
var templates embed.FS

var inviteEmail = template.Must(template.ParseFS(templates, "templates/invite-email.html"))

// emailInvite tells the invitee about a new invite. Failing to send never
// undoes the invite, which the invitee also sees in Mapache.
func emailInvite(ctx context.Context, invite InviteView) (bool, error) {
	client := notify.Client{URL: config.NotifyServiceURL, Token: config.NotifyToken, SenderID: config.NotifyEmailSenderID}
	if !client.Configured() {
		slog.Warn("NOTIFY_TOKEN is not set, not emailing invite", "invite_id", invite.ID, "email", invite.Email)
		return false, nil
	}
	var details struct {
		OrgName      string
		InviterFirst *string
		InviterLast  *string
		InviterEmail *string
	}
	if err := database.DB.WithContext(ctx).Raw(`
		SELECT o.name AS org_name, u.first_name AS inviter_first, u.last_name AS inviter_last, e.email AS inviter_email
		FROM core.organizations o
		LEFT JOIN auth.entities e ON e.id = ?
		LEFT JOIN core.users u ON u.entity_id = e.id
		WHERE o.id = ?`, invite.InvitedBy, invite.OrgID).Scan(&details).Error; err != nil {
		return false, fmt.Errorf("load invite details: %w", err)
	}
	inviter := "Someone"
	if name := personName(details.InviterFirst, details.InviterLast, details.InviterEmail); name != nil {
		inviter = *name
	}
	roleNames := make([]string, len(invite.Roles))
	for i, r := range invite.Roles {
		roleNames[i] = r.Name
	}
	roles := strings.Join(roleNames, ", ")
	base := config.WebURL
	url := base + "/invites"
	days := int(InviteTTL.Hours() / 24)

	var html bytes.Buffer
	if err := inviteEmail.Execute(&html, map[string]any{
		"OrgName": details.OrgName,
		"Inviter": inviter,
		"Roles":   roles,
		"Email":   invite.Email,
		"URL":     url,
		"Days":    days,
		"LogoURL": base + "/mapache.png",
	}); err != nil {
		return false, fmt.Errorf("render invite email: %w", err)
	}
	text := fmt.Sprintf("%s invited you to join %s on Mapache.\n\nView the invite at %s and sign in or create an account with %s to accept. It expires in %d days.",
		inviter, details.OrgName, url, invite.Email, days)
	if err := client.Send(ctx, notify.Email{
		To:       invite.Email,
		Category: "org-invite",
		Subject:  fmt.Sprintf("%s invited you to join %s on Mapache", inviter, details.OrgName),
		Text:     text,
		HTML:     html.String(),
	}); err != nil {
		return false, err
	}
	return true, nil
}
