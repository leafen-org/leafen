package store

import "strings"

// Within is the file as a call confined to one workspace of an organization
// reads it: an app's token is of the workspace the app was installed in, as
// Slack's workspace tokens are, so of what the person it acts for (or its
// bot) reads, it finds only what is placed there — a conversation of that
// workspace, one the whole organization shares, or one placed in none (a
// direct message, whose people alone are in it), as an app is told only what
// happens there. The one rule of which conversations someone reads
// (readableSet, readableCheck) keeps to it, so every way to a conversation,
// its messages and its files does. "" is the whole file, as it is.
func (store *Store) Within(workspace string) *Store {
	if workspace == "" || workspace == store.within {
		return store
	}
	view := *store
	view.within = workspace
	return &view
}

// placedWithin says that the conversation at alias is placed where the file
// is read within; "" when it is read whole.
func (store *Store) placedWithin(alias string) string {
	if store.within == "" {
		return ""
	}
	place := "'" + strings.ReplaceAll(store.within, "'", "''") + "'"
	return ` AND (` + alias + `.org_wide = 1
		OR NOT EXISTS (SELECT 1 FROM conversation_workspaces AS pw WHERE pw.conversation = ` + alias + `.pk)
		OR EXISTS (SELECT 1 FROM conversation_workspaces AS pw WHERE pw.conversation = ` + alias + `.pk AND pw.workspace = ` + place + `))`
}

// readableHere is readableCheck as the file is read: of the conversation at
// c, whether the person at viewer reads it from where the call is made.
func (store *Store) readableHere(viewer string) string {
	if store.within == "" {
		return readableCheck(viewer)
	}
	return `(` + readableCheck(viewer) + store.placedWithin("c") + `)`
}

// readableSetHere is readableSet as the file is read: the numbers of the
// conversations the person at viewer reads from where the call is made.
func (store *Store) readableSetHere(viewer string) string {
	if store.within == "" {
		return readableSet(viewer)
	}
	return `SELECT p.pk FROM conversations AS p WHERE p.pk IN (` + readableSet(viewer) + `)` + store.placedWithin("p")
}

// ownedHere says that the file at alias is the person's at viewer and, as the
// file is read, of where the call is made: one shared in, given to or the own
// one of no conversation, or of one placed there — a file is of where it
// reaches, as an app is told of it.
func (store *Store) ownedHere(viewer, alias string) string {
	owned := alias + `.user = ` + viewer
	if store.within == "" {
		return owned
	}
	reaches := `SELECT 1 FROM conversations AS c WHERE (c.pk = ` + alias + `.home
		OR c.pk IN (SELECT conversation FROM file_shares WHERE file = ` + alias + `.pk)
		OR c.pk IN (SELECT conversation FROM file_access WHERE file = ` + alias + `.pk AND conversation IS NOT NULL))`
	return `(` + owned + ` AND (NOT EXISTS (` + reaches + `) OR EXISTS (` + reaches + store.placedWithin("c") + `)))`
}
