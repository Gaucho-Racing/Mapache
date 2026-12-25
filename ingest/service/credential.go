package service

import "github.com/gaucho-racing/mapache/pkg/credential"

type (
	Uploader = credential.Uploader
	Resolver = credential.Resolver
)

var NewResolver = credential.NewResolver

var (
	ErrInvalidCredential = credential.ErrInvalidCredential
	ErrNotConnected      = credential.ErrNotConnected
	ErrDevicesOnly       = credential.ErrDevicesOnly
	ErrDisabled          = credential.ErrDisabled
	ErrArchived          = credential.ErrArchived
	ErrKeyRevoked        = credential.ErrKeyRevoked
	ErrUnavailable       = credential.ErrUnavailable
	ErrMembersOnly       = credential.ErrMembersOnly
	ErrNotMember         = credential.ErrNotMember
)
