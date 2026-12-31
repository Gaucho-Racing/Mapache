package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/apikey"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
	"gorm.io/gorm"
)

var (
	ErrDeviceTaken      = errors.New("a device with that name already exists")
	ErrAlreadyConnected = errors.New("that device is already connected to this vehicle")
)

type DeviceInput struct {
	Kind       *model.DeviceKind `json:"kind"`
	Name       *string           `json:"name"`
	HardwareID *string           `json:"hardware_id"`
}

// DeviceExistsError reports that the organization already registered this
// hardware, so a client can adopt the device instead of creating another.
type DeviceExistsError struct {
	Device *DeviceView
}

func (e *DeviceExistsError) Error() string {
	if e.Device.DisabledAt != nil {
		return "that hardware is already registered in this organization but its device is disabled"
	}
	return "that hardware is already registered in this organization"
}

type DeviceView struct {
	model.Device
	DisabledAt  *time.Time   `json:"disabled_at"`
	Connections []Connection `json:"connections"`
}

// Connection is a device's link to one vehicle and the key it uploads with.
type Connection struct {
	DeviceID         string           `json:"device_id"`
	DeviceName       string           `json:"device_name"`
	DeviceKind       model.DeviceKind `json:"device_kind"`
	DeviceDisabledAt *time.Time       `json:"device_disabled_at"`
	VehicleID        string           `json:"vehicle_id"`
	APIKeyID         string           `json:"-" gorm:"column:api_key_id"`
	Key              model.APIKey     `json:"key" gorm:"-"`
	KafkaEnabledAt   *time.Time       `json:"kafka_enabled_at"`
	CreatedBy        *string          `json:"created_by"`
	CreatedAt        time.Time        `json:"created_at"`
}

// ConnectedKey carries the only copy of a new key's secret.
type ConnectedKey struct {
	Connection *Connection `json:"connection"`
	APIKey     string      `json:"api_key"`
}

func ListDevices(actor Actor, orgID string) ([]DeviceView, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	var devices []model.Device
	if err := database.DB.Where("org_id = ?", orgID).Order("created_at").Find(&devices).Error; err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	return deviceViews(database.DB, orgID, devices)
}

func CreateDevice(actor Actor, orgID string, in DeviceInput) (*DeviceView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return nil, err
	}
	if in.Name == nil || in.Kind == nil {
		return nil, invalid("kind and name are required")
	}
	var hardwareID *string
	switch *in.Kind {
	case model.DeviceKindCustom:
		if in.HardwareID != nil {
			return nil, invalid("hardware_id is only for mobile and wingest devices")
		}
	case model.DeviceKindMobile, model.DeviceKindWingest:
		if in.HardwareID == nil {
			return nil, invalid("hardware_id is required for %s devices", *in.Kind)
		}
		cleaned, err := cleanName("hardware_id", *in.HardwareID, 200)
		if err != nil {
			return nil, err
		}
		hardwareID = &cleaned
	case model.DeviceKindTCM:
		return nil, invalid("tcm devices cannot be added yet")
	default:
		return nil, invalid("kind must be mobile, tcm, wingest or custom")
	}
	name, err := cleanName("name", *in.Name, 100)
	if err != nil {
		return nil, err
	}
	if hardwareID != nil {
		if err := checkHardwareFree(orgID, *hardwareID); err != nil {
			return nil, err
		}
	}
	entityID := id.New(id.Entity)
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		entity := model.Entity{ID: entityID, Type: model.EntityTypeDevice, Email: entityID + "@" + config.DeviceEmailDomain}
		if err := tx.Create(&entity).Error; err != nil {
			return fmt.Errorf("create device entity: %w", err)
		}
		device := model.Device{
			EntityID: entityID, EntityType: model.EntityTypeDevice, OrgID: orgID, Kind: *in.Kind, Name: name, HardwareID: hardwareID,
			CreatedBy: &actor.ID, UpdatedBy: &actor.ID,
		}
		if err := tx.Create(&device).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrDeviceTaken
			}
			return fmt.Errorf("create device: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrDeviceTaken) && hardwareID != nil {
		// A concurrent registration of the same machine loses the race on the
		// hardware index, not the name.
		if existsErr := checkHardwareFree(orgID, *hardwareID); existsErr != nil {
			return nil, existsErr
		}
	}
	if err != nil {
		return nil, err
	}
	return getDevice(database.DB, orgID, entityID)
}

func checkHardwareFree(orgID, hardwareID string) error {
	var existing model.Device
	err := database.DB.Where("org_id = ? AND hardware_id = ?", orgID, hardwareID).Take(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up hardware id: %w", err)
	}
	view, err := getDevice(database.DB, orgID, existing.EntityID)
	if err != nil {
		return err
	}
	return &DeviceExistsError{Device: view}
}

func UpdateDevice(actor Actor, orgID, deviceID string, in DeviceInput) (*DeviceView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, deviceID); err != nil {
		return nil, err
	}
	if in.HardwareID != nil {
		return nil, invalid("hardware_id cannot be changed")
	}
	if in.Name != nil {
		name, err := cleanName("name", *in.Name, 100)
		if err != nil {
			return nil, err
		}
		err = database.DB.Model(&model.Device{}).Where("org_id = ? AND entity_id = ?", orgID, deviceID).
			Updates(map[string]any{"name": name, "updated_by": actor.ID, "updated_at": gorm.Expr("now()")}).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrDeviceTaken
		}
		if err != nil {
			return nil, fmt.Errorf("update device: %w", err)
		}
	}
	return getDevice(database.DB, orgID, deviceID)
}

func SetDeviceDisabled(actor Actor, orgID, deviceID string, disabled bool) (*DeviceView, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, deviceID); err != nil {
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
	return getDevice(database.DB, orgID, deviceID)
}

func ListVehicleDevices(actor Actor, orgID, vehicleID string) ([]Connection, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	return connections(database.DB, `dv.org_id = ? AND dv.vehicle_id = ?`, orgID, vehicleID)
}

func ConnectDevice(actor Actor, orgID, vehicleID, deviceID string) (*ConnectedKey, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if _, err := getDevice(database.DB, orgID, deviceID); err != nil {
		return nil, err
	}
	keyID, raw, hash, err := apikey.New()
	if err != nil {
		return nil, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := insertKey(tx, keyID, hash, deviceID, actor); err != nil {
			return err
		}
		link := model.DeviceVehicle{OrgID: orgID, DeviceID: deviceID, VehicleID: vehicleID, APIKeyID: keyID, CreatedBy: &actor.ID}
		if err := tx.Create(&link).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrAlreadyConnected
			}
			return fmt.Errorf("connect device: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	conn, err := getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	return &ConnectedKey{Connection: conn, APIKey: raw}, nil
}

// RotateDeviceKey revokes the connection's key and issues a new one. With
// Kafka on, the new key's topics are created first, so a failure leaves the
// old key in place, and the old key's topics are deleted afterwards.
func RotateDeviceKey(actor Actor, orgID, vehicleID, deviceID string) (*ConnectedKey, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	conn, err := getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	keyID, raw, hash, err := apikey.New()
	if err != nil {
		return nil, err
	}
	kafka := conn.KafkaEnabledAt != nil
	if kafka {
		if err := provisionKafka(keyID); err != nil {
			return nil, err
		}
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := revokeKey(tx, conn.APIKeyID, actor); err != nil {
			return err
		}
		if err := insertKey(tx, keyID, hash, deviceID, actor); err != nil {
			return err
		}
		return tx.Model(&model.DeviceVehicle{}).Where("device_id = ? AND vehicle_id = ?", deviceID, vehicleID).
			Update("api_key_id", keyID).Error
	})
	if err != nil {
		if kafka {
			releaseKafka(keyID)
		}
		return nil, err
	}
	if kafka {
		releaseKafka(conn.APIKeyID)
	}
	conn, err = getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	return &ConnectedKey{Connection: conn, APIKey: raw}, nil
}

// DisconnectDevice works on archived vehicles too, so a lost device can
// always be cut off.
func DisconnectDevice(actor Actor, orgID, vehicleID, deviceID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return err
	}
	conn, err := getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := revokeKey(tx, conn.APIKeyID, actor); err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM core.device_vehicles WHERE device_id = ? AND vehicle_id = ?`, deviceID, vehicleID).Error; err != nil {
			return fmt.Errorf("disconnect device: %w", err)
		}
		return nil
	})
	if err == nil && conn.KafkaEnabledAt != nil {
		releaseKafka(conn.APIKeyID)
	}
	return err
}

// DisconnectAllDevices disconnects every device from a vehicle at once,
// revoking each connection's key, and returns how many it disconnected.
func DisconnectAllDevices(actor Actor, orgID, vehicleID string) (int, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return 0, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return 0, err
	}
	conns, err := connections(database.DB, `dv.org_id = ? AND dv.vehicle_id = ?`, orgID, vehicleID)
	if err != nil {
		return 0, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		for _, conn := range conns {
			if err := revokeKey(tx, conn.APIKeyID, actor); err != nil {
				return err
			}
		}
		if err := tx.Exec(`DELETE FROM core.device_vehicles WHERE org_id = ? AND vehicle_id = ?`, orgID, vehicleID).Error; err != nil {
			return fmt.Errorf("disconnect devices: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, conn := range conns {
		if conn.KafkaEnabledAt != nil {
			releaseKafka(conn.APIKeyID)
		}
	}
	return len(conns), nil
}

func requireActiveVehicle(actor Actor, orgID, vehicleID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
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

func insertKey(tx *gorm.DB, keyID string, hash []byte, deviceID string, actor Actor) error {
	key := model.APIKey{ID: keyID, EntityID: deviceID, EntityType: model.EntityTypeDevice, TokenHash: hash, CreatedBy: &actor.ID}
	if err := tx.Create(&key).Error; err != nil {
		return fmt.Errorf("create api key: %w", err)
	}
	return nil
}

func revokeKey(tx *gorm.DB, keyID string, actor Actor) error {
	err := tx.Exec(`UPDATE auth.api_keys SET revoked_at = now(), revoked_by = ? WHERE id = ? AND revoked_at IS NULL`, actor.ID, keyID).Error
	if err != nil {
		return fmt.Errorf("revoke api key %s: %w", keyID, err)
	}
	return nil
}

func getDevice(db *gorm.DB, orgID, deviceID string) (*DeviceView, error) {
	var device model.Device
	err := db.Where("org_id = ? AND entity_id = ?", orgID, deviceID).Take(&device).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get device: %w", err)
	}
	views, err := deviceViews(db, orgID, []model.Device{device})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func getConnection(db *gorm.DB, orgID, vehicleID, deviceID string) (*Connection, error) {
	conns, err := connections(db, `dv.org_id = ? AND dv.vehicle_id = ? AND dv.device_id = ?`, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	if len(conns) == 0 {
		return nil, ErrNotFound
	}
	return &conns[0], nil
}

func deviceViews(db *gorm.DB, orgID string, devices []model.Device) ([]DeviceView, error) {
	views := make([]DeviceView, len(devices))
	if len(devices) == 0 {
		return views, nil
	}
	ids := make([]string, len(devices))
	for i, d := range devices {
		ids[i] = d.EntityID
	}
	conns, err := connections(db, `dv.org_id = ? AND dv.device_id IN ?`, orgID, ids)
	if err != nil {
		return nil, err
	}
	var entities []model.Entity
	if err := db.Where("id IN ?", ids).Find(&entities).Error; err != nil {
		return nil, fmt.Errorf("load device entities: %w", err)
	}
	disabledAt := map[string]*time.Time{}
	for _, e := range entities {
		disabledAt[e.ID] = e.DisabledAt
	}
	for i, d := range devices {
		views[i] = DeviceView{Device: d, DisabledAt: disabledAt[d.EntityID], Connections: []Connection{}}
		for _, c := range conns {
			if c.DeviceID == d.EntityID {
				views[i].Connections = append(views[i].Connections, c)
			}
		}
	}
	return views, nil
}

func connections(db *gorm.DB, where string, args ...any) ([]Connection, error) {
	conns := []Connection{}
	err := db.Raw(`
		SELECT dv.device_id, d.name AS device_name, d.kind AS device_kind, e.disabled_at AS device_disabled_at, dv.vehicle_id,
			dv.api_key_id, dv.kafka_enabled_at, dv.created_by, dv.created_at
		FROM core.device_vehicles dv
		JOIN core.devices d ON d.entity_id = dv.device_id
		JOIN auth.entities e ON e.id = dv.device_id
		WHERE `+where+`
		ORDER BY dv.created_at`, args...).Scan(&conns).Error
	if err != nil {
		return nil, fmt.Errorf("list device connections: %w", err)
	}
	if len(conns) == 0 {
		return conns, nil
	}
	keyIDs := make([]string, len(conns))
	for i, c := range conns {
		keyIDs[i] = c.APIKeyID
	}
	var keys []model.APIKey
	if err := db.Where("id IN ?", keyIDs).Find(&keys).Error; err != nil {
		return nil, fmt.Errorf("load connection keys: %w", err)
	}
	for i := range conns {
		for _, k := range keys {
			if k.ID == conns[i].APIKeyID {
				conns[i].Key = k
			}
		}
	}
	return conns, nil
}

type KeyConnection struct {
	KeyID             string     `json:"key_id"`
	OrgID             string     `json:"org_id"`
	VehicleID         string     `json:"vehicle_id"`
	DeviceID          string     `json:"device_id"`
	DeviceKind        string     `json:"device_kind"`
	DeviceDisabledAt  *time.Time `json:"device_disabled_at"`
	VehicleArchivedAt *time.Time `json:"vehicle_archived_at"`
	KeyRevokedAt      *time.Time `json:"key_revoked_at"`
	KeyExpiresAt      *time.Time `json:"key_expires_at"`
	// Limits are the organization's effective rate limits, so ingest gets
	// them in the same lookup it already caches.
	Limits map[string]ratelimit.Value `json:"limits" gorm:"-"`
}

// GetKeyConnection resolves an upload key to the one vehicle it writes for.
// It trusts the caller to have authenticated the key already.
func GetKeyConnection(keyID string) (*KeyConnection, error) {
	var rows []KeyConnection
	err := database.DB.Raw(`
		SELECT dv.api_key_id AS key_id, dv.org_id, dv.vehicle_id, dv.device_id, d.kind AS device_kind,
			e.disabled_at AS device_disabled_at, v.archived_at AS vehicle_archived_at,
			k.revoked_at AS key_revoked_at, k.expires_at AS key_expires_at
		FROM core.device_vehicles dv
		JOIN auth.api_keys k ON k.id = dv.api_key_id
		JOIN core.devices d ON d.entity_id = dv.device_id
		JOIN auth.entities e ON e.id = dv.device_id
		JOIN core.vehicles v ON v.id = dv.vehicle_id
		WHERE dv.api_key_id = ?`, keyID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("look up connection for key %s: %w", keyID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	conn := &rows[0]
	if conn.Limits, err = EffectiveRateLimits(conn.OrgID); err != nil {
		return nil, err
	}
	return conn, nil
}

func EffectiveRateLimits(orgID string) (map[string]ratelimit.Value, error) {
	var rows []model.OrgRateLimit
	if err := database.DB.Where("org_id = ?", orgID).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load rate limits of %s: %w", orgID, err)
	}
	overrides := make(map[string]ratelimit.Value, len(rows))
	for _, r := range rows {
		v := ratelimit.Value{Burst: r.Burst}
		if r.PerMinute != nil {
			v.PerMinute = *r.PerMinute
		}
		overrides[r.LimitKey] = v
	}
	return ratelimit.Effective(overrides), nil
}
