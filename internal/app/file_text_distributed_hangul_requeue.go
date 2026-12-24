package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// rereadHangulWithoutWords is migration 1036's content: a Hangul file saved
// for distribution, which anyone opens, was kept as read and having no words
// (internal/filetext hwp_distributed.go), so no search found it. The older
// Hangul files kept so are read once more, a few at a time beside the
// requests that come (runFileTextTurn): one that has no words, or that a
// password keeps shut, is kept as it was.
func rereadHangulWithoutWords(app core.App) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_file_text_extracts}} SET [[status]] = {:failed}, [[partial]] = ''
		WHERE [[status]] = {:done} AND [[text]] = '' AND [[partial]] = '' AND [[file_id]] IN (
			SELECT [[id]] FROM {{leafen_files}}
			WHERE [[content_type]] IN ('application/x-hwp', 'application/haansofthwp', 'application/vnd.hancom.hwp')
				OR lower([[original_name]]) LIKE '%.hwp')
	`).Bind(dbx.Params{"failed": fileTextStatusFailed, "done": fileTextStatusDone}).Execute()
	return err
}

func validateHangulWithoutWordsReread(app core.App) error {
	for _, table := range []string{fileTextTable, "leafen_files"} {
		if !app.HasTable(table) {
			return fmt.Errorf("Hangul files' words: the table %s is missing", table)
		}
	}
	return nil
}
