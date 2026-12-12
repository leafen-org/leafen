package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Each emoji keeps its place among a comment's or a page's reactions: the
// emoji are listed in the order each was
// first used there, and one taken back returns to its place when used again.
// A comment's emoji keeps its place even while no one holds it. A page's own
// reactions start a new order once no one reacts there, as a feed post's
// do, and once they are resolved.
//
// The place is a row of the reactions table naming no one (user_id ''),
// written as a reaction is taken back and dated when the emoji was first used
// there. It is no one's reaction: every read leaves it out of an emoji's
// people.

// reactionTimeLayout is how a reaction's time is written: of one width, so
// the database's order of the strings is the order of the times.
const reactionTimeLayout = "2006-01-02T15:04:05.000000000Z07:00"

// reactionRow is a reaction as read: a person's emoji, or, naming no one,
// the place an emoji keeps.
type reactionRow struct {
	UserID string `db:"user_id"`
	Emoji  string `db:"emoji"`
}

// reactionsInPlace groups reaction rows, read in the order they were made,
// into each emoji someone holds with its people in the order they reacted.
// When an emoji keeping its place is held by no one, places lists every
// emoji in order, so that a screen can put it back where it goes.
func reactionsInPlace(rows []reactionRow) (reactions []commentReaction, places []string) {
	order := []string{}
	people := map[string][]string{}
	for _, row := range rows {
		users, seen := people[row.Emoji]
		if !seen {
			order = append(order, row.Emoji)
			users = []string{}
		}
		if row.UserID != "" {
			users = append(users, row.UserID)
		}
		people[row.Emoji] = users
	}
	reactions = []commentReaction{}
	for _, emoji := range order {
		if len(people[emoji]) == 0 {
			places = order
			continue
		}
		reactions = append(reactions, commentReaction{Emoji: emoji, UserIDs: people[emoji]})
	}
	return reactions, places
}

// keepCommentReactionPlaceSQL keeps an emoji's place on a comment before the
// person's reaction with it is taken back; a place kept before stays.
const keepCommentReactionPlaceSQL = `
	INSERT OR IGNORE INTO {{leafen_comment_reactions}} ([[comment_id]],[[user_id]],[[emoji]],[[created_at]])
	SELECT [[comment_id]],'',[[emoji]],MIN([[created_at]]) FROM {{leafen_comment_reactions}}
	WHERE [[comment_id]]={:commentId} AND [[emoji]]={:emoji} AND EXISTS (
		SELECT 1 FROM {{leafen_comment_reactions}}
		WHERE [[comment_id]]={:commentId} AND [[user_id]]={:userId} AND [[emoji]]={:emoji})
	GROUP BY [[comment_id]],[[emoji]]
`

// keepPageReactionPlaceSQL keeps an emoji's place among a page's reactions
// before the person's reaction with it is taken back; a place kept in a
// resolved group is taken over by this one.
const keepPageReactionPlaceSQL = `
	INSERT INTO {{leafen_page_reactions}}
		([[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],[[user_id]],[[emoji]],[[created_at]])
	SELECT [[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],'',[[emoji]],MIN([[created_at]])
	FROM {{leafen_page_reactions}}
	WHERE [[target_kind]]={:kind} AND [[target_id]]={:targetId} AND [[emoji]]={:emoji} AND [[resolved_at]]='' AND EXISTS (
		SELECT 1 FROM {{leafen_page_reactions}}
		WHERE [[target_kind]]={:kind} AND [[target_id]]={:targetId} AND [[user_id]]={:userId} AND [[emoji]]={:emoji}
			AND [[resolved_at]]='')
	GROUP BY [[target_kind]],[[target_id]],[[emoji]]
	ON CONFLICT ([[target_kind]],[[target_id]],[[user_id]],[[emoji]]) DO UPDATE SET
		[[created_at]]=excluded.[[created_at]], [[resolved_at]]=''
		WHERE {{leafen_page_reactions}}.[[resolved_at]]<>''
`

// forgetPageReactionPlaces ends a page's reaction order once no one reacts
// there any more.
func forgetPageReactionPlaces(app core.App, params dbx.Params) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_reactions}}
		WHERE [[target_kind]]={:kind} AND [[target_id]]={:targetId} AND [[user_id]]='' AND [[resolved_at]]=''
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_page_reactions}}
				WHERE [[target_kind]]={:kind} AND [[target_id]]={:targetId} AND [[user_id]]<>'' AND [[resolved_at]]='')
	`).Bind(params).Execute()
	return err
}

// reactionsArchiveSQL lists a target's reactions as an archive carries them:
// each emoji's people in the order they reacted, the emoji in their places,
// so the archive brought back shows them in the same order.
func reactionsArchiveSQL(table, where string) string {
	return `(SELECT json_group_array(json_object('emoji', [[reaction]].[[emoji]], 'userId', [[reaction]].[[user_id]]))
		FROM (SELECT [[emoji]], [[user_id]] FROM (
				SELECT [[emoji]], [[user_id]], [[created_at]], MIN([[created_at]]) OVER (PARTITION BY [[emoji]]) AS [[place]]
				FROM ` + table + ` WHERE ` + where + `)
			WHERE [[user_id]]<>'' ORDER BY [[place]], [[emoji]], [[created_at]], [[user_id]]) AS [[reaction]])`
}
