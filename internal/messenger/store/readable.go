package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// The one rule of who reads which conversation. A person reads those they are
// in; a public channel of a workspace they are in as more than a guest; a
// public channel the whole organization shares, for its members but those who
// are only its guests (onlyGuest) — guests read the channels they were let
// into alone —; a frontline member (frontlineNow) neither, who reads the
// channels an administrator put them in alone and finds no other; and an app's
// bot, the public channels of where the app is installed, those the whole
// organization shares among them. Listing and searching keep to it (readableSet),
// whom a channel's own changes are told (readersSet), and finding one
// conversation, said of that one and its reader (readableCheck), so no way
// reaches a conversation another doesn't, and nobody hears of one they can't
// reach. A call confined to one workspace (Within) keeps to it there
// (readableSetHere).

// readWays are the ways to read a conversation, each the rows that say it,
// with the columns of the reader and of the conversation: read from either end.
var readWays = []struct{ reader, conversation, rows string }{
	{"cm.user", "cm.conversation", `conversation_members AS cm WHERE 1`},
	{"wm.user", "cw.conversation", `workspace_members AS wm
			JOIN conversation_workspaces AS cw ON cw.workspace = wm.workspace
			JOIN conversations AS c ON c.pk = cw.conversation AND c.kind = 'public'
		WHERE wm.left_at IS NULL AND wm.role IN ('primary_owner', 'owner', 'admin', 'member')
			AND NOT ` + frontlineNow("wm.user", "c.org")},
	{"om.user", "c.pk", `org_members AS om
			JOIN conversations AS c ON c.org = om.org AND c.org_wide = 1 AND c.kind = 'public'
		WHERE om.deactivated_at IS NULL AND NOT ` + onlyGuest("om.user", "om.org") + `
			AND NOT ` + frontlineNow("om.user", "om.org")},
	{"ai.bot_user", "c.pk", `app_installations AS ai
			JOIN conversations AS c ON c.org = ai.org AND c.kind = 'public'
		WHERE ai.uninstalled_at IS NULL AND (ai.workspace IS NULL OR c.org_wide = 1
			OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ai.workspace))`},
}

// readableSet is the conversations a person reads, a query of their numbers
// with the person's number at viewer.
func readableSet(viewer string) string {
	ways := []string{}
	for _, way := range readWays {
		ways = append(ways, `SELECT `+way.conversation+` FROM `+way.rows+` AND `+way.reader+` = `+viewer)
	}
	return strings.Join(ways, `
		UNION `)
}

// readersSet is who reads a conversation, a query of their numbers with the
// conversation's number at conversation.
func readersSet(conversation string) string {
	ways := []string{}
	for _, way := range readWays {
		ways = append(ways, `SELECT `+way.reader+` FROM `+way.rows+` AND `+way.conversation+` = `+conversation)
	}
	return strings.Join(ways, `
		UNION `)
}

// readableCheck is the rule said of one conversation (its row at
// c): whether the person at viewer reads it, each of the ways a
// look-up by key, so finding a conversation costs the same however many
// there are.
func readableCheck(viewer string) string {
	return `(EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = ` + viewer + `)
		OR (c.kind = 'public' AND EXISTS (SELECT 1 FROM conversation_workspaces AS cw
			JOIN workspace_members AS wm ON wm.workspace = cw.workspace AND wm.user = ` + viewer + `
			WHERE cw.conversation = c.pk AND wm.left_at IS NULL AND wm.role IN ('primary_owner', 'owner', 'admin', 'member'))
			AND NOT ` + frontlineNow(viewer, "c.org") + `)
		OR (c.kind = 'public' AND c.org_wide = 1 AND EXISTS (SELECT 1 FROM org_members AS om
			WHERE om.org = c.org AND om.user = ` + viewer + ` AND om.deactivated_at IS NULL AND NOT ` + onlyGuest("om.user", "om.org") + `
				AND NOT ` + frontlineNow("om.user", "om.org") + `))
		OR (c.kind = 'public' AND EXISTS (SELECT 1 FROM app_installations AS ai
			WHERE ai.bot_user = ` + viewer + ` AND ai.org = c.org AND ai.uninstalled_at IS NULL AND (ai.workspace IS NULL OR c.org_wide = 1
				OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ai.workspace)))))`
}

// Readers are the accounts of everyone who reads a conversation now, each
// once: whom it is told that it was made, renamed, moved or put away.
func (store *Store) Readers(ctx context.Context, conversation int64) ([]string, error) {
	return store.accounts(ctx, `SELECT account_id FROM users WHERE account_id IS NOT NULL AND pk IN (`+readersSet("?1")+`)`, conversation)
}

// ReadersOf are, for each of some conversations by its ID, the accounts of
// everyone who reads it now; one that isn't here has none.
func (store *Store) ReadersOf(ctx context.Context, ids []string) (map[string]map[string]bool, error) {
	readers := map[string]map[string]bool{}
	for _, id := range ids {
		conversation, err := store.ConversationPK(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		accounts, err := store.Readers(ctx, conversation)
		if err != nil {
			return nil, err
		}
		readers[id] = make(map[string]bool, len(accounts))
		for _, account := range accounts {
			readers[id][account] = true
		}
	}
	return readers, nil
}

// Reads are those of some conversations, by their IDs, a person or a bot
// reads, as the file is read. One that isn't here is none of them.
func (store *Store) Reads(ctx context.Context, viewer int64, ids []string) (map[string]bool, error) {
	asked, err := json.Marshal(append([]string{}, ids...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.id FROM conversations AS c
		WHERE c.id IN (SELECT value FROM json_each(?2)) AND `+store.readableHere("?1"), viewer, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	read := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		read[id] = true
	}
	return read, rows.Err()
}
