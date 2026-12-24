package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// ChannelRules are who may do what in a channel, as the Web API's conversation
// prefs; nil says anyone.
type ChannelRules struct {
	Post   *Who `json:"who_can_post,omitempty"`
	Thread *Who `json:"can_thread,omitempty"`
	// Huddle, Here and Channel turn huddles, @here and @channel off there;
	// Tabs off leaves its tabs to those who manage it, and Guests off lets no
	// guest in.
	Huddle  *Switch `json:"can_huddle,omitempty"`
	Here    *Switch `json:"enable_at_here,omitempty"`
	Channel *Switch `json:"enable_at_channel,omitempty"`
	Tabs    *Switch `json:"can_change_tabs,omitempty"`
	Guests  *Switch `json:"guest_access,omitempty"`
	// Automated off has the workspace's automated messages say nothing there.
	Automated *Switch `json:"automated_messages,omitempty"`
	// What its members do themselves; off leaves it to those who manage it.
	Archive   *Switch `json:"can_archive,omitempty"`
	External  *Switch `json:"can_invite_external,omitempty"`
	Workflows *Switch `json:"can_manage_workflows,omitempty"`
	Purpose   *Switch `json:"can_set_purpose,omitempty"`
	Topic     *Switch `json:"can_set_topic,omitempty"`
}

// Of are its switches, by the names the prefs give them.
func (rules *ChannelRules) Of(name string) **Switch {
	return map[string]**Switch{"can_huddle": &rules.Huddle, "enable_at_here": &rules.Here, "enable_at_channel": &rules.Channel, "can_change_tabs": &rules.Tabs,
		"guest_access": &rules.Guests, "automated_messages": &rules.Automated, "can_archive": &rules.Archive, "can_invite_external": &rules.External,
		"can_manage_workflows": &rules.Workflows, "can_set_purpose": &rules.Purpose, "can_set_topic": &rules.Topic}[name]
}

// Who are the people a rule lets: kinds of them ("admin", "ra" for every
// full member), some by their IDs, some groups.
type Who struct {
	Type    []string `json:"type,omitempty"`
	User    []string `json:"user,omitempty"`
	Subteam []string `json:"subteam,omitempty"`
}

// Switch is something on or off.
type Switch struct {
	Enabled bool `json:"enabled"`
}

// RulesOfChannel are a channel's.
func (store *Store) RulesOfChannel(ctx context.Context, conversation int64) (ChannelRules, error) {
	rules, kept := ChannelRules{}, ""
	err := store.db.QueryRowContext(ctx, `SELECT prefs FROM conversations WHERE pk = ?`, conversation).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return rules, ErrNotFound
	} else if err != nil {
		return rules, err
	}
	return rules, json.Unmarshal([]byte(kept), &rules)
}

// SetChannelRules keeps a channel's.
func (w *Writer) SetChannelRules(conversation int64, rules ChannelRules) error {
	kept, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE conversations SET prefs = ? WHERE pk = ?`, string(kept), conversation)
	return err
}

// AnyChannel is an organization's channel whoever reads it, for who looks
// after them all.
func (store *Store) AnyChannel(ctx context.Context, viewer int64, org, id string) (Channel, error) {
	channel, err := scanChannel(store.db.QueryRowContext(ctx, `SELECT `+channelColumns+` FROM conversations AS c
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE c.id = ?2 AND c.org = ?3 AND c.kind IN ('public', 'private') AND c.erased_at IS NULL`, viewer, id, org).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return channel, ErrNotFound
	}
	return channel, err
}

// ChannelSearch is what channels are looked for: words in their names, their
// kinds ("public", "private"; "" both), archived ones alone (1) or not at
// all (-1), and those quiet since a time with at most some people.
type ChannelSearch struct {
	Words, Kind string
	// OrgWide keeps to the channels the whole organization shares; Shared,
	// to those shared with another server's organization.
	OrgWide, Shared bool
	Archived        int
	QuietSince      int64
	MostMembers     int
	// Sort is "name", "members", "created", "latest", "outside" (those from
	// other servers) or "managers", the most first when Down.
	Sort string
	Down bool
	// Workspaces keeps to the channels of some workspaces (those shared with
	// the whole organization, or placed nowhere, are in each); none, all.
	Workspaces []string
}

// channelOrders are what channels are put in order by.
var channelOrders = map[string]string{"name": "c.name", "created": "c.created_at", "latest": "ifnull(c.latest_ts, 0)", "members": "(SELECT count(*) FROM conversation_members WHERE conversation = c.pk)",
	"outside": outsideCount, "managers": managersCount}

// SearchChannels are an organization's channels, some after some, and how
// many there are in all.
func (store *Store) SearchChannels(ctx context.Context, viewer int64, org string, what ChannelSearch, after, limit int) ([]Channel, int, error) {
	where := `c.org = ?2 AND c.kind IN ('public', 'private') AND c.erased_at IS NULL AND (?3 = '' OR instr(c.name, ?3) > 0 OR lower(c.id) = ?3) AND (?4 = '' OR c.kind = ?4)
		AND (?5 = 0 OR (c.archived_at IS NOT NULL) = (?5 = 1)) AND (?6 = 0 OR ifnull(c.latest_ts, c.created_at * 1000000) < ?6)
		AND (?7 = 0 OR (SELECT count(*) FROM conversation_members WHERE conversation = c.pk) <= ?7) AND (?9 = 0 OR c.org_wide = 1)
		AND (?10 = 0 OR c.host_server IS NOT NULL OR EXISTS (SELECT 1 FROM connect_invites WHERE conversation = c.pk AND status = 'approved' AND direction = 'outgoing'))
		AND (?8 = '[]' OR c.org_wide = 1 OR NOT EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk)
			OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace IN (SELECT value FROM json_each(?8))))`
	places, err := json.Marshal(append([]string{}, what.Workspaces...))
	if err != nil {
		return nil, 0, err
	}
	args := []any{viewer, org, strings.ToLower(what.Words), what.Kind, what.Archived, what.QuietSince, what.MostMembers, string(places), what.OrgWide, what.Shared}
	count := 0
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM conversations AS c WHERE ?1 = ?1 AND `+where, args...).Scan(&count); err != nil {
		return nil, 0, err
	}
	order, ok := channelOrders[what.Sort]
	if !ok {
		order = channelOrders["name"]
	}
	if what.Down {
		order += " DESC"
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+channelColumns+` FROM conversations AS c
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		WHERE `+where+` ORDER BY `+order+`, c.pk LIMIT ?11 OFFSET ?12`, append(args, limit, after)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	channels := []Channel{}
	for rows.Next() {
		channel, err := scanChannel(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		channels = append(channels, channel)
	}
	return channels, count, rows.Err()
}

// MakePublic turns a private channel public.
func (w *Writer) MakePublic(conversation int64) error {
	_, err := w.exec(`UPDATE conversations SET kind = 'public' WHERE pk = ? AND kind = 'private'`, conversation)
	return err
}
