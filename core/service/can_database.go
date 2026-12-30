package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/dbc"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

const MaxDBCBytes = 10 << 20

var (
	ErrCANNameTaken  = errors.New("a CAN Database with that name already exists")
	ErrVersionInUse  = errors.New("a vehicle decodes with this version; remove it from every vehicle first")
	ErrDatabaseInUse = errors.New("a vehicle decodes with a version of this database; remove it from every vehicle first")
	ErrSameFile      = errors.New("this file is identical to the latest version")
	ErrEffectiveTime = errors.New("this vehicle already switches CAN Database versions at that time")
)

// DBCError carries every problem that stopped a DBC file from being stored,
// each with its line.
type DBCError struct {
	Message  string
	Problems []dbc.Diagnostic
}

func (e *DBCError) Error() string { return e.Message }

type CANDatabaseInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type CANDatabaseSummary struct {
	model.CANDatabase
	Latest   *model.CANDatabaseVersion `json:"latest_version"`
	Versions int                       `json:"version_count"`
	Vehicles []string                  `json:"vehicle_ids"`
}

type CANDatabaseDetail struct {
	CANDatabaseSummary
	History []model.CANDatabaseVersion `json:"versions"`
}

type CANVersionDetail struct {
	model.CANDatabaseVersion
	Database   model.CANDatabase `json:"database"`
	Definition *dbc.Database     `json:"definition"`
	Vehicles   []string          `json:"vehicle_ids"`
}

type CANVersionFile struct {
	Filename string `json:"filename"`
	Content  []byte `json:"content"`
}

// CANAssignment's State is current for the one in effect now, scheduled for
// those that start later and past for those a later one replaced.
type CANAssignment struct {
	model.VehicleCANDatabase
	State    string                   `json:"state"`
	Version  model.CANDatabaseVersion `json:"version"`
	Database model.CANDatabase        `json:"database"`
}

type CANAssignmentInput struct {
	VersionID     string     `json:"version_id"`
	EffectiveFrom *time.Time `json:"effective_from"`
}

// versionColumns leaves out the stored file, which only downloads and
// parsing need.
const versionColumns = "id, org_id, database_id, number, note, filename, node_count, message_count, signal_count, warning_count, created_by, created_at"

func ListCANDatabases(actor Actor, orgID string) ([]CANDatabaseSummary, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	var databases []model.CANDatabase
	if err := database.DB.Where("org_id = ?", orgID).Order("name").Find(&databases).Error; err != nil {
		return nil, fmt.Errorf("list can databases: %w", err)
	}
	out := make([]CANDatabaseSummary, 0, len(databases))
	for _, d := range databases {
		summary, err := summarize(database.DB, d)
		if err != nil {
			return nil, err
		}
		out = append(out, *summary)
	}
	return out, nil
}

func GetCANDatabase(actor Actor, orgID, databaseID string) (*CANDatabaseDetail, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return canDatabaseDetail(database.DB, orgID, databaseID)
}

func CreateCANDatabase(actor Actor, orgID string, in CANDatabaseInput) (*CANDatabaseDetail, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	if in.Name == nil {
		return nil, invalid("name is required")
	}
	name, err := cleanName("name", *in.Name, 100)
	if err != nil {
		return nil, err
	}
	description, err := cleanDescription(in.Description)
	if err != nil {
		return nil, err
	}
	d := model.CANDatabase{
		ID: id.New(id.CANDatabase), OrgID: orgID, Name: name, Description: description,
		CreatedBy: &actor.ID, UpdatedBy: &actor.ID,
	}
	if err := database.DB.Create(&d).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrCANNameTaken
		}
		return nil, fmt.Errorf("create can database: %w", err)
	}
	return canDatabaseDetail(database.DB, orgID, d.ID)
}

func UpdateCANDatabase(actor Actor, orgID, databaseID string, in CANDatabaseInput) (*CANDatabaseDetail, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	if _, err := getCANDatabase(database.DB, orgID, databaseID); err != nil {
		return nil, err
	}
	updates := map[string]any{"updated_by": actor.ID, "updated_at": time.Now()}
	if in.Name != nil {
		name, err := cleanName("name", *in.Name, 100)
		if err != nil {
			return nil, err
		}
		updates["name"] = name
	}
	if in.Description != nil {
		description, err := cleanDescription(in.Description)
		if err != nil {
			return nil, err
		}
		updates["description"] = description
	}
	err := database.DB.Model(&model.CANDatabase{}).Where("org_id = ? AND id = ?", orgID, databaseID).Updates(updates).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, ErrCANNameTaken
	}
	if err != nil {
		return nil, fmt.Errorf("update can database: %w", err)
	}
	return canDatabaseDetail(database.DB, orgID, databaseID)
}

func DeleteCANDatabase(actor Actor, orgID, databaseID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := getCANDatabase(tx, orgID, databaseID); err != nil {
			return err
		}
		var used int64
		err := tx.Raw(`
			SELECT count(*) FROM core.vehicle_can_databases a
			JOIN core.can_database_versions v ON v.id = a.version_id
			WHERE v.database_id = ?`, databaseID).Scan(&used).Error
		if err != nil {
			return fmt.Errorf("check can database use: %w", err)
		}
		if used > 0 {
			return ErrDatabaseInUse
		}
		if err := tx.Where("org_id = ? AND id = ?", orgID, databaseID).Delete(&model.CANDatabase{}).Error; err != nil {
			return fmt.Errorf("delete can database: %w", err)
		}
		return nil
	})
}

func CreateCANVersion(actor Actor, orgID, databaseID, filename, note string, source []byte) (*CANVersionDetail, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	filename = strings.TrimSpace(filepath.Base(strings.ReplaceAll(filename, `\`, "/")))
	if filename == "" || filename == "." || filename == "/" {
		filename = "database.dbc"
	}
	if len(filename) > 255 {
		return nil, invalid("filename must be at most 255 characters")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 500 {
		return nil, invalid("note must be at most 500 characters")
	}
	if len(source) == 0 {
		return nil, invalid("the file is empty")
	}

	parsed, err := dbc.Parse(source)
	if err != nil {
		return nil, dbcError(err)
	}
	signals := 0
	for _, m := range parsed.Messages {
		signals += len(m.Signals)
	}
	sum := sha256.Sum256(source)

	var versionID string
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var locked model.CANDatabase
		if err := tx.Raw(`SELECT * FROM core.can_databases WHERE org_id = ? AND id = ? FOR UPDATE`, orgID, databaseID).
			Scan(&locked).Error; err != nil {
			return fmt.Errorf("lock can database: %w", err)
		}
		if locked.ID == "" {
			return ErrNotFound
		}
		var latest model.CANDatabaseVersion
		err := tx.Select("number, sha256").Where("database_id = ?", databaseID).Order("number DESC").Limit(1).Find(&latest).Error
		if err != nil {
			return fmt.Errorf("latest can version: %w", err)
		}
		if latest.Number > 0 && bytes.Equal(latest.SHA256, sum[:]) {
			return ErrSameFile
		}
		version := model.CANDatabaseVersion{
			ID: id.New(id.CANVersion), OrgID: orgID, DatabaseID: databaseID, Number: latest.Number + 1,
			Note: note, Filename: filename, Source: source, SHA256: sum[:],
			NodeCount: len(parsed.Nodes), MessageCount: len(parsed.Messages), SignalCount: signals,
			WarningCount: len(parsed.Warnings), CreatedBy: &actor.ID,
		}
		if err := tx.Create(&version).Error; err != nil {
			return fmt.Errorf("create can version: %w", err)
		}
		versionID = version.ID
		return tx.Model(&model.CANDatabase{}).Where("id = ?", databaseID).
			Updates(map[string]any{"updated_by": actor.ID, "updated_at": time.Now()}).Error
	})
	if err != nil {
		return nil, err
	}
	return canVersionDetail(database.DB, orgID, databaseID, versionID)
}

func GetCANVersion(actor Actor, orgID, databaseID, versionID string) (*CANVersionDetail, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return canVersionDetail(database.DB, orgID, databaseID, versionID)
}

func GetCANVersionFile(actor Actor, orgID, databaseID, versionID string) (*CANVersionFile, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	var v model.CANDatabaseVersion
	err := database.DB.Select("filename, source").
		Where("org_id = ? AND database_id = ? AND id = ?", orgID, databaseID, versionID).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can version file: %w", err)
	}
	return &CANVersionFile{Filename: v.Filename, Content: v.Source}, nil
}

func DeleteCANVersion(actor Actor, orgID, databaseID, versionID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return err
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := getCANVersion(tx, orgID, databaseID, versionID); err != nil {
			return err
		}
		var used int64
		if err := tx.Model(&model.VehicleCANDatabase{}).Where("version_id = ?", versionID).Count(&used).Error; err != nil {
			return fmt.Errorf("check can version use: %w", err)
		}
		if used > 0 {
			return ErrVersionInUse
		}
		if err := tx.Where("id = ?", versionID).Delete(&model.CANDatabaseVersion{}).Error; err != nil {
			return fmt.Errorf("delete can version: %w", err)
		}
		return nil
	})
}

func ListCANAssignments(actor Actor, orgID, vehicleID string) ([]CANAssignment, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	return canAssignments(database.DB, orgID, vehicleID)
}

func AssignCANVersion(actor Actor, orgID, vehicleID string, in CANAssignmentInput) ([]CANAssignment, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	vehicle, err := getVehicle(database.DB, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	if vehicle.ArchivedAt != nil {
		return nil, ErrArchived
	}
	var version model.CANDatabaseVersion
	err = database.DB.Select(versionColumns).Where("org_id = ? AND id = ?", orgID, in.VersionID).Take(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, invalid("version_id must be a CAN Database version in this organization")
	}
	if err != nil {
		return nil, fmt.Errorf("get can version: %w", err)
	}
	effective := time.Now().UTC().Truncate(time.Microsecond)
	if in.EffectiveFrom != nil {
		effective = in.EffectiveFrom.UTC().Truncate(time.Microsecond)
	}
	assignment := model.VehicleCANDatabase{
		ID: id.New(id.CANAssignment), OrgID: orgID, VehicleID: vehicleID, VersionID: version.ID,
		EffectiveFrom: effective, CreatedBy: &actor.ID,
	}
	if err := database.DB.Create(&assignment).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrEffectiveTime
		}
		return nil, fmt.Errorf("assign can version: %w", err)
	}
	return canAssignments(database.DB, orgID, vehicleID)
}

func RemoveCANAssignment(actor Actor, orgID, vehicleID, assignmentID string) ([]CANAssignment, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	vehicle, err := getVehicle(database.DB, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	if vehicle.ArchivedAt != nil {
		return nil, ErrArchived
	}
	res := database.DB.Where("org_id = ? AND vehicle_id = ? AND id = ?", orgID, vehicleID, assignmentID).
		Delete(&model.VehicleCANDatabase{})
	if res.Error != nil {
		return nil, fmt.Errorf("remove can assignment: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return canAssignments(database.DB, orgID, vehicleID)
}

func dbcError(err error) error {
	var syntax *dbc.SyntaxError
	var invalidDB *dbc.ValidationError
	switch {
	case errors.As(err, &syntax):
		return &DBCError{
			Message:  "this is not a valid DBC file: " + syntax.Error(),
			Problems: []dbc.Diagnostic{{Line: syntax.Line, Message: syntax.Message}},
		}
	case errors.As(err, &invalidDB):
		return &DBCError{Message: "this DBC file cannot be used: " + invalidDB.Error(), Problems: invalidDB.Problems}
	}
	return err
}

func getCANDatabase(db *gorm.DB, orgID, databaseID string) (*model.CANDatabase, error) {
	var d model.CANDatabase
	err := db.Where("org_id = ? AND id = ?", orgID, databaseID).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can database: %w", err)
	}
	return &d, nil
}

func getCANVersion(db *gorm.DB, orgID, databaseID, versionID string) (*model.CANDatabaseVersion, error) {
	var v model.CANDatabaseVersion
	err := db.Where("org_id = ? AND database_id = ? AND id = ?", orgID, databaseID, versionID).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can version: %w", err)
	}
	return &v, nil
}

func summarize(db *gorm.DB, d model.CANDatabase) (*CANDatabaseSummary, error) {
	summary := &CANDatabaseSummary{CANDatabase: d, Vehicles: []string{}}
	var latest []model.CANDatabaseVersion
	if err := db.Select(versionColumns).Where("database_id = ?", d.ID).Order("number DESC").Limit(1).Find(&latest).Error; err != nil {
		return nil, fmt.Errorf("latest can version: %w", err)
	}
	if len(latest) > 0 {
		summary.Latest = &latest[0]
	}
	var count int64
	if err := db.Model(&model.CANDatabaseVersion{}).Where("database_id = ?", d.ID).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("count can versions: %w", err)
	}
	summary.Versions = int(count)
	err := db.Raw(`
		SELECT DISTINCT a.vehicle_id FROM core.vehicle_can_databases a
		JOIN core.can_database_versions v ON v.id = a.version_id
		WHERE v.database_id = ? ORDER BY a.vehicle_id`, d.ID).Scan(&summary.Vehicles).Error
	if err != nil {
		return nil, fmt.Errorf("can database vehicles: %w", err)
	}
	return summary, nil
}

func canDatabaseDetail(db *gorm.DB, orgID, databaseID string) (*CANDatabaseDetail, error) {
	d, err := getCANDatabase(db, orgID, databaseID)
	if err != nil {
		return nil, err
	}
	summary, err := summarize(db, *d)
	if err != nil {
		return nil, err
	}
	detail := &CANDatabaseDetail{CANDatabaseSummary: *summary, History: []model.CANDatabaseVersion{}}
	if err := db.Select(versionColumns).Where("database_id = ?", databaseID).Order("number DESC").Find(&detail.History).Error; err != nil {
		return nil, fmt.Errorf("list can versions: %w", err)
	}
	return detail, nil
}

func canVersionDetail(db *gorm.DB, orgID, databaseID, versionID string) (*CANVersionDetail, error) {
	d, err := getCANDatabase(db, orgID, databaseID)
	if err != nil {
		return nil, err
	}
	v, err := getCANVersion(db, orgID, databaseID, versionID)
	if err != nil {
		return nil, err
	}
	parsed, err := dbc.Parse(v.Source)
	if err != nil {
		return nil, fmt.Errorf("parse stored can version %s: %w", v.ID, err)
	}
	detail := &CANVersionDetail{CANDatabaseVersion: *v, Database: *d, Definition: parsed, Vehicles: []string{}}
	err = db.Model(&model.VehicleCANDatabase{}).Distinct("vehicle_id").Where("version_id = ?", versionID).
		Order("vehicle_id").Pluck("vehicle_id", &detail.Vehicles).Error
	if err != nil {
		return nil, fmt.Errorf("can version vehicles: %w", err)
	}
	return detail, nil
}

func canAssignments(db *gorm.DB, orgID, vehicleID string) ([]CANAssignment, error) {
	var rows []model.VehicleCANDatabase
	if err := db.Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Order("effective_from DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list can assignments: %w", err)
	}
	out := make([]CANAssignment, 0, len(rows))
	now := time.Now()
	seenCurrent := false
	for _, row := range rows {
		state := "past"
		switch {
		case row.EffectiveFrom.After(now):
			state = "scheduled"
		case !seenCurrent:
			state = "current"
			seenCurrent = true
		}
		var v model.CANDatabaseVersion
		if err := db.Select(versionColumns).Where("id = ?", row.VersionID).Take(&v).Error; err != nil {
			return nil, fmt.Errorf("get assigned can version: %w", err)
		}
		d, err := getCANDatabase(db, orgID, v.DatabaseID)
		if err != nil {
			return nil, err
		}
		out = append(out, CANAssignment{VehicleCANDatabase: row, State: state, Version: v, Database: *d})
	}
	return out, nil
}
