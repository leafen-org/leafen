package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	nativePDFWordsReadAgainChecksum = "5d5839f09a9a1ce648dc516fbfbf242f87e55ed0c881e593d4720df277053e3c"
	fileTextAgainIndex              = "idx_leafen_file_text_extracts_again"
)

// Migration 1059 has the PDFs read again whose words were read before. One
// whose fonts number their letters by a character collection, as a Mac saves a
// Korean one, was kept as read without those words
// (internal/filetext/pdf_letters.go), and nothing kept of it says so: each is
// marked (fileTextAgainFrom) and read once more, a few at a time beside the
// requests that come (runFileTextTurn), found by the words it had until then —
// those with next to no words first, as a whole Korean one is left with. Those
// marked have their own index, which is empty once they are read, so asking for
// the next few never goes through every file's words; nor does marking them,
// which asks how long the words are and not what they say.
func ensureNativeFileTextAgainIndex(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE INDEX IF NOT EXISTS `" + fileTextAgainIndex +
		"` ON `leafen_file_text_extracts` (`extracted_at`) WHERE `extracted_at` >= " + fileTextAgainFrom).Execute(); err != nil {
		return err
	}
	return validateNativeFileTextAgainIndex(app)
}

func rereadPDFWords(app core.App) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_file_text_extracts}} SET [[extracted_at]] = [[extracted_at]] + ` + fileTextAgainFrom + `
			+ CASE WHEN octet_length([[text]]) < 4096 THEN 0 ELSE 1 << 45 END
		WHERE [[status]] = {:done} AND [[extracted_at]] < ` + fileTextAgainFrom + ` AND [[file_id]] IN (
			SELECT [[id]] FROM {{leafen_files}} WHERE [[content_type]] = 'application/pdf' OR lower([[original_name]]) LIKE '%.pdf')
	`).Bind(dbx.Params{"done": fileTextStatusDone}).Execute()
	return err
}

func validateNativeFileTextAgainIndex(app core.App) error {
	var found int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[tbl_name]] = 'leafen_file_text_extracts' AND [[name]] = '` + fileTextAgainIndex + `'`).Row(&found); err != nil {
		return err
	}
	if found != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + fileTextAgainIndex + " is missing")
	}
	return nil
}
