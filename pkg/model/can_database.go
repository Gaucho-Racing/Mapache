package model

import "time"

// CANDatabase groups the versions of one DBC file. It belongs to an
// organization so several vehicles can decode with it.
type CANDatabase struct {
	ID          string    `json:"id" gorm:"primaryKey"`
	OrgID       string    `json:"org_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedBy   *string   `json:"created_by"`
	UpdatedBy   *string   `json:"updated_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (CANDatabase) TableName() string { return "core.can_databases" }

// CANDatabaseVersion is one uploaded DBC file, never changed once stored.
type CANDatabaseVersion struct {
	ID           string    `json:"id" gorm:"primaryKey"`
	OrgID        string    `json:"org_id"`
	DatabaseID   string    `json:"database_id"`
	Number       int       `json:"number"`
	Note         string    `json:"note"`
	Filename     string    `json:"filename"`
	Source       []byte    `json:"-"`
	SHA256       []byte    `json:"-" gorm:"column:sha256"`
	NodeCount    int       `json:"node_count"`
	MessageCount int       `json:"message_count"`
	SignalCount  int       `json:"signal_count"`
	WarningCount int       `json:"warning_count"`
	ProposalID   *string   `json:"proposal_id"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

func (CANDatabaseVersion) TableName() string { return "core.can_database_versions" }

// VehicleCANBus is one CAN network on a vehicle. Frames name it by Number.
type VehicleCANBus struct {
	ID        string    `json:"id" gorm:"primaryKey"`
	OrgID     string    `json:"org_id"`
	VehicleID string    `json:"vehicle_id"`
	Number    int       `json:"number"`
	Name      string    `json:"name"`
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (VehicleCANBus) TableName() string { return "core.vehicle_can_buses" }

// VehicleCANDatabase says which version a vehicle's bus decodes with from
// EffectiveFrom until the next assignment's EffectiveFrom on that bus.
type VehicleCANDatabase struct {
	ID            string    `json:"id" gorm:"primaryKey"`
	OrgID         string    `json:"org_id"`
	VehicleID     string    `json:"vehicle_id"`
	BusID         string    `json:"bus_id"`
	VersionID     string    `json:"version_id"`
	EffectiveFrom time.Time `json:"effective_from"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

func (VehicleCANDatabase) TableName() string { return "core.vehicle_can_databases" }

// CANReviewRules decide when a proposal may be merged. The row without a
// DatabaseID is the organization's default; one with it overrides that
// default for one database.
type CANReviewRules struct {
	OrgID                 string    `json:"-" gorm:"primaryKey"`
	DatabaseID            *string   `json:"-" gorm:"primaryKey"`
	RequiredApprovals     int       `json:"required_approvals"`
	DismissStaleApprovals bool      `json:"dismiss_stale_approvals"`
	RequireUpToDate       bool      `json:"require_up_to_date"`
	UpdatedBy             *string   `json:"updated_by"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func (CANReviewRules) TableName() string { return "core.can_review_rules" }

const (
	ProposalOpen   = "open"
	ProposalMerged = "merged"
	ProposalClosed = "closed"
)

// CANProposal asks for a new version of a database. Merging it turns its
// latest revision into that version.
type CANProposal struct {
	ID          string     `json:"id" gorm:"primaryKey"`
	OrgID       string     `json:"org_id"`
	DatabaseID  string     `json:"database_id"`
	Number      int        `json:"number"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	VersionID   *string    `json:"version_id"`
	CreatedBy   *string    `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	MergedBy    *string    `json:"merged_by"`
	MergedAt    *time.Time `json:"merged_at"`
	ClosedBy    *string    `json:"closed_by"`
	ClosedAt    *time.Time `json:"closed_at"`
}

func (CANProposal) TableName() string { return "core.can_proposals" }

// CANProposalRevision is one file uploaded to a proposal, based on the version
// that was latest at the time.
type CANProposalRevision struct {
	ID            string    `json:"id" gorm:"primaryKey"`
	OrgID         string    `json:"org_id"`
	ProposalID    string    `json:"proposal_id"`
	Number        int       `json:"number"`
	BaseVersionID *string   `json:"base_version_id"`
	Filename      string    `json:"filename"`
	Source        []byte    `json:"-"`
	SHA256        []byte    `json:"-" gorm:"column:sha256"`
	NodeCount     int       `json:"node_count"`
	MessageCount  int       `json:"message_count"`
	SignalCount   int       `json:"signal_count"`
	WarningCount  int       `json:"warning_count"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

func (CANProposalRevision) TableName() string { return "core.can_proposal_revisions" }

const (
	ReviewApproved         = "approved"
	ReviewChangesRequested = "changes_requested"
	ReviewCommented        = "commented"
)

type CANProposalReview struct {
	ID         string    `json:"id" gorm:"primaryKey"`
	OrgID      string    `json:"org_id"`
	ProposalID string    `json:"proposal_id"`
	RevisionID string    `json:"revision_id"`
	ReviewerID string    `json:"reviewer_id"`
	State      string    `json:"state"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

func (CANProposalReview) TableName() string { return "core.can_proposal_reviews" }
