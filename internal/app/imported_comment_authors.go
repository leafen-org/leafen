package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who wrote a comment a workspace move brought from someone it didn't pair
// with an account: the comment is the importing person's and opens with the
// writer's name and time (workspace_import_archive_comment_transform.go), and
// this keeps the writer's stand-in beside it, so that matching that person to
// a member later makes the comment theirs, as matching them before the move
// would have (imported_people_mapping_records.go). A comment's record goes
// with the comment.

const importedCommentAuthorsTable = "leafen_imported_comment_authors"

// importedCommentAuthorByName stands there for a writer an import has a name
// for and no more, as another tool's: the comment opens with it, and a member
// is never matched to it. It says the opening line is the import's, so who
// wrote the comment is read from it (imported_comment_writers.go).
const importedCommentAuthorByName = "by-name"

func ensureNativeImportedCommentAuthorsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{leafen_imported_comment_authors}} (
		[[comment_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_comments}} ([[id]]) ON DELETE CASCADE,
		[[source_id]] TEXT NOT NULL CHECK (length([[source_id]]) BETWEEN 2 AND 255)
	)`).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`CREATE INDEX {{idx_leafen_imported_comment_authors_source}}
		ON {{leafen_imported_comment_authors}} ([[source_id]], [[comment_id]])`).Execute(); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, importedCommentAuthorsTable); err != nil {
		return err
	}
	return validateNativeImportedCommentAuthorsSchema(app)
}

func validateNativeImportedCommentAuthorsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_imported_comment_authors')
		WHERE [[name]] IN ('comment_id', 'source_id') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// keepWorkspaceImportCommentAuthor keeps the stand-in of the person not
// paired who wrote an imported comment, if one did.
func keepWorkspaceImportCommentAuthor(app core.App, comment workspaceImportStagedComment) error {
	if comment.KeptAuthor == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_imported_comment_authors}} ([[comment_id]], [[source_id]]) VALUES ({:commentId}, {:sourceId})
		ON CONFLICT ([[comment_id]]) DO UPDATE SET [[source_id]] = excluded.[[source_id]]
	`).Bind(dbx.Params{"commentId": comment.ID, "sourceId": comment.KeptAuthor}).Execute()
	return err
}
