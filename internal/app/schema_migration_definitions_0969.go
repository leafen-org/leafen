package app

// The product migrations from version 969, in version order, after those of
// schema_migration_definitions_0967.go. schema_migration_definitions.go says
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0969 = []productMigration{
	{version: 969, name: "native_workspace_import_batch_place_index", checksum: nativeWorkspaceImportBatchPlaceIndexChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeWorkspaceImportBatchPlaceIndex, validate: validateNativeWorkspaceImportBatchPlaceIndex},
}

const (
	nativeWorkspaceImportBatchPlaceIndexChecksum = "e2435b138391e4ac854a15b50c06e6a767fc9217711c892cd28d7a2f03b26876"
)
