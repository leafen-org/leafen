package app

// The product migrations from version 971, in version order, after those of
// schema_migration_definitions_0970.go. schema_migration_definitions.go says
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0971 = []productMigration{
	{version: 971, name: "native_web_push_session", checksum: nativeWebPushSessionChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-010", "instance-product-export"),
		up:     ensureNativeWebPushSessionSchema, validate: validateNativeWebPushSessionSchema},
}

const (
	nativeWebPushSessionChecksum = "6a2340c2813b0ef7d47ad9cdcbfb8dc982ce0e316644ead022b46a972a49751d"
)
