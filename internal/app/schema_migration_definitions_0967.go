package app

// The product migrations from version 967, in version order, after those of
// schema_migration_definitions_0832.go. schema_migration_definitions.go says
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0967 = []productMigration{
	{version: 967, name: "native_service_app_passwords", checksum: nativeServiceAppPasswordsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeServiceAppPasswordsSchema, validate: validateNativeServiceAppPasswordsSchema},
	{version: 968, name: "native_auth_audit_app_password", checksum: nativeAuthAuditAppPasswordChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthAuditAppPasswordSchema, validate: validateNativeAuthAuditAppPasswordSchema},
}

const (
	nativeServiceAppPasswordsChecksum  = "463d196e34190374513e849f10f7112b887b8ab24c6f1e84069beae32da64629"
	nativeAuthAuditAppPasswordChecksum = "1c23bed6f37c6fae879a13676e0c6254f0559932b2c9c39c356d9ce3d1a58d16"
)
