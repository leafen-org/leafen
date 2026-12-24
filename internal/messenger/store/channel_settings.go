package store

import (
	"context"
	"encoding/json"
	"slices"
)

// stepChannelSettings keeps when each channel's settings last changed, in
// Unix milliseconds, as the Web API's channels say (updated), and the names it
// had before (previous_names). A change to a setting — its name, kind, topic,
// description, archiving, sharing, rules, history kept, or its tabs — marks the
// time; what a channel holds (its messages, its members) doesn't. Those changed
// before are taken at the latest time known of them, and the names from the
// channel's renaming lines.
const stepChannelSettings = `
ALTER TABLE conversations ADD COLUMN updated_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE conversations ADD COLUMN previous_names TEXT NOT NULL DEFAULT '[]';
UPDATE conversations SET updated_ms = 1000 * max(created_at, ifnull(topic_at, 0), ifnull(purpose_at, 0), ifnull(archived_at, 0));
UPDATE conversations SET previous_names = (SELECT json_group_array(old) FROM (SELECT json_extract(m.metadata, '$.old_name') AS old
		FROM messages AS m WHERE m.conversation = conversations.pk AND m.subtype = 'channel_name' ORDER BY m.ts) WHERE old IS NOT NULL)
	WHERE name IS NOT NULL AND EXISTS (SELECT 1 FROM messages WHERE conversation = conversations.pk AND subtype = 'channel_name');
CREATE TRIGGER conversations_settings_changed AFTER UPDATE OF name, kind, topic, purpose, archived_at, org_wide, prefs, group_name,
	host_server, retention_messages_days, retention_files_days, is_general ON conversations
	WHEN old.name IS NOT new.name OR old.kind IS NOT new.kind OR old.topic IS NOT new.topic OR old.purpose IS NOT new.purpose
		OR old.archived_at IS NOT new.archived_at OR old.org_wide IS NOT new.org_wide OR old.prefs IS NOT new.prefs
		OR old.group_name IS NOT new.group_name OR old.host_server IS NOT new.host_server
		OR old.retention_messages_days IS NOT new.retention_messages_days OR old.retention_files_days IS NOT new.retention_files_days
		OR old.is_general IS NOT new.is_general
BEGIN UPDATE conversations SET updated_ms = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE pk = new.pk; END;
CREATE TRIGGER conversation_tabs_made AFTER INSERT ON conversation_tabs
BEGIN UPDATE conversations SET updated_ms = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE pk = new.conversation; END;
CREATE TRIGGER conversation_tabs_changed AFTER UPDATE ON conversation_tabs
BEGIN UPDATE conversations SET updated_ms = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE pk = new.conversation; END;
CREATE TRIGGER conversation_tabs_gone AFTER DELETE ON conversation_tabs
BEGIN UPDATE conversations SET updated_ms = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE pk = old.conversation; END;
`

// ChannelSettings are what a channel says of itself beside its name and
// words, as the Web API's conversation object: who set its topic and its
// description and when (Unix seconds; "" and 0 for nobody), when its settings
// last changed (Unix milliseconds), the names it had (the latest first), the
// organizations that took an invitation to share it and wait for approval here
// (by their team), whether an invitation to share it was ever made here, and
// who may post in it and in its threads where not everyone may (nil for
// everyone).
type ChannelSettings struct {
	TopicBy, PurposeBy   string
	TopicAt, PurposeAt   int64
	UpdatedMs            int64
	PreviousNames        []string
	PendingTeams         []string
	Invited              bool
	PostRule, ThreadRule *Who
	previous, pending    string
	postRule, threadRule string
}

const channelSettingsColumns = `ifnull((SELECT id FROM users WHERE pk = c.topic_by), ''), ifnull(c.topic_at, 0),
	ifnull((SELECT id FROM users WHERE pk = c.purpose_by), ''), ifnull(c.purpose_at, 0), max(c.updated_ms, c.created_at * 1000), c.previous_names,
	(SELECT json_group_array(external_team) FROM connect_invites
		WHERE conversation = c.pk AND direction = 'outgoing' AND status = 'accepted' AND external_team IS NOT NULL),
	EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND direction = 'outgoing'),
	ifnull(json_extract(c.prefs, '$.who_can_post'), ''), ifnull(json_extract(c.prefs, '$.can_thread'), '')`

// targets are where a read of channelSettingsColumns goes.
func (settings *ChannelSettings) targets() []any {
	return []any{&settings.TopicBy, &settings.TopicAt, &settings.PurposeBy, &settings.PurposeAt, &settings.UpdatedMs,
		&settings.previous, &settings.pending, &settings.Invited, &settings.postRule, &settings.threadRule}
}

// read makes what was read into the settings.
func (settings *ChannelSettings) read() error {
	if err := json.Unmarshal([]byte(settings.previous), &settings.PreviousNames); err != nil {
		return err
	}
	slices.Reverse(settings.PreviousNames)
	if err := json.Unmarshal([]byte(settings.pending), &settings.PendingTeams); err != nil {
		return err
	}
	for _, rule := range []struct {
		kept string
		to   **Who
	}{{settings.postRule, &settings.PostRule}, {settings.threadRule, &settings.ThreadRule}} {
		if rule.kept == "" {
			continue
		}
		*rule.to = &Who{}
		if err := json.Unmarshal([]byte(rule.kept), *rule.to); err != nil {
			return err
		}
	}
	return nil
}

// LatestMessages are the newest messages of some conversations, by
// conversation, without what they carry beside their words, and of those
// words the first letters alone: read so, a page of conversations holds as
// much as the lines it shows, whatever their messages carry.
func (store *Store) LatestMessages(ctx context.Context, conversations []int64, letters int) (map[int64]Stored, error) {
	ids, err := json.Marshal(conversations)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+previewColumns+` FROM conversations AS c
		JOIN messages AS m ON m.conversation = c.pk AND m.ts = c.latest_ts
		WHERE c.pk IN (SELECT value FROM json_each(?2))`, letters, string(ids))
	if err != nil {
		return nil, err
	}
	found, err := collect(rows)
	latest := make(map[int64]Stored, len(found))
	for _, message := range found {
		latest[message.Conversation] = message
	}
	return latest, err
}
