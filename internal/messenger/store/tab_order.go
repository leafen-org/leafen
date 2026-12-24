package store

// stepTabsOrdered keeps whether a conversation's people put its tabs in an
// order of their own (conversations.tabs.reorder). Till they do, the screens
// stand them as tabs come (messenger-web's menuOrder.ts); once they have, as
// they are kept, one added later last. Those moved before this was kept are
// told by what moving leaves: the first in its order at 0, or one standing
// before another that came earlier (a tab hidden goes last by itself).
const stepTabsOrdered = `
ALTER TABLE conversations ADD COLUMN tabs_ordered INTEGER NOT NULL DEFAULT 0;
UPDATE conversations SET tabs_ordered = 1 WHERE pk IN (
	SELECT conversation FROM conversation_tabs WHERE position = 0
	UNION
	SELECT a.conversation FROM conversation_tabs AS a JOIN conversation_tabs AS b ON b.conversation = a.conversation
		WHERE a.position < b.position AND a.created_at > b.created_at AND ifnull(a.hidden, 0) = 0 AND ifnull(b.hidden, 0) = 0
);
`
