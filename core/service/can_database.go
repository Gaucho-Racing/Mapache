package service

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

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
	ErrEffectiveTime = errors.New("this bus already switches CAN Database versions at that time")
	ErrBusTaken      = errors.New("this vehicle already has a bus with that number or name")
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
	Latest        *model.CANDatabaseVersion `json:"latest_version"`
	Versions      int                       `json:"version_count"`
	OpenProposals int                       `json:"open_proposal_count"`
	Vehicles      []string                  `json:"vehicle_ids"`
}

type CANDatabaseDetail struct {
	CANDatabaseSummary
	History []model.CANDatabaseVersion `json:"versions"`
	Rules   CANReviewRules             `json:"review_rules"`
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

// CANBus is a vehicle's bus with its CAN Database versions, newest first.
type CANBus struct {
	model.VehicleCANBus
	Assignments []CANAssignment `json:"assignments"`
}

type CANBusInput struct {
	Number *int    `json:"number"`
	Name   *string `json:"name"`
}

// versionColumns leaves out the stored file, which only downloads and
// parsing need.
const versionColumns = "id, org_id, database_id, number, note, filename, node_count, message_count, signal_count, warning_count, proposal_id, created_by, created_at"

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

func ListCANBuses(actor Actor, orgID, vehicleID string) ([]CANBus, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func CreateCANBus(actor Actor, orgID, vehicleID string, in CANBusInput) ([]CANBus, error) {
	if err := editableVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if in.Number == nil || *in.Number < 0 || *in.Number > 255 {
		return nil, invalid("number must be between 0 and 255")
	}
	name, err := busName(in.Name)
	if err != nil {
		return nil, err
	}
	bus := model.VehicleCANBus{ID: id.New(id.CANBus), OrgID: orgID, VehicleID: vehicleID, Number: *in.Number, Name: name, CreatedBy: &actor.ID}
	if err := database.DB.Create(&bus).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrBusTaken
		}
		return nil, fmt.Errorf("create can bus: %w", err)
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func RenameCANBus(actor Actor, orgID, vehicleID, busID string, in CANBusInput) ([]CANBus, error) {
	if err := editableVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if in.Number != nil {
		return nil, invalid("a bus's number cannot change; add a new bus instead")
	}
	name, err := busName(in.Name)
	if err != nil {
		return nil, err
	}
	res := database.DB.Model(&model.VehicleCANBus{}).Where("org_id = ? AND vehicle_id = ? AND id = ?", orgID, vehicleID, busID).
		Updates(map[string]any{"name": name, "updated_at": time.Now()})
	if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
		return nil, ErrBusTaken
	}
	if res.Error != nil {
		return nil, fmt.Errorf("rename can bus: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func DeleteCANBus(actor Actor, orgID, vehicleID, busID string) ([]CANBus, error) {
	if err := editableVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	res := database.DB.Where("org_id = ? AND vehicle_id = ? AND id = ?", orgID, vehicleID, busID).Delete(&model.VehicleCANBus{})
	if res.Error != nil {
		return nil, fmt.Errorf("delete can bus: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func AssignCANVersion(actor Actor, orgID, vehicleID, busID string, in CANAssignmentInput) ([]CANBus, error) {
	if err := editableVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	if _, err := getCANBus(database.DB, orgID, vehicleID, busID); err != nil {
		return nil, err
	}
	var version model.CANDatabaseVersion
	err := database.DB.Select(versionColumns).Where("org_id = ? AND id = ?", orgID, in.VersionID).Take(&version).Error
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
		ID: id.New(id.CANAssignment), OrgID: orgID, VehicleID: vehicleID, BusID: busID, VersionID: version.ID,
		EffectiveFrom: effective, CreatedBy: &actor.ID,
	}
	if err := database.DB.Create(&assignment).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrEffectiveTime
		}
		return nil, fmt.Errorf("assign can version: %w", err)
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func RemoveCANAssignment(actor Actor, orgID, vehicleID, busID, assignmentID string) ([]CANBus, error) {
	if err := editableVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	res := database.DB.Where("org_id = ? AND vehicle_id = ? AND bus_id = ? AND id = ?", orgID, vehicleID, busID, assignmentID).
		Delete(&model.VehicleCANDatabase{})
	if res.Error != nil {
		return nil, fmt.Errorf("remove can assignment: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return canBuses(database.DB, orgID, vehicleID)
}

func editableVehicle(actor Actor, orgID, vehicleID string) error {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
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

func busName(in *string) (string, error) {
	if in == nil {
		return "", invalid("name is required")
	}
	name := strings.TrimSpace(*in)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return "", invalid("name must be 1 to 50 characters")
	}
	return name, nil
}

func getCANBus(db *gorm.DB, orgID, vehicleID, busID string) (*model.VehicleCANBus, error) {
	var bus model.VehicleCANBus
	err := db.Where("org_id = ? AND vehicle_id = ? AND id = ?", orgID, vehicleID, busID).Take(&bus).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can bus: %w", err)
	}
	return &bus, nil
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
	var open int64
	if err := db.Model(&model.CANProposal{}).Where("database_id = ? AND status = ?", d.ID, model.ProposalOpen).Count(&open).Error; err != nil {
		return nil, fmt.Errorf("count open can proposals: %w", err)
	}
	summary.OpenProposals = int(open)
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
	rules, err := effectiveRules(db, orgID, &databaseID)
	if err != nil {
		return nil, err
	}
	detail.Rules = *rules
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

func canBuses(db *gorm.DB, orgID, vehicleID string) ([]CANBus, error) {
	var buses []model.VehicleCANBus
	if err := db.Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Order("number").Find(&buses).Error; err != nil {
		return nil, fmt.Errorf("list can buses: %w", err)
	}
	var rows []model.VehicleCANDatabase
	if err := db.Where("org_id = ? AND vehicle_id = ?", orgID, vehicleID).Order("effective_from DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list can assignments: %w", err)
	}
	out := make([]CANBus, len(buses))
	index := map[string]int{}
	for i, b := range buses {
		out[i] = CANBus{VehicleCANBus: b, Assignments: []CANAssignment{}}
		index[b.ID] = i
	}
	now := time.Now()
	seenCurrent := map[string]bool{}
	for _, row := range rows {
		state := "past"
		switch {
		case row.EffectiveFrom.After(now):
			state = "scheduled"
		case !seenCurrent[row.BusID]:
			state = "current"
			seenCurrent[row.BusID] = true
		}
		var v model.CANDatabaseVersion
		if err := db.Select(versionColumns).Where("id = ?", row.VersionID).Take(&v).Error; err != nil {
			return nil, fmt.Errorf("get assigned can version: %w", err)
		}
		d, err := getCANDatabase(db, orgID, v.DatabaseID)
		if err != nil {
			return nil, err
		}
		bus := &out[index[row.BusID]]
		bus.Assignments = append(bus.Assignments, CANAssignment{VehicleCANDatabase: row, State: state, Version: v, Database: *d})
	}
	return out, nil
}
