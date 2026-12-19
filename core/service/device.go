package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/apikey"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

var ErrDeviceTaken = errors.New("this vehicle already has a device with that name")

type DeviceInput struct {
	Name *string `json:"name"`
}

type KeyInput struct {
	ExpiresAt *time.Time `json:"expires_at"`
}

type DeviceView struct {
	model.Device
	DisabledAt *time.Time     `json:"disabled_at"`
	Keys       []model.APIKey `json:"keys"`
}

// IssuedKey carries the only copy of a new key's secret.
type IssuedKey struct {
	Key    model.APIKey `json:"key"`
	APIKey string       `json:"api_key"`
}

type CreatedDevice struct {
	Device *DeviceView `json:"device"`
	APIKey string      `json:"api_key"`
}

func ListDevices(actor Actor, orgID, vehicleID string) ([]DeviceView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	var devices []model.Device
	err := database.DB.Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Order("created_at").Find(&devices).Error
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	return deviceViews(database.DB, devices)
}

func CreateDevice(actor Actor, orgID, vehicleID string, in DeviceInput) (*CreatedDevice, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if in.Name == nil {
		return nil, invalid("name is required")
	}
	name, err := cleanName("name", *in.Name, 100)
	if err != nil {
		return nil, err
	}

	entityID := id.New(id.Entity)
	var raw string
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		entity := model.Entity{ID: entityID, Type: model.EntityTypeDevice, Email: entityID + "@devices.mapache.racing"}
		if err := tx.Create(&entity).Error; err != nil {
			return fmt.Errorf("create device entity: %w", err)
		}
		device := model.Device{
			EntityID: entityID, EntityType: model.EntityTypeDevice, OrgID: orgID, VehicleID: vehicleID, Name: name,
			CreatedBy: &actor.ID, UpdatedBy: &actor.ID,
		}
		if err := tx.Create(&device).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrDeviceTaken
			}
			return fmt.Errorf("create device: %w", err)
		}
		issued, err := insertKey(tx, entityID, actor, nil)
		if err != nil {
			return err
		}
		raw = issued.APIKey
		return nil
	})
	if err != nil {
		return nil, err
	}
	device, err := getDevice(database.DB, orgID, vehicleID, entityID)
	if err != nil {
		return nil, err
	}
	return &CreatedDevice{Device: device, APIKey: raw}, nil
}

func UpdateDevice(actor Actor, orgID, vehicleID, deviceID string, in DeviceInput) (*DeviceView, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, vehicleID, deviceID); err != nil {
		return nil, err
	}
	if in.Name != nil {
		name, err := cleanName("name", *in.Name, 100)
		if err != nil {
			return nil, err
		}
		err = database.DB.Model(&model.Device{}).Where("entity_id = ?", deviceID).
			Updates(map[string]any{"name": name, "updated_by": actor.ID, "updated_at": gorm.Expr("now()")}).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrDeviceTaken
		}
		if err != nil {
			return nil, fmt.Errorf("update device: %w", err)
		}
	}
	return getDevice(database.DB, orgID, vehicleID, deviceID)
}

// SetDeviceDisabled works on archived vehicles too, so a lost device can
// always be shut off.
func SetDeviceDisabled(actor Actor, orgID, vehicleID, deviceID string, disabled bool) (*DeviceView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, vehicleID, deviceID); err != nil {
		return nil, err
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var disabledAt any
		if disabled {
			disabledAt = gorm.Expr("COALESCE(disabled_at, now())")
		}
		if err := tx.Exec(`UPDATE auth.entities SET disabled_at = ? WHERE id = ?`, disabledAt, deviceID).Error; err != nil {
			return fmt.Errorf("update device entity: %w", err)
		}
		return tx.Exec(`UPDATE core.devices SET updated_by = ?, updated_at = now() WHERE entity_id = ?`, actor.ID, deviceID).Error
	})
	if err != nil {
		return nil, err
	}
	return getDevice(database.DB, orgID, vehicleID, deviceID)
}

func CreateDeviceKey(actor Actor, orgID, vehicleID, deviceID string, in KeyInput) (*IssuedKey, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, vehicleID, deviceID); err != nil {
		return nil, err
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return nil, invalid("expires_at must be in the future")
	}
	return insertKey(database.DB, deviceID, actor, in.ExpiresAt)
}

// RevokeDeviceKey works on archived vehicles too, and revoking twice is a no-op.
func RevokeDeviceKey(actor Actor, orgID, vehicleID, deviceID, keyID string) (*DeviceView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, vehicleID, deviceID); err != nil {
		return nil, err
	}
	var key model.APIKey
	err := database.DB.Where("id = ? AND entity_id = ?", keyID, deviceID).Take(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get api key: %w", err)
	}
	if err := database.DB.Exec(`UPDATE auth.api_keys SET revoked_at = now(), revoked_by = ? WHERE id = ? AND revoked_at IS NULL`,
		actor.ID, keyID).Error; err != nil {
		return nil, fmt.Errorf("revoke api key: %w", err)
	}
	return getDevice(database.DB, orgID, vehicleID, deviceID)
}

func requireActiveVehicle(actor Actor, orgID, vehicleID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.VehiclesManage); err != nil {
		return err
	}
	vehicle, err := getVehicle(database.DB, orgID, vehicleID)
	if err != nil {
		return err
	}
	if vehicle.ArchivedAt != nil {
		return ErrArchived
	}
	return nil
}

func insertKey(tx *gorm.DB, entityID string, actor Actor, expiresAt *time.Time) (*IssuedKey, error) {
	keyID, raw, hash, err := apikey.New()
	if err != nil {
		return nil, err
	}
	key := model.APIKey{
		ID: keyID, EntityID: entityID, EntityType: model.EntityTypeDevice, TokenHash: hash,
		ExpiresAt: expiresAt, CreatedBy: &actor.ID,
	}
	if err := tx.Create(&key).Error; err != nil {
		return nil, fmt.Errorf("create api key: %w", err)
	}
	if err := tx.Where("id = ?", keyID).Take(&key).Error; err != nil {
		return nil, fmt.Errorf("reload api key: %w", err)
	}
	return &IssuedKey{Key: key, APIKey: raw}, nil
}

func getDevice(db *gorm.DB, orgID, vehicleID, deviceID string) (*DeviceView, error) {
	var device model.Device
	err := db.Where("org_id = ? AND vehicle_id = ? AND entity_id = ?", orgID, vehicleID, deviceID).Take(&device).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get device: %w", err)
	}
	views, err := deviceViews(db, []model.Device{device})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func deviceViews(db *gorm.DB, devices []model.Device) ([]DeviceView, error) {
	views := make([]DeviceView, len(devices))
	if len(devices) == 0 {
		return views, nil
	}
	ids := make([]string, len(devices))
	for i, d := range devices {
		ids[i] = d.EntityID
	}
	var entities []model.Entity
	if err := db.Where("id IN ?", ids).Find(&entities).Error; err != nil {
		return nil, fmt.Errorf("load device entities: %w", err)
	}
	var keys []model.APIKey
	if err := db.Where("entity_id IN ?", ids).Order("created_at DESC").Find(&keys).Error; err != nil {
		return nil, fmt.Errorf("load device keys: %w", err)
	}
	disabledAt := map[string]*time.Time{}
	for _, e := range entities {
		disabledAt[e.ID] = e.DisabledAt
	}
	for i, d := range devices {
		views[i] = DeviceView{Device: d, DisabledAt: disabledAt[d.EntityID], Keys: []model.APIKey{}}
		for _, k := range keys {
			if k.EntityID == d.EntityID {
				views[i].Keys = append(views[i].Keys, k)
			}
		}
	}
	return views, nil
}
