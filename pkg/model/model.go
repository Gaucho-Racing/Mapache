package model

// All lists every persisted model. The migrator's schema test checks each one
// against the migrated database, so a new model must be added here.
func All() []any {
	return []any{
		&Entity{},
		&PasswordCredential{},
		&AuthEvent{},
		&Session{},
		&RefreshToken{},
		&EmailVerification{},
		&APIKey{},
		&User{},
		&Organization{},
		&Role{},
		&RolePermission{},
		&Membership{},
		&MembershipRole{},
		&Invite{},
		&InviteRole{},
		&InviteCode{},
		&InviteCodeRole{},
		&InviteCodeRedemption{},
		&Vehicle{},
		&Device{},
		&DeviceVehicle{},
		&OrgRateLimit{},
		&Admin{},
		&AdminProfile{},
		&AdminAuditEvent{},
		&Video{},
		&VideoSegment{},
		&VideoRendition{},
		&VideoRenditionSegment{},
		&JobRun{},
		&JobSchedule{},
		&JobWorker{},
		&SignalMapping{},
		&SessionSettings{},
		&VehicleSession{},
	}
}
