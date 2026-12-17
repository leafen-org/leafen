package app

// The product migrations from version 970, in version order, after those of
// schema_migration_definitions_0969.go. schema_migration_definitions.go says
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0970 = []productMigration{
	{version: 970, name: "native_equation_hidden_words_formula", checksum: nativeEquationHiddenWordsFormulaChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: formulaFromHiddenEquationWords, validate: validateEquationHiddenWordsFormula},
}

const (
	nativeEquationHiddenWordsFormulaChecksum = "d589a412d052d592e8355033affacda8aa4a2c135a79e913361fab9375b3f434"
)
