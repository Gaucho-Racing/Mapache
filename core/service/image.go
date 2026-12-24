package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/depot"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	_ "golang.org/x/image/webp"
	"gorm.io/gorm"
)

const (
	MaxImageBytes = 2 << 20
	minImageSide  = 64
	maxImageSide  = 1024
)

var ErrUploadsUnavailable = errors.New("image uploads are not available right now")

var imageTypes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
}

func depotClient() depot.Client {
	return depot.Client{URL: config.DepotServiceURL, Token: config.DepotToken, Bucket: config.DepotBucket}
}

func UploadsEnabled() bool {
	return depotClient().Configured()
}

// checkImage accepts only square PNG, JPEG or WebP images, judged by their
// bytes rather than anything the client claims, and decodes them fully so a
// truncated or malformed file never reaches Depot.
func checkImage(body []byte) (string, error) {
	if len(body) == 0 {
		return "", invalid("image is empty")
	}
	if len(body) > MaxImageBytes {
		return "", invalid("image must be at most %d MB", MaxImageBytes>>20)
	}
	contentType := http.DetectContentType(body)
	if _, ok := imageTypes[contentType]; !ok {
		return "", invalid("image must be a PNG, JPEG or WebP")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return "", invalid("image could not be read")
	}
	if cfg.Width != cfg.Height {
		return "", invalid("image must be square")
	}
	if cfg.Width < minImageSide || cfg.Width > maxImageSide {
		return "", invalid("image must be between %d and %d pixels wide", minImageSide, maxImageSide)
	}
	if _, _, err := image.Decode(bytes.NewReader(body)); err != nil {
		return "", invalid("image could not be read")
	}
	return contentType, nil
}

func storeImage(ctx context.Context, body []byte, path string, tags map[string]string) (string, error) {
	contentType, err := checkImage(body)
	if err != nil {
		return "", err
	}
	client := depotClient()
	if !client.Configured() {
		return "", ErrUploadsUnavailable
	}
	file, err := client.Upload(ctx, depot.Upload{
		Name:        path + imageTypes[contentType],
		Path:        path,
		ContentType: contentType,
		Public:      true,
		Tags:        tags,
		Body:        body,
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUploadsUnavailable, err)
	}
	return client.PublicURL(file.ID), nil
}

func SetAvatar(ctx context.Context, actor Actor, body []byte) (*UserView, error) {
	if err := requireProfile(actor); err != nil {
		return nil, err
	}
	url, err := storeImage(ctx, body, "users/"+actor.ID+"/avatar", map[string]string{"kind": "avatar", "entity_id": actor.ID})
	if err != nil {
		return nil, err
	}
	return setAvatarURL(actor, &url)
}

func RemoveAvatar(actor Actor) (*UserView, error) {
	if err := actor.requireUser(); err != nil {
		return nil, err
	}
	return setAvatarURL(actor, nil)
}

func requireProfile(actor Actor) error {
	if err := actor.requireUser(); err != nil {
		return err
	}
	var count int64
	if err := database.DB.Model(&model.User{}).Where("entity_id = ?", actor.ID).Count(&count).Error; err != nil {
		return fmt.Errorf("check profile: %w", err)
	}
	if count == 0 {
		return invalid("save your name before adding a photo")
	}
	return nil
}

func setAvatarURL(actor Actor, url *string) (*UserView, error) {
	err := database.DB.Model(&model.User{}).Where("entity_id = ?", actor.ID).
		Updates(map[string]any{"avatar_url": url, "updated_at": gorm.Expr("now()")}).Error
	if err != nil {
		return nil, fmt.Errorf("save avatar: %w", err)
	}
	return GetProfile(actor.ID)
}

func SetOrgLogo(ctx context.Context, actor Actor, orgID string, body []byte) (*model.Organization, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.OrgUpdate); err != nil {
		return nil, err
	}
	url, err := storeImage(ctx, body, "orgs/"+orgID+"/logo", map[string]string{"kind": "org_logo", "org_id": orgID, "entity_id": actor.ID})
	if err != nil {
		return nil, err
	}
	return setOrgLogoURL(actor, orgID, &url)
}

func RemoveOrgLogo(actor Actor, orgID string) (*model.Organization, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.OrgUpdate); err != nil {
		return nil, err
	}
	return setOrgLogoURL(actor, orgID, nil)
}

func setOrgLogoURL(actor Actor, orgID string, url *string) (*model.Organization, error) {
	err := database.DB.Model(&model.Organization{}).Where("id = ?", orgID).
		Updates(map[string]any{"logo_url": url, "updated_at": gorm.Expr("now()")}).Error
	if err != nil {
		return nil, fmt.Errorf("save organization logo: %w", err)
	}
	return GetOrg(actor, orgID)
}
