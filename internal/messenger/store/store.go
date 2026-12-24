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
	"errors"
	"fmt"
	"strconv"
	"time"

	"leafen.org/leafen/internal/datafiles"
	_ "modernc.org/sqlite"

	"leafen.org/leafen/internal/messenger/guard"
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
	// onLook hears that a kept write left a file to look over (OnLook).
	onLook func()
	// within are the workspaces the file is read from (Within), as an SQL
	// list of their quoted IDs; "" for all.
	within string
	// opened says when the file was opened, which MembersVersion begins
	// with: a file put in its place is opened anew.
	opened string
	// secrets open and seal its secrets (sealed.go).
	secrets *secrets
	// turn is held by the one write that has the file (turns.go).
	turn chan struct{}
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
	{103, "the company's groups, and the workspaces and channels they are connected to", stepIdPGroups},
	{104, "canvases and lists their owners alone share", stepOwnerShares},
	{105, "reactions on a canvas's sections", stepCanvasReactions},
	{106, "files and canvases looked over by the rules on leaks", stepFilesLookedOver},
	{107, "workflows apps bring, by what starts each, and the accounts people gave them", stepAppWorkflows + stepExternalAuths},
	{sealedVersion, "secrets encrypted with the server's key", stepSealed},
	{109, "a person's messages by the ID their screen gave each, so one sent twice stands once", stepSentOnce},
	{110, "whom an invitation by name to another organization is for", stepInvitees},
	{111, "who may comment on a canvas they read, and who opened a canvas or a list", stepCanvasComments},
	{112, "people found by what the standard profile fields say", stepStandardSearched},
	{113, "the links kept by the Web API, in a folder at their conversation's top", stepBookmarkFolders},
	{114, "the photo people of other organizations are shown", stepOutsidePhoto},
	{115, "the code, variables and console of the apps whose functions run on the server", stepHosted},
	{116, "whether people of other organizations run each workflow, what their servers let them run, and runs of other servers' with people here", stepOutsideWorkflows},
	{118, "the other names of people of other servers, and the workflows of other servers at a shared channel's top", stepRemoteNames + stepFeaturedElsewhere},
	{120, "what a data loss prevention rule that warns says", stepDLPNotice},
	{121, "how much each import has brought, counted as it is brought, and which import brought each message, file and conversation", stepImportCounts + stepImportBrought},
	{124, "the thread a huddle began in", stepHuddleThreads},
	{129, "the workspaces an app installed over a whole organization is added to", stepAppTeams},
	{134, "whether a person's yes to an app installs it over their whole organization, and the workspaces they chose", stepGrantOrg},
	{136, "what people hear of a list's items, the changes made to their fields, and the item a to-do of a list is about", stepListItemNotes},
	{137, "a conversation's bookmarked workflows apart from those it features in its message box", stepWorkflowBookmarks},
	{144, "a count of the changes of who is a member of each workspace, kept as they are written", stepMembersVersion},
	{145, "a person found by their email at once", stepEmailIndex},
	{146, "files in the order they last changed", stepFilesUpdated},
	{147, "a canvas's version keeps what it gained since the one before, beside one kept whole", stepCanvasVersionParts},
	{148, "the messages and files an import brought that are still here, and its lines of canvases, each read from an index of their own", stepBroughtIndexes},
	{149, "an app's steps by when they ended, as its activity reads their ends a page at a time", stepFunctionRunsEnded},
	{150, "the names and families of apps' app-level tokens, and whether an app's missed events are tried again for a day", stepAppLevelTokenNames},
	{151, "what an app said of itself as an agent when it stopped being one, and the apps installed over an organization that each new workspace of it gets",
		stepKeptAgents + stepForNewTeams},
	{152, "the addresses an app's tokens may be used from", stepAppTokenIPs},
	{153, "what still named someone invited, now theirs who came by the invitation", stepInviteesClaimed},
	{154, "when apps' steps began and ended, to the microsecond, as their activity orders them", stepFunctionRunsToTheMicrosecond},
	{155, "how a conversation's reminder comes again and again", stepChannelRemindersRepeat},
	{156, "whether a conversation's people put its tabs in an order of their own", stepTabsOrdered},
	{157, "how a conversation reaches each kind of device, badges every message and has its threads followed, apart from the person's own settings", stepNoticesByConversation},
	{158, "what waits to be told an app, found by the app", stepDeliveriesByInstallation},
	{159, "the switch for the messenger's MCP server shown on for the apps that could use it already", stepMCPSwitchedOn},
	{160, "those whose invitations were revoked in the direct messages they were written to in", stepTakenBackInDMs},
	{161, "the files in what people say of a canvas or a list", stepCommentFiles},
	{162, "the files that stood in a canvas or a list, and those met in another server's", stepFilesStood},
	{163, "the files scheduled messages go with", stepScheduledFiles},
	{164, "the messages drafts and scheduled messages are to forward", stepWaitingForwards},
	{165, "items deleted from a list, kept a day for whoever deleted them to put back", stepListItemsGone},
	{166, "sections shared with others, as they were shared, and whom they let into their private channels", stepSharedSections},
	{167, "comments on canvases and lists to be made at a time", stepScheduledComments},
	{168, "how many replies each thread has, where some were deleted", stepReplyCounts},
	{169, "why a channel joined to Slack stopped, and how far Slack's was heard", stepBridgesStand},
	{170, "who an administrator said someone of a Slack export is, and the exports made of a workspace, with their files", stepImportsAgain},
	{171, "no description on workflows whose maker wrote none", stepNoDefaultAbout},
	{172, "no invitation left open to those taken out before they came", stepEndedInvitees},
	{173, "the places in channels of those taken out of a workspace, put aside until they are back", stepMembersAside},
}

// keptConnections is how many connections to the file stay open between
// uses. With Go's two, several people at once had new ones opened for them
// all the time, a write's while it had its turn and everyone else waited.
const keptConnections = 8

// Open opens the messenger's file at path as OpenWith does, without the key
// its secrets are sealed with: it keeps none and opens none.
func Open(ctx context.Context, path string) (*Store, error) {
	return OpenWith(ctx, path, Keys{})
}

// OpenWith opens the messenger's file at path, making it when it is missing,
// brings it up to the newest step, and seals with keys the secrets it holds
// from before they were sealed (sealing.go). Where the key can't be read they stay as
// they are and the server's log says why; the messenger opens all the same.
func OpenWith(ctx context.Context, path string, keys Keys) (*Store, error) {
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxIdleConns(keptConnections)
	store := &Store{db: db, opened: strconv.FormatInt(time.Now().UnixNano(), 36), secrets: &secrets{keys: keys}, turn: make(chan struct{}, 1)}
	if err := store.upgrade(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.sealLeft(ctx, path); errors.Is(err, ErrSealed) {
		guard.Failed("secrets kept as they were, unencrypted, until a start that can read the key", err)
	} else if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("messenger store: encrypting its secrets: %w", err)
	}
	if err := store.writeWhole(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("messenger store: %w", err)
	}
	return store, nil
}

// Close closes the file, once nothing asks it any more.
func (store *Store) Close() error {
	return datafiles.CloseDatabase(store.db)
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
	changed, err := tx.ExecContext(ctx, step.sql)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messenger_schema (version, name, applied_at) VALUES (?, ?, ?)`,
		step.version, step.name, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if what := countedSteps[step.version]; what != "" {
		if count, err := changed.RowsAffected(); err == nil && count > 0 {
			guard.Logged().Info("leafen messenger file upgraded", "step", step.version, "count", count, "of", what)
		}
	}
	return nil
}
