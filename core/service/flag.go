package service

import (
	"fmt"

	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/flag"
)

// FlagsView lists the catalog flags that are on for the caller.
type FlagsView struct {
	Flags []flag.Flag `json:"flags"`
}

// MyFlags lists the flags on for the caller: those on for everyone or for
// their email, plus, when orgID is set, those on for that organization. Only
// its members can ask about an organization.
func MyFlags(actor Actor, orgID string) (*FlagsView, error) {
	if orgID != "" {
		if _, err := loadAccess(database.DB, orgID, actor.ID); err != nil {
			return nil, err
		}
	}
	var keys []string
	err := database.DB.Raw(`
		SELECT key FROM core.feature_flags WHERE everyone
		UNION
		SELECT t.flag_key FROM core.feature_flag_targets t
		JOIN auth.entities e ON e.email = t.email
		WHERE e.id = ?
		UNION
		SELECT flag_key FROM core.feature_flag_targets WHERE org_id = ?`,
		actor.ID, orgID).Scan(&keys).Error
	if err != nil {
		return nil, fmt.Errorf("list flags: %w", err)
	}
	view := &FlagsView{Flags: []flag.Flag{}}
	for _, d := range flag.Catalog {
		for _, k := range keys {
			if k == string(d.Key) {
				view.Flags = append(view.Flags, d.Key)
			}
		}
	}
	return view, nil
}
