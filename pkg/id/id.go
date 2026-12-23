package id

import (
	"fmt"

	"github.com/gaucho-racing/ulid-go"
)

type Prefix string

const (
	Entity       Prefix = "ent"
	AuthEvent    Prefix = "aev"
	AccessToken  Prefix = "mpat"
	RefreshToken Prefix = "mprt"
	APIKey       Prefix = "mpk"
	Session      Prefix = "ses"
	Organization Prefix = "org"
	Invite       Prefix = "inv"
	Role         Prefix = "rol"
	Vehicle      Prefix = "veh"
	Upload       Prefix = "upl"
	Dashboard    Prefix = "dsh"
	ViewPreset   Prefix = "vpr"
	ShareLink    Prefix = "shl"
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
