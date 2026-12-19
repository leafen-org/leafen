// Package store keeps the messenger's data in a SQLite file of its own, in the
// server's data folder beside the documents' data.db: a long import or a big
// edit on the documents' side never holds up the chat, and a chat's endless
// history, its retention clean-up and its vacuum never hold up the documents.
// People are named only by their account's ID; a person who no longer exists
// reads as a deleted user, so no write ever has to span the two files.
//
// The file upgrades on its own, numbered steps, recorded in the file itself.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"leafen.org/leafen/internal/datafiles"
	_ "modernc.org/sqlite"
)

// FileName is the messenger's file in the server's data folder.
const FileName = "messenger.db"

// Store is the messenger's open file.
type Store struct {
	db *sql.DB
	// onActivity hears whose activity a kept write changed (OnActivity).
	onActivity func(users []int64)
	// onPush hears that a kept write's messages may notify people (OnPush).
	onPush func()
	// within is the one workspace the file is read from (Within), "" for all.
	within string
}

// step is one numbered upgrade of the file.
type step struct {
	version int
	name    string
	sql     string
}

// steps are the file's upgrades, in order; a released step never changes, a
// change is a new step. The messenger's whole data model came in together, the
// tables people use every day first and the rest empty beside them, so no
// later upgrade has to fit a missing table between those that hold data.
var steps = []step{
	{1, "meta", `
CREATE TABLE messenger_meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
) STRICT;
`},
	{2, "organizations and people", stepPeople},
	{3, "conversations", stepConversations},
	{4, "messages", stepMessages},
	{5, "files", stepFiles},
	{6, "search", stepSearch},
	{7, "apps and workflows", stepApps},
	{8, "canvases and lists", stepCanvases},
	{9, "calls and activity", stepActivity},
	{10, "compliance", stepCompliance},
	{11, "imports, bridges and other servers", stepConnect},
	{12, "real names", stepRealNames},
	{13, "sent places", stepSentPlaces},
	{14, "group names", stepGroupNames},
	{15, "temporary members", stepTemporaryMembers},
	{16, "section sorting and filters", stepSectionSettings},
	{17, "activity keys", stepActivityKeys},
	{18, "outboxes", stepOutboxes},
	{19, "link marks", stepLinkMarks},
	{20, "profiles", stepProfiles},
	{21, "scheduled statuses", stepStatuses},
	{22, "clips", stepClips},
	{23, "canvas documents", stepCanvasDocuments},
	{24, "reading by place", stepPlaces},
	{25, "notices kept with their messages", stepSpreads},
	{26, "list documents", stepListDocuments},
	{27, "workflow runs", stepWorkflowRuns},
	{28, "invitation words", stepInviteWords},
	{29, "comments where they stand", stepComments},
	{30, "apps whole", stepAppsWhole},
	{31, "huddles and their messages", stepHuddles},
	{32, "bridges to Slack", stepBridges},
	{33, "steps apps do", stepFunctions},
	{34, "channels deleted whole", stepChannelRules},
	{35, "what a rule hid", stepHiddenWords},
	{36, "each day's use", stepDailyUse},
	{37, "automated messages and channel prefixes", stepAutomated},
	{38, "messages written piece by piece", stepStreams},
	{39, "what was sent to apps let go", stepSentLetGo},
	{40, "when the off-hours status is looked at", stepOffHoursDue},
	{41, "what the clean-up lets go of, by where it was said", stepRetentionPlaces},
	{42, "writes find what they change by an index", stepWritesByIndex},
	{43, "administrators found by their role", stepRolesFound},
	{44, "what a hidden message had, whole", stepHiddenWhole},
	{45, "what form questions were called", stepAnswersNamed},
	{46, "what goes out, written down as it comes", stepOutbound},
	{47, "when a channel manager was made one", stepManagerSince},
	{48, "a to-do put off until a time", stepTodoSnoozed},
	{49, "private channels kept to some groups", stepAccessGroups},
	{50, "files anyone with their link reads", stepPublicFiles},
	{51, "who shared a message elsewhere", stepMessageShares},
	{52, "what a canvas's update lines told, and the tabs that tell none", stepCanvasSaid},
	{53, "what a picture shows, in words", stepFileAlt},
	{54, "what a workspace's retention keeps beyond its messages", stepRetentionKept},
	{55, "whether a conversation's built-in tabs show", stepTabShown},
	{56, "reminders set for a whole conversation", stepChannelReminders},
	{57, "who a canvas named and was told", stepCanvasMentions},
	{58, "which app manages another", stepAppManagers},
	{59, "people's connections to apps' own services", stepAppConnections},
	{60, "an app's own picture", stepAppIcons},
	{61, "who may use an app its manager set it for", stepAppAccess},
	{62, "a code's PKCE challenge and nonce", stepOAuthPKCE},
	{63, "the key OpenID Connect tokens are signed with", stepOIDCKeys},
	{64, "who administrators let use an app, and where", stepAdminAppACL},
	{65, "how administrators set an app up as a connector", stepAdminAppConfig},
	{66, "agents' sessions and code channels", stepAgentSessions},
	{67, "the tabs agents set in code channels", stepAgentViews},
	{68, "the server's own key among other Leafen servers", stepServerIdentity},
	{69, "what a channel's invitation to another server travels with", stepConnectInvites},
	{70, "invitations administrators look at before they are sent", stepInviteRequests},
	{71, "invitations other servers send this one's people by name", stepIncomingInvites},
	{72, "the address this server last told the servers it knows", stepToldAddress},
	{73, "invitations to direct messages with another organization's person", stepDMInvites},
	{74, "the canvases of shared channels other servers keep", stepRemoteCanvases},
	{75, "which messages call on someone", stepCallMarks},
	{76, "frontline members, and whose access is paused", stepFrontline},
	{77, "the lines of who came and went, apart from what is unread", stepJoinLines},
	{78, "when lists made before last changed", stepListsChanged},
	{79, "copies of shared channels still coming", stepCopiesComing},
	{80, "the conversations a file is a tab of", stepTabFiles},
	{81, "what each person last came from", stepLatestClients},
	{82, "when another server's organization was last cut off", stepCutAt},
	{83, "the note an invitation to another organization carries", stepInviteNotes},
	{84, "the moments of cuts and invitations in milliseconds, and copies archived before frozen", stepCutMoments + stepFrozenCopies},
	{85, "how each person says their name, recorded", stepNameRecordings},
	{86, "the keys the records let go of, for the large-file folder's clean-up", stepReleasedKeys},
	{87, "how many came in by a workspace's invitation link", stepInviteLinkUses},
	{88, "why an app's step failed, and its steps by the app", stepFunctionOutcomes},
	{91, "the file a to-do is of", stepTodoFiles},
	{92, "a link of each person's who invites, and whether its maker hears of who comes in by it", stepInviteLinkOwners},
	{93, "until when a guest an invitation lets in stays one, and where a request was told", stepInviteGuestTime},
	{94, "where each profile field shows and who fills it, and the standard ones", stepProfileLayout},
	{98, "a channel's link to other organizations anyone may take for a while, its secret kept as a hash", stepShareLinks},
	{101, "when each channel's settings last changed, and the names it had", stepChannelSettings},
	{102, "the answers to the welcome questions no longer asked, taken away", stepWelcomeAnswersGone},
}

// Open opens the messenger's file at path, making it when it is missing, and
// brings it up to the newest step.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	store := &Store{db: db}
	if err := store.upgrade(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close closes the file.
func (store *Store) Close() error {
	return store.db.Close()
}

// Newest is the newest step this program knows, as the server's data files
// record it for each service's file.
func Newest() int {
	return steps[len(steps)-1].version
}

// FileVersion is the step the file behind db holds, 0 for a file without
// any — as the server's data files read it before an upgrade, over a
// connection of their own.
func FileVersion(ctx context.Context, db *sql.DB) (int, error) {
	var tables int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'messenger_schema'`).Scan(&tables); err != nil {
		return 0, err
	}
	if tables == 0 {
		return 0, nil
	}
	var version int
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM messenger_schema`).Scan(&version)
	return version, err
}

// Version is the newest step the file has.
func (store *Store) Version(ctx context.Context) (int, error) {
	return FileVersion(ctx, store.db)
}

// upgrade applies the steps the file lacks, each in its own transaction.
func (store *Store) upgrade(ctx context.Context) error {
	if _, err := store.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS messenger_schema (
	version INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL
) STRICT`); err != nil {
		return fmt.Errorf("messenger store: %w", err)
	}
	have, err := store.Version(ctx)
	if err != nil {
		return fmt.Errorf("messenger store: %w", err)
	}
	if newest := Newest(); have > newest {
		return fmt.Errorf("messenger store: the file is at step %d, newer than this program's %d", have, newest)
	}
	for _, step := range steps {
		if step.version <= have {
			continue
		}
		if err := store.apply(ctx, step); err != nil {
			return fmt.Errorf("messenger store: step %d (%s): %w", step.version, step.name, err)
		}
	}
	return nil
}

func (store *Store) apply(ctx context.Context, step step) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, step.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messenger_schema (version, name, applied_at) VALUES (?, ?, ?)`,
		step.version, step.name, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}
