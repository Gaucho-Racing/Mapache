package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

type CANDatabase struct {
	ID            string
	OrgID         string
	OrgName       string
	Name          string
	Description   string
	LatestID      *string
	LatestNumber  *int
	Versions      int64
	OpenProposals int64
	Vehicles      int64
	CreatedBy     *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type CANDatabaseFilter struct {
	Query string
	OrgID string
}

const canDatabaseSelect = `
	SELECT d.id, d.org_id, o.name AS org_name, d.name, d.description, d.created_by, d.created_at, d.updated_at,
		latest.id AS latest_id, latest.number AS latest_number,
		(SELECT count(*) FROM core.can_database_versions v WHERE v.database_id = d.id) AS versions,
		(SELECT count(*) FROM core.can_proposals p WHERE p.database_id = d.id AND p.status = 'open') AS open_proposals,
		(SELECT count(DISTINCT a.vehicle_id) FROM core.vehicle_can_databases a
			JOIN core.can_database_versions v ON v.id = a.version_id WHERE v.database_id = d.id) AS vehicles
	FROM core.can_databases d
	JOIN core.organizations o ON o.id = d.org_id
	LEFT JOIN LATERAL (
		SELECT v.id, v.number FROM core.can_database_versions v WHERE v.database_id = d.id ORDER BY v.number DESC LIMIT 1
	) latest ON true`

func ListCANDatabases(ctx context.Context, f CANDatabaseFilter, page int) ([]CANDatabase, bool, error) {
	var rows []CANDatabase
	err := database.DB.WithContext(ctx).Raw(canDatabaseSelect+`
		WHERE (@org = '' OR d.org_id = @org)
			AND (@q = '' OR d.id ILIKE '%' || @q || '%' OR d.name ILIKE '%' || @q || '%' OR o.name ILIKE '%' || @q || '%')
		ORDER BY d.updated_at DESC
		LIMIT @limit OFFSET @offset`,
		sql.Named("q", f.Query), sql.Named("org", f.OrgID),
		sql.Named("limit", PageSize+1), sql.Named("offset", offset(page))).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list can databases: %w", err)
	}
	rows, more := trimPage(rows)
	return rows, more, nil
}

func ListOrgCANDatabases(ctx context.Context, orgID string) ([]CANDatabase, error) {
	var rows []CANDatabase
	err := database.DB.WithContext(ctx).Raw(canDatabaseSelect+` WHERE d.org_id = ? ORDER BY d.name`, orgID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list can databases of %s: %w", orgID, err)
	}
	return rows, nil
}

func GetCANDatabase(ctx context.Context, databaseID string) (*CANDatabase, error) {
	var rows []CANDatabase
	err := database.DB.WithContext(ctx).Raw(canDatabaseSelect+` WHERE d.id = ?`, databaseID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("get can database %s: %w", databaseID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

type CANVersion struct {
	ID          string
	Number      int
	Filename    string
	Note        string
	SizeBytes   int64
	Nodes       int64
	Messages    int64
	Signals     int64
	Warnings    int64
	ProposalID  *string
	ProposalNum *int
	Vehicles    int64
	CreatedBy   *string
	CreatedAt   time.Time
}

func ListCANVersions(ctx context.Context, databaseID string) ([]CANVersion, error) {
	var rows []CANVersion
	err := database.DB.WithContext(ctx).Raw(`
		SELECT v.id, v.number, v.filename, v.note, octet_length(v.source) AS size_bytes,
			v.node_count AS nodes, v.message_count AS messages, v.signal_count AS signals, v.warning_count AS warnings,
			v.proposal_id, p.number AS proposal_num, v.created_by, v.created_at,
			(SELECT count(DISTINCT a.vehicle_id) FROM core.vehicle_can_databases a WHERE a.version_id = v.id) AS vehicles
		FROM core.can_database_versions v
		LEFT JOIN core.can_proposals p ON p.id = v.proposal_id
		WHERE v.database_id = ?
		ORDER BY v.number DESC`, databaseID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list versions of %s: %w", databaseID, err)
	}
	return rows, nil
}

type CANProposal struct {
	ID        string
	Number    int
	Title     string
	Status    string
	Revisions int64
	Reviews   int64
	CreatedBy *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func ListCANProposals(ctx context.Context, databaseID string) ([]CANProposal, error) {
	var rows []CANProposal
	err := database.DB.WithContext(ctx).Raw(`
		SELECT p.id, p.number, p.title, p.status, p.created_by, p.created_at, p.updated_at,
			(SELECT count(*) FROM core.can_proposal_revisions r WHERE r.proposal_id = p.id) AS revisions,
			(SELECT count(*) FROM core.can_proposal_reviews r WHERE r.proposal_id = p.id) AS reviews
		FROM core.can_proposals p
		WHERE p.database_id = ?
		ORDER BY p.status <> 'open', p.number DESC`, databaseID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list proposals of %s: %w", databaseID, err)
	}
	return rows, nil
}

type CANReviewRules struct {
	Source                string
	RequiredApprovals     int
	DismissStaleApprovals bool
	RequireUpToDate       bool
	UpdatedBy             *string
	UpdatedAt             *time.Time
}

// GetCANReviewRules returns the rules a database's proposals follow: its own
// override, else its organization's default, else core's built-in default.
func GetCANReviewRules(ctx context.Context, orgID, databaseID string) (*CANReviewRules, error) {
	var rows []CANReviewRules
	err := database.DB.WithContext(ctx).Raw(`
		SELECT CASE WHEN database_id IS NULL THEN 'organization' ELSE 'database' END AS source,
			required_approvals, dismiss_stale_approvals, require_up_to_date, updated_by, updated_at
		FROM core.can_review_rules
		WHERE org_id = ? AND (database_id = ? OR database_id IS NULL)
		ORDER BY database_id IS NULL
		LIMIT 1`, orgID, databaseID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("get review rules of %s: %w", databaseID, err)
	}
	if len(rows) == 0 {
		return &CANReviewRules{Source: "default", RequiredApprovals: 1, DismissStaleApprovals: true, RequireUpToDate: true}, nil
	}
	return &rows[0], nil
}

type CANBus struct {
	ID             string
	Number         int
	Name           string
	CurrentDB      *string
	CurrentDBName  *string
	CurrentVersion *int
	CurrentFrom    *time.Time
	Assignments    int64
	CreatedAt      time.Time
}

func ListVehicleCANBuses(ctx context.Context, vehicleID string) ([]CANBus, error) {
	var rows []CANBus
	err := database.DB.WithContext(ctx).Raw(`
		SELECT b.id, b.number, b.name, b.created_at,
			cur.database_id AS current_db, cur.database_name AS current_db_name, cur.number AS current_version,
			cur.effective_from AS current_from,
			(SELECT count(*) FROM core.vehicle_can_databases a WHERE a.bus_id = b.id) AS assignments
		FROM core.vehicle_can_buses b
		LEFT JOIN LATERAL (
			SELECT d.id AS database_id, d.name AS database_name, v.number, a.effective_from
			FROM core.vehicle_can_databases a
			JOIN core.can_database_versions v ON v.id = a.version_id
			JOIN core.can_databases d ON d.id = v.database_id
			WHERE a.bus_id = b.id AND a.effective_from <= now()
			ORDER BY a.effective_from DESC LIMIT 1
		) cur ON true
		WHERE b.vehicle_id = ?
		ORDER BY b.number`, vehicleID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list can buses of %s: %w", vehicleID, err)
	}
	return rows, nil
}

type CANAssignment struct {
	ID            string
	BusNumber     int
	BusName       string
	DatabaseID    string
	DatabaseName  string
	VersionNumber int
	EffectiveFrom time.Time
	CreatedBy     *string
	CreatedAt     time.Time
}

func ListVehicleCANAssignments(ctx context.Context, vehicleID string) ([]CANAssignment, error) {
	var rows []CANAssignment
	err := database.DB.WithContext(ctx).Raw(`
		SELECT a.id, b.number AS bus_number, b.name AS bus_name, d.id AS database_id, d.name AS database_name,
			v.number AS version_number, a.effective_from, a.created_by, a.created_at
		FROM core.vehicle_can_databases a
		JOIN core.vehicle_can_buses b ON b.id = a.bus_id
		JOIN core.can_database_versions v ON v.id = a.version_id
		JOIN core.can_databases d ON d.id = v.database_id
		WHERE a.vehicle_id = ?
		ORDER BY b.number, a.effective_from DESC`, vehicleID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list can assignments of %s: %w", vehicleID, err)
	}
	return rows, nil
}

type FrameSummary struct {
	Frames  int64
	IDs     int64
	Buses   int64
	FirstAt *time.Time
	LastAt  *time.Time
}

// GetFrameSummary reads straight from can_frame, so it counts replaced
// frames until merges collapse them.
func GetFrameSummary(ctx context.Context, orgID, vehicleID string) (*FrameSummary, error) {
	db, err := clickHouse()
	if err != nil {
		return nil, err
	}
	var s FrameSummary
	var first, last time.Time
	err = db.QueryRowContext(ctx, `
		SELECT toInt64(count()), toInt64(uniqExact(bus, extended, can_id)), toInt64(uniqExact(bus)), min(ts), max(ts)
		FROM can_frame WHERE org_id = ? AND vehicle_id = ?`, orgID, vehicleID).
		Scan(&s.Frames, &s.IDs, &s.Buses, &first, &last)
	if err != nil {
		return nil, fmt.Errorf("summarize can frames of %s: %w", vehicleID, err)
	}
	if s.Frames > 0 {
		s.FirstAt, s.LastAt = &first, &last
	}
	return &s, nil
}

func CountCANFrames(ctx context.Context) (int64, error) {
	db, err := clickHouse()
	if err != nil {
		return 0, err
	}
	var n int64
	if err := db.QueryRowContext(ctx, `SELECT toInt64(count()) FROM can_frame`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count can frames: %w", err)
	}
	return n, nil
}
