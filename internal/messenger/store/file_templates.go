package store

import (
	"context"
	"strconv"
	"strings"
)

// fileIsTemplate is true of a file (f) that is a canvas or a list made a
// template: what the template galleries list, and what the Files tab marks.
const fileIsTemplate = `(EXISTS (SELECT 1 FROM canvases WHERE file = f.pk AND template = 1) OR EXISTS (SELECT 1 FROM lists WHERE file = f.pk AND template = 1))`

// publishedTo is true of a canvas or a list (f) everyone here may read, for one
// of the organization's people (their number at viewer) who is no guest: made a
// template, it is published, and stands in the galleries of all of them without
// its link. A guest finds what they are given.
func publishedTo(viewer string) string {
	return `(f.hidden = 0 AND f.everyone != '' AND f.filetype IN ` + givenKinds + ` AND EXISTS (SELECT 1 FROM workspace_members AS pm
		JOIN workspaces AS pw ON pw.id = pm.workspace WHERE pm.user = ` + viewer + ` AND pw.org = f.org AND pm.left_at IS NULL
			AND pm.role NOT IN ('multi_channel_guest', 'single_channel_guest')))`
}

// TemplatesAmong are, of the files given, those made templates.
func (store *Store) TemplatesAmong(ctx context.Context, files []int64) (map[int64]bool, error) {
	templates := map[int64]bool{}
	if len(files) == 0 {
		return templates, nil
	}
	numbers := make([]string, len(files))
	for at, file := range files {
		numbers[at] = strconv.FormatInt(file, 10)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT f.pk FROM files AS f WHERE f.pk IN (SELECT value FROM json_each(?)) AND `+fileIsTemplate,
		"["+strings.Join(numbers, ",")+"]")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var file int64
		if err := rows.Scan(&file); err != nil {
			return nil, err
		}
		templates[file] = true
	}
	return templates, rows.Err()
}
