package store

import (
	"context"
	"time"
)

// A conversation has two lists of workflows, as Slack's: those it features,
// which stand in its message box as buttons, and those bookmarked in its
// Workflows tab. One workflow may be in both.

// ChannelList is one of a conversation's lists of workflows.
type ChannelList string

const (
	// FeaturedList are the workflows in a conversation's message box.
	FeaturedList ChannelList = "featured"
	// BookmarkedList are the workflows in its Workflows tab.
	BookmarkedList ChannelList = "bookmarked"
)

// Known says whether a list is one of the two.
func (list ChannelList) Known() bool { return list == FeaturedList || list == BookmarkedList }

// listTables are each list's table here and that of the other servers'
// workflows in it, for a channel kept here and shared with them.
var listTables = map[ChannelList][2]string{
	FeaturedList:   {"workflow_featured", "featured_elsewhere"},
	BookmarkedList: {"workflow_bookmarked", "bookmarked_elsewhere"},
}

// stepWorkflowBookmarks keeps a conversation's bookmarked workflows apart
// from those it features. Until now its one list was what its Workflows tab
// showed, so what it held is bookmarked, and nothing is featured yet.
const stepWorkflowBookmarks = `
CREATE TABLE workflow_bookmarked (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	PRIMARY KEY (conversation, workflow)
) STRICT, WITHOUT ROWID;
INSERT INTO workflow_bookmarked (conversation, workflow, position) SELECT conversation, workflow, position FROM workflow_featured;
DELETE FROM workflow_featured;

CREATE TABLE bookmarked_elsewhere (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	server TEXT NOT NULL REFERENCES remote_servers(id),
	link TEXT NOT NULL,
	workflow TEXT NOT NULL,
	title TEXT NOT NULL,
	about TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL,
	added_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, server, link)
) STRICT, WITHOUT ROWID;
INSERT INTO bookmarked_elsewhere (conversation, server, link, workflow, title, about, position, added_at)
	SELECT conversation, server, link, workflow, title, about, position, added_at FROM featured_elsewhere;
DELETE FROM featured_elsewhere;
`

// ChannelWorkflows are the published workflows in one of a conversation's
// lists, in their order.
func (store *Store) ChannelWorkflows(ctx context.Context, conversation int64, list ChannelList) ([]Workflow, error) {
	return store.workflows(ctx, `JOIN `+listTables[list][0]+` AS f ON f.workflow = w.id
		WHERE f.conversation = ? AND w.published IS NOT NULL AND w.deleted_at IS NULL ORDER BY f.position`, conversation)
}

// SetChannelWorkflows sets the workflows in one of a conversation's lists.
func (w *Writer) SetChannelWorkflows(conversation int64, list ChannelList, workflows []string) error {
	table := listTables[list][0]
	if _, err := w.exec(`DELETE FROM `+table+` WHERE conversation = ?`, conversation); err != nil {
		return err
	}
	for at, workflow := range workflows {
		if _, err := w.exec(`INSERT INTO `+table+` (conversation, workflow, position) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, conversation, workflow, at); err != nil {
			return err
		}
	}
	return nil
}

// forgetChannelWorkflows takes a workflow out of every conversation's lists.
func (w *Writer) forgetChannelWorkflows(workflow string) error {
	for _, tables := range listTables {
		if _, err := w.exec(`DELETE FROM `+tables[0]+` WHERE workflow = ?`, workflow); err != nil {
			return err
		}
	}
	return nil
}

// ElsewhereWorkflows are the workflows of other servers in one of a
// channel's lists, by server and as each put them.
func (store *Store) ElsewhereWorkflows(ctx context.Context, conversation int64, list ChannelList) ([]ElsewhereWorkflow, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT server, link, workflow, title, about FROM `+listTables[list][1]+`
		WHERE conversation = ? ORDER BY server, position`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ElsewhereWorkflow{}
	for rows.Next() {
		one := ElsewhereWorkflow{}
		if err := rows.Scan(&one.Server, &one.Link, &one.Workflow, &one.Title, &one.About); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// SetElsewhereWorkflows sets the workflows of one server in one of a
// channel's lists.
func (w *Writer) SetElsewhereWorkflows(conversation int64, list ChannelList, server string, workflows []ElsewhereWorkflow, at time.Time) error {
	table := listTables[list][1]
	if _, err := w.exec(`DELETE FROM `+table+` WHERE conversation = ? AND server = ?`, conversation, server); err != nil {
		return err
	}
	for position, one := range workflows {
		if !shapedLike(one.Link, "Ft") || !shapedLike(one.Workflow, "Wf") {
			return ErrWords
		}
		if _, err := w.exec(`INSERT INTO `+table+` (conversation, server, link, workflow, title, about, position, added_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, conversation, server, one.Link, one.Workflow, RemoteName(one.Title), string([]rune(one.About)[:min(len([]rune(one.About)), 300)]), position, at.Unix()); err != nil {
			return err
		}
	}
	return nil
}
