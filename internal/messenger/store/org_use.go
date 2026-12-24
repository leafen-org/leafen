package store

import (
	"context"
	"encoding/json"
)

// What an organization's analytics read beside its days' use: its clips,
// huddles, workflows and agents, from what the messenger keeps of each.

// InvitedToOrg is how many addresses wait on an invitation to any of an
// organization's workspaces, those of its people already left out.
func (store *Store) InvitedToOrg(ctx context.Context, org string) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(DISTINCT lower(i.email)) FROM workspaces AS w JOIN invites AS i ON i.workspace = w.id
		WHERE w.org = ?1 AND w.deleted_at IS NULL AND i.email != '' AND i.accepted_at IS NULL AND i.revoked_at IS NULL
			AND (i.expires_at IS NULL OR i.expires_at > unixepoch())
			AND NOT EXISTS (SELECT 1 FROM profiles AS p JOIN org_members AS om ON om.user = p.user AND om.org = p.org
				JOIN users AS u ON u.pk = p.user AND u.kind = 'person'
				WHERE p.org = ?1 AND lower(p.email) = lower(i.email) AND p.email != '' AND om.deactivated_at IS NULL)`, org).Scan(&count)
	return count, err
}

// ClipsMade are how many clips were recorded in an organization each day
// from one to another, both counted.
func (store *Store) ClipsMade(ctx context.Context, org string, from, to int64) (map[int64]int, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT created_at / 86400, count(*) FROM files
		WHERE org = ? AND created_at >= ? AND created_at < ? AND media != '' AND import_job IS NULL GROUP BY 1`, org, from*86400, (to+1)*86400)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]int{}
	for rows.Next() {
		var day int64
		var count int
		if err := rows.Scan(&day, &count); err != nil {
			return nil, err
		}
		found[day] = count
	}
	return found, rows.Err()
}

// HeldHuddle is a huddle that ended, and who was in it: each time someone
// came and left, by their number (0 for someone of another organization, by
// Guest).
type HeldHuddle struct {
	ID                             string
	Conversation, Started, Lasting int64
	Stays                          []HuddleStay
}

// HuddleStay is one time someone was in a huddle, in seconds.
type HuddleStay struct {
	User    int64
	Guest   string
	Lasting int64
}

// HuddlesHeld are an organization's huddles that began between two times
// (the first counted, the last not) and ended.
func (store *Store) HuddlesHeld(ctx context.Context, org string, from, to int64) ([]HeldHuddle, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.id, c.conversation, c.started_at, c.ended_at - c.started_at,
		ifnull(p.user, 0), ifnull(p.external_id, ''), ifnull(p.left_at, c.ended_at) - p.joined_at
		FROM calls AS c JOIN conversations AS co ON co.pk = c.conversation JOIN call_participants AS p ON p.call = c.id
		WHERE c.kind = 'huddle' AND c.started_at >= ? AND c.started_at < ? AND c.ended_at IS NOT NULL AND co.org = ?
		ORDER BY c.started_at, c.id`, from, to, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []HeldHuddle{}
	for rows.Next() {
		one, stay := HeldHuddle{}, HuddleStay{}
		if err := rows.Scan(&one.ID, &one.Conversation, &one.Started, &one.Lasting, &stay.User, &stay.Guest, &stay.Lasting); err != nil {
			return nil, err
		}
		if len(found) == 0 || found[len(found)-1].ID != one.ID {
			found = append(found, one)
		}
		last := &found[len(found)-1]
		last.Stays = append(last.Stays, stay)
	}
	return found, rows.Err()
}

// WorkflowUse is how a workflow ran over some days, among the runs still in
// its log: how many times, for how many people, and the last time.
type WorkflowUse struct {
	Runs, People int
	LastRun      int64
}

// OrgWorkflows are the workflows of an organization, the deleted ones too,
// by title.
func (store *Store) OrgWorkflows(ctx context.Context, org string) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.org = ? ORDER BY lower(w.title), w.id`, org)
}

// WorkflowsUse is each workflow's use between two times (the first counted,
// the last not), by its ID.
func (store *Store) WorkflowsUse(ctx context.Context, org string, from, to int64) (map[string]WorkflowUse, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT w.id, count(CASE WHEN r.started_at >= ?2 AND r.started_at < ?3 THEN 1 END),
		count(DISTINCT CASE WHEN r.started_at >= ?2 AND r.started_at < ?3 THEN r.started_by END), max(r.started_at)
		FROM workflows AS w JOIN workflow_runs AS r ON r.workflow = w.id WHERE w.org = ?1 GROUP BY w.id`, org, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]WorkflowUse{}
	for rows.Next() {
		id, one := "", WorkflowUse{}
		if err := rows.Scan(&id, &one.Runs, &one.People, &one.LastRun); err != nil {
			return nil, err
		}
		found[id] = one
	}
	return found, rows.Err()
}

// RunsStarted are how many runs of an organization's workflows each person
// started between two times, by their number.
func (store *Store) RunsStarted(ctx context.Context, org string, workspaces []string, from, to int64) (map[int64]int, error) {
	asked, err := json.Marshal(workspaces)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT r.started_by, count(*) FROM workflows AS w JOIN workflow_runs AS r ON r.workflow = w.id
		WHERE w.org = ? AND r.started_at >= ? AND r.started_at < ? AND r.started_by IS NOT NULL
			AND w.workspace IN (SELECT value FROM json_each(?)) GROUP BY r.started_by`, org, from, to, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]int{}
	for rows.Next() {
		var user int64
		var runs int
		if err := rows.Scan(&user, &runs); err != nil {
			return nil, err
		}
		found[user] = runs
	}
	return found, rows.Err()
}

// WorkflowManagers are who manages each of an organization's workflows, by
// its ID.
func (store *Store) WorkflowManagers(ctx context.Context, org string) (map[string][]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT p.workflow, p.user FROM workflows AS w JOIN workflow_people AS p ON p.workflow = w.id
		WHERE w.org = ? AND p.manages = 1`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string][]int64{}
	for rows.Next() {
		var id string
		var user int64
		if err := rows.Scan(&id, &user); err != nil {
			return nil, err
		}
		found[id] = append(found[id], user)
	}
	return found, rows.Err()
}

// BotDay is how many messages a bot wrote on a day in conversations of a
// kind.
type BotDay struct {
	Day   int64
	Kind  string
	Count int
}

// BotWrote are the messages a bot wrote between two times (the first
// counted, the last not, in millionths of a second), by day and kind.
func (store *Store) BotWrote(ctx context.Context, bot int64, from, to int64) ([]BotDay, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.ts / 86400000000, c.kind, count(*) FROM messages AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND m.ts >= ? AND m.ts < ? AND m.import_job IS NULL GROUP BY 1, 2`, bot, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []BotDay{}
	for rows.Next() {
		one := BotDay{}
		if err := rows.Scan(&one.Day, &one.Kind, &one.Count); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// WroteToBot are the people who wrote to a bot in their direct messages with
// it between two times, and the days they did.
func (store *Store) WroteToBot(ctx context.Context, bot int64, from, to int64) (map[int64][]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT m.user, m.ts / 86400000000 FROM conversation_members AS cm
		JOIN conversations AS c ON c.pk = cm.conversation AND c.kind = 'im'
		JOIN messages AS m ON m.conversation = c.pk JOIN users AS u ON u.pk = m.user AND u.kind = 'person'
		WHERE cm.user = ? AND m.ts >= ? AND m.ts < ?`, bot, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64][]int64{}
	for rows.Next() {
		var user, day int64
		if err := rows.Scan(&user, &day); err != nil {
			return nil, err
		}
		found[user] = append(found[user], day)
	}
	return found, rows.Err()
}

// WorkspacesMade are when each of an organization's workspaces was made
// (Unix seconds), by its ID.
func (store *Store) WorkspacesMade(ctx context.Context, org string) (map[string]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, created_at FROM workspaces WHERE org = ?`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]int64{}
	for rows.Next() {
		var id string
		var at int64
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		found[id] = at
	}
	return found, rows.Err()
}

// PublicChannels are how many public channels a workspace has that stand,
// its own alone and shared with other workspaces.
type PublicChannels struct{ Own, Shared int }

// PublicChannelsOf are the PublicChannels of each of an organization's
// workspaces, by its ID; one the whole organization has is each one's.
func (store *Store) PublicChannelsOf(ctx context.Context, org string) (map[string]PublicChannels, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT w.id, count(CASE WHEN NOT c.org_wide AND (SELECT count(*) FROM conversation_workspaces WHERE conversation = c.pk) < 2 THEN 1 END),
		count(c.pk) FROM workspaces AS w JOIN conversations AS c ON c.org = w.org AND c.kind = 'public' AND c.archived_at IS NULL AND c.erased_at IS NULL
			AND (c.org_wide OR EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk AND workspace = w.id))
		WHERE w.org = ? AND w.deleted_at IS NULL GROUP BY w.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]PublicChannels{}
	for rows.Next() {
		var id string
		one, all := PublicChannels{}, 0
		if err := rows.Scan(&id, &one.Own, &all); err != nil {
			return nil, err
		}
		one.Shared = all - one.Own
		found[id] = one
	}
	return found, rows.Err()
}

// ConversationNumbers are an organization's channels' numbers by their IDs.
func (store *Store) ConversationNumbers(ctx context.Context, org string) (map[string]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, pk FROM conversations WHERE org = ? AND kind IN ('public', 'private')`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]int64{}
	for rows.Next() {
		var id string
		var pk int64
		if err := rows.Scan(&id, &pk); err != nil {
			return nil, err
		}
		found[id] = pk
	}
	return found, rows.Err()
}
