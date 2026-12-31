package id

import (
	"fmt"

	"github.com/gaucho-racing/ulid-go"
)

type Prefix string

const (
	Entity            Prefix = "ent"
	AuthEvent         Prefix = "aev"
	AccessToken       Prefix = "mpat"
	RefreshToken      Prefix = "mprt"
	APIKey            Prefix = "mpk"
	Session           Prefix = "ses"
	EmailVerification Prefix = "emv"
	Organization      Prefix = "org"
	Invite            Prefix = "inv"
	InviteCode        Prefix = "icd"
	Role              Prefix = "rol"
	Vehicle           Prefix = "veh"
	Upload            Prefix = "upl"
	AdminAuditEvent   Prefix = "aud"
	Video             Prefix = "vid"
	Job               Prefix = "job"
	JobRun            Prefix = "jrn"
	VehicleSession    Prefix = "vss"
	CANDatabase       Prefix = "cdb"
	CANVersion        Prefix = "cdv"
	CANAssignment     Prefix = "vcd"
	CANBus            Prefix = "cbs"
	CANProposal       Prefix = "cpr"
	CANRevision       Prefix = "cpv"
	CANReview         Prefix = "crw"
	Dashboard         Prefix = "dsh"
	SavedView         Prefix = "svw"
	ShareLink         Prefix = "shl"
)

func New(p Prefix) string {
	return ulid.Make().Prefixed(string(p))
}

func PrefixOf(s string) (Prefix, error) {
	prefix, _, err := ulid.ParsePrefixed(s)
	if err != nil {
		return "", fmt.Errorf("parse id %q: %w", s, err)
	}
	return Prefix(prefix), nil
}
