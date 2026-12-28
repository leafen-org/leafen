package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A discussion on a database page's value (comment_property_anchors.go) is
// its words: it quotes them and talks of them. So it shows to who sees the
// value under its property's access rule (database_value_sight.go), whole or
// not at all, its replies, files and notices with it; to anyone else it is as
// one that isn't there. Nothing of it is taken away: shown the value again,
// they read it again.

// closedCommentThreads are the first comments of the discussions on a target
// that the reader doesn't see, as a JSON list for commentThreadShownSQL.
func closedCommentThreads(app core.App, readerID string, target nativeCommentTarget) (string, error) {
	closed := []string{}
	if target.Kind == commentTargetDatabaseRow {
		threads := []struct {
			ID string `db:"id"`
			databaseValuePlace
		}{}
		if ruled, err := anyPropertyAccessRule(app); err != nil {
			return "", err
		} else if ruled {
			if err := app.DB().NewQuery(`
				SELECT [[id]], [[target_id]] AS [[row_id]], json_extract([[body_json]], '$.propertyId') AS [[property_id]]
				FROM {{leafen_comments}}
				WHERE [[target_kind]] = {:kind} AND [[target_id]] = {:row} AND [[parent_id]] = ''
					AND json_type([[body_json]], '$.propertyId') = 'text'
				ORDER BY [[id]]
			`).Bind(dbx.Params{"kind": target.Kind, "row": target.ID}).All(&threads); err != nil {
				return "", err
			}
		}
		sight := newDatabaseValueSight(app, readerID)
		for _, thread := range threads {
			shown, err := sight.shows(thread.RowID, thread.PropertyID)
			if err != nil {
				return "", err
			}
			if !shown {
				closed = append(closed, thread.ID)
			}
		}
	}
	encoded, err := json.Marshal(closed)
	return string(encoded), err
}

// commentThreadShownSQL holds for a comment in none of the discussions in
// {:closedThreads} (closedCommentThreads).
const commentThreadShownSQL = `[[id]] NOT IN (SELECT [[value]] FROM json_each({:closedThreads}))
	AND [[parent_id]] NOT IN (SELECT [[value]] FROM json_each({:closedThreads}))`

// commentValuesSQL are the values the discussions of some comments ({:ids}, a
// JSON list) are on, by the comment: none for one on no value.
const commentValuesSQL = `
	SELECT [[comment]].[[id]] AS [[comment_id]], [[root]].[[target_id]] AS [[row_id]],
		json_extract([[root]].[[body_json]], '$.propertyId') AS [[property_id]]
	FROM json_each({:ids}) AS [[asked]]
	CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]] = [[asked]].[[value]]
	CROSS JOIN {{leafen_comments}} AS [[root]]
		ON [[root]].[[id]] = CASE WHEN [[comment]].[[parent_id]] = '' THEN [[comment]].[[id]] ELSE [[comment]].[[parent_id]] END
	WHERE [[root]].[[target_kind]] = 'database_row' AND json_type([[root]].[[body_json]], '$.propertyId') = 'text'`

// commentValues are the values the discussions of some comments are on, by
// the comment; none for one on no value.
func commentValues(app core.App, commentIDs []string) (map[string]databaseValuePlace, error) {
	on := map[string]databaseValuePlace{}
	if len(commentIDs) == 0 {
		return on, nil
	}
	encoded, err := json.Marshal(commentIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		CommentID string `db:"comment_id"`
		databaseValuePlace
	}{}
	if err := app.DB().NewQuery(commentValuesSQL).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		on[row.CommentID] = row.databaseValuePlace
	}
	return on, nil
}

// refuseClosedComment answers a comment in a discussion the reader doesn't
// see as one that isn't there.
func refuseClosedComment(app core.App, readerID, commentID string) error {
	if ruled, err := anyPropertyAccessRule(app); err != nil || !ruled {
		return err
	}
	on, err := commentValues(app, []string{commentID})
	if err != nil {
		return err
	}
	value, found := on[commentID]
	if !found {
		return nil
	}
	shown, err := databaseValueShown(app, readerID, value.RowID, value.PropertyID)
	if err == nil && !shown {
		return errCommentNotFound
	}
	return err
}

// loadCommentShownTo is a target's comment as someone names it to change it,
// answer it or react to it.
func loadCommentShownTo(app core.App, readerID string, target nativeCommentTarget, commentID string) (storedComment, error) {
	if err := refuseClosedComment(app, readerID, commentID); err != nil {
		return storedComment{}, err
	}
	return loadCommentForTarget(app, target, commentID)
}
