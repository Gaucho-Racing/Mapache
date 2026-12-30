package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/dbc"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"gorm.io/gorm"
)

const (
	MaxRequiredApprovals = 10
	maxProposalTitle     = 200
	maxProposalText      = 5000
	maxVersionNote       = 500
)

var (
	ErrSameFile          = errors.New("this file is identical to the latest version")
	ErrSameRevision      = errors.New("this file is identical to the proposal's current file")
	ErrProposalNotOpen   = errors.New("this proposal is no longer open")
	ErrProposalNotClosed = errors.New("only closed proposals can be reopened")
	ErrOwnProposal       = errors.New("you cannot approve or request changes on your own proposal")
	ErrDBCTooLarge       = errors.New("DBC files must be at most 10 MB")
)

// ReviewBlockedError lists why a proposal cannot be merged without bypassing
// its review rules.
type ReviewBlockedError struct {
	Blockers []string
}

func (e *ReviewBlockedError) Error() string {
	return "this proposal has not met its review rules: " + strings.Join(e.Blockers, "; ")
}

const (
	RulesDefault      = "default"
	RulesOrganization = "organization"
	RulesDatabase     = "database"
)

// CANReviewRules are the rules in effect, with Source saying where they come
// from: the built-in default, the organization or the database itself.
type CANReviewRules struct {
	RequiredApprovals     int        `json:"required_approvals"`
	DismissStaleApprovals bool       `json:"dismiss_stale_approvals"`
	RequireUpToDate       bool       `json:"require_up_to_date"`
	Source                string     `json:"source"`
	UpdatedBy             *string    `json:"updated_by"`
	UpdatedAt             *time.Time `json:"updated_at"`
}

var defaultRules = CANReviewRules{RequiredApprovals: 1, DismissStaleApprovals: true, RequireUpToDate: true, Source: RulesDefault}

type CANReviewRulesInput struct {
	RequiredApprovals     *int  `json:"required_approvals"`
	DismissStaleApprovals *bool `json:"dismiss_stale_approvals"`
	RequireUpToDate       *bool `json:"require_up_to_date"`
}

type CANProposalInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Filename    string `json:"filename"`
	Content     []byte `json:"content"`
}

type CANProposalUpdate struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

type CANRevisionInput struct {
	Filename string `json:"filename"`
	Content  []byte `json:"content"`
}

type CANReviewInput struct {
	State string `json:"state"`
	Body  string `json:"body"`
}

type CANMergeInput struct {
	Bypass bool `json:"bypass"`
}

// CANProposalChecks says whether a proposal meets its rules. Mergeable is
// false while any blocker remains, and always for proposals that are not open.
type CANProposalChecks struct {
	RequiredApprovals  int      `json:"required_approvals"`
	ApprovedBy         []string `json:"approved_by"`
	ChangesRequestedBy []string `json:"changes_requested_by"`
	Outdated           bool     `json:"outdated"`
	Blockers           []string `json:"blockers"`
	Mergeable          bool     `json:"mergeable"`
}

type CANProposalSummary struct {
	model.CANProposal
	RevisionCount int                       `json:"revision_count"`
	Current       model.CANProposalRevision `json:"current_revision"`
	Checks        CANProposalChecks         `json:"checks"`
}

type CANProposalDetail struct {
	CANProposalSummary
	Database  model.CANDatabase           `json:"database"`
	Rules     CANReviewRules              `json:"review_rules"`
	Revisions []model.CANProposalRevision `json:"revisions"`
	Reviews   []model.CANProposalReview   `json:"reviews"`
	Base      *model.CANDatabaseVersion   `json:"base_version"`
	Latest    *model.CANDatabaseVersion   `json:"latest_version"`
}

type CANRevisionDetail struct {
	model.CANProposalRevision
	Definition *dbc.Database `json:"definition"`
}

const revisionColumns = "id, org_id, proposal_id, number, base_version_id, filename, sha256, node_count, message_count, signal_count, warning_count, created_by, created_at"

func GetOrgCANReviewRules(actor Actor, orgID string) (*CANReviewRules, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return effectiveRules(database.DB, orgID, nil)
}

func SetOrgCANReviewRules(actor Actor, orgID string, in CANReviewRulesInput) (*CANReviewRules, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANBypass); err != nil {
		return nil, err
	}
	if err := saveRules(database.DB, orgID, nil, actor, in); err != nil {
		return nil, err
	}
	return effectiveRules(database.DB, orgID, nil)
}

func SetCANDatabaseReviewRules(actor Actor, orgID, databaseID string, in CANReviewRulesInput) (*CANReviewRules, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANBypass); err != nil {
		return nil, err
	}
	if _, err := getCANDatabase(database.DB, orgID, databaseID); err != nil {
		return nil, err
	}
	if err := saveRules(database.DB, orgID, &databaseID, actor, in); err != nil {
		return nil, err
	}
	return effectiveRules(database.DB, orgID, &databaseID)
}

// ClearCANDatabaseReviewRules drops a database's own rules so it follows the
// organization's again.
func ClearCANDatabaseReviewRules(actor Actor, orgID, databaseID string) (*CANReviewRules, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANBypass); err != nil {
		return nil, err
	}
	if _, err := getCANDatabase(database.DB, orgID, databaseID); err != nil {
		return nil, err
	}
	if err := database.DB.Where("org_id = ? AND database_id = ?", orgID, databaseID).Delete(&model.CANReviewRules{}).Error; err != nil {
		return nil, fmt.Errorf("clear can review rules: %w", err)
	}
	return effectiveRules(database.DB, orgID, &databaseID)
}

func ListCANProposals(actor Actor, orgID, databaseID, status string) ([]CANProposalSummary, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := getCANDatabase(database.DB, orgID, databaseID); err != nil {
		return nil, err
	}
	q := database.DB.Where("org_id = ? AND database_id = ?", orgID, databaseID)
	switch status {
	case "", model.ProposalOpen:
		q = q.Where("status = ?", model.ProposalOpen)
	case model.ProposalMerged, model.ProposalClosed:
		q = q.Where("status = ?", status)
	case "all":
	default:
		return nil, invalid("status must be open, merged, closed or all")
	}
	var proposals []model.CANProposal
	if err := q.Order("number DESC").Find(&proposals).Error; err != nil {
		return nil, fmt.Errorf("list can proposals: %w", err)
	}
	rules, err := effectiveRules(database.DB, orgID, &databaseID)
	if err != nil {
		return nil, err
	}
	latest, err := latestVersion(database.DB, databaseID)
	if err != nil {
		return nil, err
	}
	out := make([]CANProposalSummary, 0, len(proposals))
	for _, p := range proposals {
		state, err := loadProposalState(database.DB, p, *rules, latest)
		if err != nil {
			return nil, err
		}
		out = append(out, state.summary)
	}
	return out, nil
}

func GetCANProposal(actor Actor, orgID, databaseID string, number int) (*CANProposalDetail, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

func CreateCANProposal(actor Actor, orgID, databaseID string, in CANProposalInput) (*CANProposalDetail, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.CANManage); err != nil {
		return nil, err
	}
	title, err := cleanName("title", in.Title, maxProposalTitle)
	if err != nil {
		return nil, err
	}
	description, err := cleanProposalText("description", in.Description)
	if err != nil {
		return nil, err
	}
	file, err := readDBCFile(in.Filename, in.Content)
	if err != nil {
		return nil, err
	}

	var number int
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockCANDatabase(tx, orgID, databaseID); err != nil {
			return err
		}
		latest, err := latestVersion(tx, databaseID)
		if err != nil {
			return err
		}
		if latest != nil && bytes.Equal(latest.SHA256, file.sum) {
			return ErrSameFile
		}
		var last int
		if err := tx.Model(&model.CANProposal{}).Where("database_id = ?", databaseID).
			Select("COALESCE(max(number), 0)").Scan(&last).Error; err != nil {
			return fmt.Errorf("last can proposal number: %w", err)
		}
		number = last + 1
		now := time.Now()
		proposal := model.CANProposal{
			ID: id.New(id.CANProposal), OrgID: orgID, DatabaseID: databaseID, Number: number,
			Title: title, Description: description, Status: model.ProposalOpen,
			CreatedBy: &actor.ID, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&proposal).Error; err != nil {
			return fmt.Errorf("create can proposal: %w", err)
		}
		return tx.Create(file.revision(orgID, proposal.ID, 1, latest, actor)).Error
	})
	if err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

func UpdateCANProposal(actor Actor, orgID, databaseID string, number int, in CANProposalUpdate) (*CANProposalDetail, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	p, err := getProposal(database.DB, orgID, databaseID, number)
	if err != nil {
		return nil, err
	}
	if !canEditProposal(access, actor, p) {
		return nil, ErrForbidden
	}
	if p.Status != model.ProposalOpen {
		return nil, ErrProposalNotOpen
	}
	updates := map[string]any{"updated_at": time.Now()}
	if in.Title != nil {
		title, err := cleanName("title", *in.Title, maxProposalTitle)
		if err != nil {
			return nil, err
		}
		updates["title"] = title
	}
	if in.Description != nil {
		description, err := cleanProposalText("description", *in.Description)
		if err != nil {
			return nil, err
		}
		updates["description"] = description
	}
	if err := database.DB.Model(&model.CANProposal{}).Where("id = ?", p.ID).Updates(updates).Error; err != nil {
		return nil, fmt.Errorf("update can proposal: %w", err)
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

// AddCANRevision replaces a proposal's file. The new revision is based on the
// version that is latest now, which is how an outdated proposal catches up.
func AddCANRevision(actor Actor, orgID, databaseID string, number int, in CANRevisionInput) (*CANProposalDetail, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	file, err := readDBCFile(in.Filename, in.Content)
	if err != nil {
		return nil, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		p, err := lockProposal(tx, orgID, databaseID, number)
		if err != nil {
			return err
		}
		if !canEditProposal(access, actor, p) {
			return ErrForbidden
		}
		if p.Status != model.ProposalOpen {
			return ErrProposalNotOpen
		}
		current, err := currentRevision(tx, p.ID)
		if err != nil {
			return err
		}
		if bytes.Equal(current.SHA256, file.sum) {
			return ErrSameRevision
		}
		latest, err := latestVersion(tx, databaseID)
		if err != nil {
			return err
		}
		if latest != nil && bytes.Equal(latest.SHA256, file.sum) {
			return ErrSameFile
		}
		if err := tx.Create(file.revision(orgID, p.ID, current.Number+1, latest, actor)).Error; err != nil {
			return fmt.Errorf("create can revision: %w", err)
		}
		return tx.Model(&model.CANProposal{}).Where("id = ?", p.ID).Update("updated_at", time.Now()).Error
	})
	if err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

func GetCANRevision(actor Actor, orgID, databaseID string, number int, revisionID string) (*CANRevisionDetail, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	r, err := getRevision(database.DB, orgID, databaseID, number, revisionID)
	if err != nil {
		return nil, err
	}
	parsed, err := dbc.Parse(r.Source)
	if err != nil {
		return nil, fmt.Errorf("parse stored can revision %s: %w", r.ID, err)
	}
	return &CANRevisionDetail{CANProposalRevision: *r, Definition: parsed}, nil
}

func GetCANRevisionFile(actor Actor, orgID, databaseID string, number int, revisionID string) (*CANVersionFile, error) {
	if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
		return nil, err
	}
	r, err := getRevision(database.DB, orgID, databaseID, number, revisionID)
	if err != nil {
		return nil, err
	}
	return &CANVersionFile{Filename: r.Filename, Content: r.Source}, nil
}

// ReviewCANProposal records a review of the current revision. Any member may
// comment; approving and requesting changes take can.review, and never on
// one's own proposal.
func ReviewCANProposal(actor Actor, orgID, databaseID string, number int, in CANReviewInput) (*CANProposalDetail, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body)
	if len([]rune(body)) > maxProposalText {
		return nil, invalid("body must be at most %d characters", maxProposalText)
	}
	switch in.State {
	case model.ReviewApproved, model.ReviewChangesRequested:
		if !access.Has(permission.CANReview) {
			return nil, ErrForbidden
		}
	case model.ReviewCommented:
		if body == "" {
			return nil, invalid("a comment needs a body")
		}
	default:
		return nil, invalid("state must be approved, changes_requested or commented")
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		p, err := lockProposal(tx, orgID, databaseID, number)
		if err != nil {
			return err
		}
		if p.Status != model.ProposalOpen {
			return ErrProposalNotOpen
		}
		if in.State != model.ReviewCommented && p.CreatedBy != nil && *p.CreatedBy == actor.ID {
			return ErrOwnProposal
		}
		current, err := currentRevision(tx, p.ID)
		if err != nil {
			return err
		}
		review := model.CANProposalReview{
			ID: id.New(id.CANReview), OrgID: orgID, ProposalID: p.ID, RevisionID: current.ID,
			ReviewerID: actor.ID, State: in.State, Body: body, CreatedAt: time.Now(),
		}
		if err := tx.Create(&review).Error; err != nil {
			return fmt.Errorf("create can review: %w", err)
		}
		return tx.Model(&model.CANProposal{}).Where("id = ?", p.ID).Update("updated_at", time.Now()).Error
	})
	if err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

// MergeCANProposal turns the current revision into the database's next
// version. A proposal that has not met its rules merges only with Bypass set
// by someone holding can.bypass.
func MergeCANProposal(actor Actor, orgID, databaseID string, number int, in CANMergeInput) (*CANProposalDetail, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	if !access.Has(permission.CANManage) && !access.Has(permission.CANBypass) {
		return nil, ErrForbidden
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockCANDatabase(tx, orgID, databaseID); err != nil {
			return err
		}
		p, err := lockProposal(tx, orgID, databaseID, number)
		if err != nil {
			return err
		}
		if p.Status != model.ProposalOpen {
			return ErrProposalNotOpen
		}
		rules, err := effectiveRules(tx, orgID, &databaseID)
		if err != nil {
			return err
		}
		latest, err := latestVersion(tx, databaseID)
		if err != nil {
			return err
		}
		state, err := loadProposalState(tx, *p, *rules, latest)
		if err != nil {
			return err
		}
		if !state.summary.Checks.Mergeable {
			if !in.Bypass {
				return &ReviewBlockedError{Blockers: state.summary.Checks.Blockers}
			}
			if !access.Has(permission.CANBypass) {
				return ErrForbidden
			}
		}
		current := state.summary.Current
		if latest != nil && bytes.Equal(latest.SHA256, current.SHA256) {
			return ErrSameFile
		}
		var file model.CANProposalRevision
		if err := tx.Select("source").Where("id = ?", current.ID).Take(&file).Error; err != nil {
			return fmt.Errorf("read can revision file: %w", err)
		}
		next := 1
		if latest != nil {
			next = latest.Number + 1
		}
		note := p.Title
		if r := []rune(note); len(r) > maxVersionNote {
			note = string(r[:maxVersionNote])
		}
		now := time.Now()
		version := model.CANDatabaseVersion{
			ID: id.New(id.CANVersion), OrgID: orgID, DatabaseID: databaseID, Number: next,
			Note: note, Filename: current.Filename, Source: file.Source, SHA256: current.SHA256,
			NodeCount: current.NodeCount, MessageCount: current.MessageCount, SignalCount: current.SignalCount,
			WarningCount: current.WarningCount, ProposalID: &p.ID, CreatedBy: &actor.ID, CreatedAt: now,
		}
		if err := tx.Create(&version).Error; err != nil {
			return fmt.Errorf("create can version: %w", err)
		}
		if err := tx.Model(&model.CANProposal{}).Where("id = ?", p.ID).Updates(map[string]any{
			"status": model.ProposalMerged, "version_id": version.ID, "merged_by": actor.ID, "merged_at": now, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("merge can proposal: %w", err)
		}
		return tx.Model(&model.CANDatabase{}).Where("id = ?", databaseID).
			Updates(map[string]any{"updated_by": actor.ID, "updated_at": now}).Error
	})
	if err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

func CloseCANProposal(actor Actor, orgID, databaseID string, number int) (*CANProposalDetail, error) {
	return setProposalOpen(actor, orgID, databaseID, number, false)
}

func ReopenCANProposal(actor Actor, orgID, databaseID string, number int) (*CANProposalDetail, error) {
	return setProposalOpen(actor, orgID, databaseID, number, true)
}

func setProposalOpen(actor Actor, orgID, databaseID string, number int, open bool) (*CANProposalDetail, error) {
	access, err := loadAccess(database.DB, orgID, actor.ID)
	if err != nil {
		return nil, err
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		p, err := lockProposal(tx, orgID, databaseID, number)
		if err != nil {
			return err
		}
		if !canEditProposal(access, actor, p) {
			return ErrForbidden
		}
		now := time.Now()
		updates := map[string]any{"updated_at": now}
		if open {
			if p.Status != model.ProposalClosed {
				return ErrProposalNotClosed
			}
			updates["status"], updates["closed_by"], updates["closed_at"] = model.ProposalOpen, nil, nil
		} else {
			if p.Status != model.ProposalOpen {
				return ErrProposalNotOpen
			}
			updates["status"], updates["closed_by"], updates["closed_at"] = model.ProposalClosed, actor.ID, now
		}
		if err := tx.Model(&model.CANProposal{}).Where("id = ?", p.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("update can proposal status: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return canProposalDetail(database.DB, orgID, databaseID, number)
}

func canEditProposal(access *Access, actor Actor, p *model.CANProposal) bool {
	return access.Has(permission.CANManage) || (p.CreatedBy != nil && *p.CreatedBy == actor.ID)
}

type dbcFile struct {
	filename string
	source   []byte
	sum      []byte
	parsed   *dbc.Database
	signals  int
}

func readDBCFile(filename string, source []byte) (*dbcFile, error) {
	filename = strings.TrimSpace(filepath.Base(strings.ReplaceAll(filename, `\`, "/")))
	if filename == "" || filename == "." || filename == "/" {
		filename = "database.dbc"
	}
	if len(filename) > 255 {
		return nil, invalid("filename must be at most 255 characters")
	}
	if len(source) == 0 {
		return nil, invalid("the file is empty")
	}
	if len(source) > MaxDBCBytes {
		return nil, ErrDBCTooLarge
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
	return &dbcFile{filename: filename, source: source, sum: sum[:], parsed: parsed, signals: signals}, nil
}

func (f *dbcFile) revision(orgID, proposalID string, number int, base *model.CANDatabaseVersion, actor Actor) *model.CANProposalRevision {
	r := &model.CANProposalRevision{
		ID: id.New(id.CANRevision), OrgID: orgID, ProposalID: proposalID, Number: number,
		Filename: f.filename, Source: f.source, SHA256: f.sum,
		NodeCount: len(f.parsed.Nodes), MessageCount: len(f.parsed.Messages), SignalCount: f.signals,
		WarningCount: len(f.parsed.Warnings), CreatedBy: &actor.ID, CreatedAt: time.Now(),
	}
	if base != nil {
		r.BaseVersionID = &base.ID
	}
	return r
}

func cleanProposalText(field, value string) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > maxProposalText {
		return "", invalid("%s must be at most %d characters", field, maxProposalText)
	}
	return value, nil
}

func saveRules(db *gorm.DB, orgID string, databaseID *string, actor Actor, in CANReviewRulesInput) error {
	if in.RequiredApprovals == nil || in.DismissStaleApprovals == nil || in.RequireUpToDate == nil {
		return invalid("required_approvals, dismiss_stale_approvals and require_up_to_date are required")
	}
	if *in.RequiredApprovals < 0 || *in.RequiredApprovals > MaxRequiredApprovals {
		return invalid("required_approvals must be between 0 and %d", MaxRequiredApprovals)
	}
	err := db.Exec(`
		INSERT INTO core.can_review_rules
			(org_id, database_id, required_approvals, dismiss_stale_approvals, require_up_to_date, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, now())
		ON CONFLICT (org_id, database_id) DO UPDATE SET
			required_approvals = excluded.required_approvals,
			dismiss_stale_approvals = excluded.dismiss_stale_approvals,
			require_up_to_date = excluded.require_up_to_date,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at`,
		orgID, databaseID, *in.RequiredApprovals, *in.DismissStaleApprovals, *in.RequireUpToDate, actor.ID).Error
	if err != nil {
		return fmt.Errorf("save can review rules: %w", err)
	}
	return nil
}

// effectiveRules returns a database's own rules if it has them, else the
// organization's, else the built-in default. A nil databaseID asks for the
// organization's.
func effectiveRules(db *gorm.DB, orgID string, databaseID *string) (*CANReviewRules, error) {
	var rows []model.CANReviewRules
	q := db.Where("org_id = ?", orgID)
	if databaseID == nil {
		q = q.Where("database_id IS NULL")
	} else {
		q = q.Where("database_id IS NULL OR database_id = ?", *databaseID)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load can review rules: %w", err)
	}
	rules := defaultRules
	for _, r := range rows {
		source := RulesOrganization
		if r.DatabaseID != nil {
			source = RulesDatabase
		} else if rules.Source == RulesDatabase {
			continue
		}
		updatedAt := r.UpdatedAt
		rules = CANReviewRules{
			RequiredApprovals: r.RequiredApprovals, DismissStaleApprovals: r.DismissStaleApprovals,
			RequireUpToDate: r.RequireUpToDate, Source: source, UpdatedBy: r.UpdatedBy, UpdatedAt: &updatedAt,
		}
	}
	return &rules, nil
}

type proposalState struct {
	summary   CANProposalSummary
	revisions []model.CANProposalRevision
	reviews   []model.CANProposalReview
}

func loadProposalState(db *gorm.DB, p model.CANProposal, rules CANReviewRules, latest *model.CANDatabaseVersion) (*proposalState, error) {
	state := &proposalState{}
	if err := db.Select(revisionColumns).Where("proposal_id = ?", p.ID).Order("number").Find(&state.revisions).Error; err != nil {
		return nil, fmt.Errorf("list can revisions: %w", err)
	}
	if len(state.revisions) == 0 {
		return nil, fmt.Errorf("can proposal %s has no revisions", p.ID)
	}
	if err := db.Where("proposal_id = ?", p.ID).Order("created_at").Find(&state.reviews).Error; err != nil {
		return nil, fmt.Errorf("list can reviews: %w", err)
	}
	current := state.revisions[len(state.revisions)-1]
	state.summary = CANProposalSummary{
		CANProposal: p, RevisionCount: len(state.revisions), Current: current,
		Checks: proposalChecks(p, rules, current, state.reviews, latest),
	}
	return state, nil
}

// proposalChecks counts each reviewer's latest approval or change request.
// Comments never change a reviewer's standing, a change request blocks until
// its reviewer approves, and with stale approvals dismissed only approvals of
// the current revision count.
func proposalChecks(p model.CANProposal, rules CANReviewRules, current model.CANProposalRevision, reviews []model.CANProposalReview, latest *model.CANDatabaseVersion) CANProposalChecks {
	standing := map[string]model.CANProposalReview{}
	var order []string
	for _, r := range reviews {
		if r.State == model.ReviewCommented || (p.CreatedBy != nil && r.ReviewerID == *p.CreatedBy) {
			continue
		}
		if _, seen := standing[r.ReviewerID]; !seen {
			order = append(order, r.ReviewerID)
		}
		standing[r.ReviewerID] = r
	}
	checks := CANProposalChecks{RequiredApprovals: rules.RequiredApprovals, ApprovedBy: []string{}, ChangesRequestedBy: []string{}, Blockers: []string{}}
	for _, reviewer := range order {
		r := standing[reviewer]
		switch {
		case r.State == model.ReviewChangesRequested:
			checks.ChangesRequestedBy = append(checks.ChangesRequestedBy, reviewer)
		case !rules.DismissStaleApprovals || r.RevisionID == current.ID:
			checks.ApprovedBy = append(checks.ApprovedBy, reviewer)
		}
	}
	switch {
	case latest == nil:
		checks.Outdated = current.BaseVersionID != nil
	default:
		checks.Outdated = current.BaseVersionID == nil || *current.BaseVersionID != latest.ID
	}

	if missing := rules.RequiredApprovals - len(checks.ApprovedBy); missing > 0 {
		checks.Blockers = append(checks.Blockers, plural(missing, "more approval is required", "more approvals are required"))
	}
	if n := len(checks.ChangesRequestedBy); n > 0 {
		checks.Blockers = append(checks.Blockers, plural(n, "reviewer has requested changes", "reviewers have requested changes"))
	}
	if rules.RequireUpToDate && checks.Outdated {
		checks.Blockers = append(checks.Blockers, "it is not based on the latest version")
	}
	checks.Mergeable = p.Status == model.ProposalOpen && len(checks.Blockers) == 0
	return checks
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func canProposalDetail(db *gorm.DB, orgID, databaseID string, number int) (*CANProposalDetail, error) {
	d, err := getCANDatabase(db, orgID, databaseID)
	if err != nil {
		return nil, err
	}
	p, err := getProposal(db, orgID, databaseID, number)
	if err != nil {
		return nil, err
	}
	rules, err := effectiveRules(db, orgID, &databaseID)
	if err != nil {
		return nil, err
	}
	latest, err := latestVersion(db, databaseID)
	if err != nil {
		return nil, err
	}
	state, err := loadProposalState(db, *p, *rules, latest)
	if err != nil {
		return nil, err
	}
	detail := &CANProposalDetail{
		CANProposalSummary: state.summary, Database: *d, Rules: *rules,
		Revisions: state.revisions, Reviews: state.reviews, Latest: latest,
	}
	if base := state.summary.Current.BaseVersionID; base != nil {
		var v model.CANDatabaseVersion
		if err := db.Select(versionColumns).Where("id = ?", *base).Take(&v).Error; err != nil {
			return nil, fmt.Errorf("get base can version: %w", err)
		}
		detail.Base = &v
	}
	slices.Reverse(detail.Revisions)
	return detail, nil
}

func lockCANDatabase(tx *gorm.DB, orgID, databaseID string) error {
	var locked model.CANDatabase
	if err := tx.Raw(`SELECT * FROM core.can_databases WHERE org_id = ? AND id = ? FOR UPDATE`, orgID, databaseID).
		Scan(&locked).Error; err != nil {
		return fmt.Errorf("lock can database: %w", err)
	}
	if locked.ID == "" {
		return ErrNotFound
	}
	return nil
}

func latestVersion(db *gorm.DB, databaseID string) (*model.CANDatabaseVersion, error) {
	var rows []model.CANDatabaseVersion
	if err := db.Select(versionColumns+", sha256").Where("database_id = ?", databaseID).Order("number DESC").Limit(1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("latest can version: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func getProposal(db *gorm.DB, orgID, databaseID string, number int) (*model.CANProposal, error) {
	var p model.CANProposal
	err := db.Where("org_id = ? AND database_id = ? AND number = ?", orgID, databaseID, number).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can proposal: %w", err)
	}
	return &p, nil
}

func lockProposal(tx *gorm.DB, orgID, databaseID string, number int) (*model.CANProposal, error) {
	var p model.CANProposal
	if err := tx.Raw(`SELECT * FROM core.can_proposals WHERE org_id = ? AND database_id = ? AND number = ? FOR UPDATE`,
		orgID, databaseID, number).Scan(&p).Error; err != nil {
		return nil, fmt.Errorf("lock can proposal: %w", err)
	}
	if p.ID == "" {
		return nil, ErrNotFound
	}
	return &p, nil
}

func currentRevision(tx *gorm.DB, proposalID string) (*model.CANProposalRevision, error) {
	var r model.CANProposalRevision
	if err := tx.Select(revisionColumns).Where("proposal_id = ?", proposalID).Order("number DESC").Limit(1).Take(&r).Error; err != nil {
		return nil, fmt.Errorf("current can revision: %w", err)
	}
	return &r, nil
}

func getRevision(db *gorm.DB, orgID, databaseID string, number int, revisionID string) (*model.CANProposalRevision, error) {
	p, err := getProposal(db, orgID, databaseID, number)
	if err != nil {
		return nil, err
	}
	var r model.CANProposalRevision
	err = db.Select(revisionColumns+", source").Where("proposal_id = ? AND id = ?", p.ID, revisionID).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get can revision: %w", err)
	}
	return &r, nil
}
