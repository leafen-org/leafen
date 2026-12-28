package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/datafiles"
)

// Scheduled backups are off until an administrator turns them on, and the
// band that suggests them over every page waits a week
// (scheduled_backup_suggestion.go). Where the server's person looks first or
// a lot comes in, it says so at once, with where they are turned on, and
// says nothing once they are on (2026-11-16: a server holding a company's
// pages and files ran with backups off, and nothing had told its person):
// the first run's setup screen and every start of the server, a Notion
// migration's one confirmation (its start's answer says it too, as a fact),
// and the server's settings (web: BackupOffLine).

// scheduledBackupsOff says whether scheduled backups are off on this server;
// a standby's are its primary's, which it follows.
func scheduledBackupsOff(app core.App) bool {
	stored, err := loadScheduledBackup(app)
	// dropped read: a warning only; unread, it isn't shown this time
	return err == nil && !stored.Enabled && !stored.StandbyEnabled
}

// serverHeld is what people keep on the server, all its services' together,
// and the names of those whose part couldn't be read this time.
type serverHeld struct {
	pages  int
	kinds  []datafiles.Held
	unread []string
	// beside is whether the services beside the pages hold any of it.
	beside bool
}

// serverHoldsTime is how long what the server holds is counted for; what isn't
// by then is said without a number.
const serverHoldsTime = 10 * time.Second

// serverHolds is what the server holds now: its people's pages out of the
// trash, not each workspace's People database and its people's pages, which
// the server makes (workspaceArchiveTargetPageSQL), nor an import's pages
// still being made; the pages' files; and what each service beside the pages
// says its file holds, one that is off too (datafiles.Holding).
func serverHolds(app core.App) serverHeld {
	ctx, done := context.WithTimeout(context.Background(), serverHoldsTime)
	defer done()
	var held serverHeld
	files := 0
	if _, err := queryRow(app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[in_trash]] = FALSE
			AND [[page]].[[notion_import_staging]] = FALSE AND `+workspaceArchiveTargetPageSQL("[[page]]")+`),
		(SELECT COUNT(*) FROM {{leafen_files}})`).WithContext(ctx), &held.pages, &files); err != nil {
		app.Logger().Warn("Couldn't count the server's pages and files.", "error", err)
		held.unread = append(held.unread, "page")
	}
	held.kinds = datafiles.Together(held.kinds, datafiles.Held{One: "page", Many: "pages", Count: held.pages})
	services, unread := datafiles.Holding(ctx, app.DataDir())
	held.beside = len(services) > 0
	for _, kind := range append([]datafiles.Held{{One: "file", Many: "files", Count: files}}, services...) {
		held.kinds = datafiles.Together(held.kinds, kind)
	}
	for _, one := range unread {
		app.Logger().Warn("Couldn't count what a service holds.", "service", one.Service, "error", one.Err)
		held.unread = append(held.unread, one.Service)
	}
	return held
}

// words is what the server holds ("3 pages, 12 messages and 1 file"), "" for
// nothing; what couldn't be counted is named by whose it is ("messenger data").
func (held serverHeld) words() string {
	var parts []string
	for _, kind := range held.kinds {
		switch {
		case kind.More:
			parts = append(parts, fmt.Sprintf("%d+ %s", kind.Count, kind.Many))
		case kind.Count == 1:
			parts = append(parts, "1 "+kind.One)
		default:
			parts = append(parts, fmt.Sprintf("%d %s", kind.Count, kind.Many))
		}
	}
	for _, service := range held.unread {
		parts = append(parts, service+" data")
	}
	if last := len(parts) - 1; last > 0 {
		return strings.Join(parts[:last], ", ") + " and " + parts[last]
	}
	return strings.Join(parts, "")
}

// one says whether it is a single thing, said as "is" and "it".
func (held serverHeld) one() bool {
	if len(held.kinds)+len(held.unread) != 1 {
		return false
	}
	return len(held.unread) == 1 || held.kinds[0].Count == 1 && !held.kinds[0].More
}

// warnBackupsOff says at the server's start that backups are off, for
// whoever runs it and reads its output (a NAS's container log among them).
// A new server, holding nothing yet, only says where they are turned on
// (2026-11-17: on a first Docker install its "0 pages and 0 files … a
// broken disk loses them" read as something gone wrong).
func warnBackupsOff(app core.App) {
	if !scheduledBackupsOff(app) {
		return
	}
	held := serverHolds(app)
	where := mcpScreen("", "serverAdmin", "serverBackups")
	holds := held.words()
	if holds == "" {
		message := "Scheduled backups are off; nobody keeps anything on this server yet. An administrator turns them on in " + where + "."
		app.Logger().Info(message)
		fmt.Println(message)
		return
	}
	are, them := "are", "them"
	if held.one() {
		are, them = "is", "it"
	}
	message := fmt.Sprintf("Scheduled backups are off: this server's %s %s on it alone, and a broken disk loses %s. "+
		"An administrator turns them on in %s.", holds, are, them, where)
	app.Logger().Warn(message)
	fmt.Println("Warning: " + message)
}

// notionMigrationBackupsOffLine is what a Notion migration's one
// confirmation says while backups are off, "" once they are on: what is left
// to do is a line to the person with the recommendation, in the one question,
// and whoever administers the server turns them on in the screen, which takes
// the place and its keys. The move doesn't wait for it.
func notionMigrationBackupsOffLine(app core.App, personID string) string {
	facts := notionMigrationBackupsOffFacts(app, personID)
	if facts == "" {
		return ""
	}
	// Said as facts and what is left to do, as every answer is (mcp_answer_rule.go).
	return facts + " Left to do, in the one question: that, with the recommendation to turn them on first. The move runs either way."
}

// notionMigrationBackupsOffFacts is that scheduled backups are off on this
// server, what it holds on it alone and who turns them on where, "" once they
// are on.
func notionMigrationBackupsOffFacts(app core.App, personID string) string {
	alone := notionMigrationBackupsOffAlone(app)
	if alone == "" {
		return ""
	}
	screen := mcpScreen(mcpScreenLanguage(app, personID), "serverAdmin", "serverBackups")
	who := "the person turns them on in " + screen
	// dropped read: words only; unread, the line names the administrator, the narrower way
	if administrator, err := isAdministrator(app, personID); err != nil || !administrator {
		who = "the server's administrator turns them on in " + screen + ", at the person's word"
	}
	return fmt.Sprintf("%s; %s, choosing the place and entering its keys there — the screen takes them, not a conversation.", alone, who)
}

// notionMigrationBackupsOffAlone is that scheduled backups are off on this
// server and what it holds on it alone, "" once they are on: the start's
// answer says it as the fact the one question carries whole (confirm.backups).
func notionMigrationBackupsOffAlone(app core.App) string {
	if !scheduledBackupsOff(app) {
		return ""
	}
	alone := "everything this move brings will be on it alone, and a broken disk loses it"
	if holds := serverHolds(app).words(); holds != "" {
		alone = "its " + holds + ", and everything this move brings, are on it alone, and a broken disk loses them"
	}
	return "Scheduled backups are off on this server: " + alone
}

// notionMigrationStartNoted puts that backups are off before a started
// migration's next step, as a fact: the start's answer comes while the
// agent's turn goes on, and the one question carries it to the person
// (notion_migration_person_lines.go).
type notionMigrationStartNoted struct {
	app core.App
}

func (noted notionMigrationStartNoted) with(result *mcp.CallToolResult, output leafenMCPNotionMigrationOutput, err error) (
	*mcp.CallToolResult, leafenMCPNotionMigrationOutput, error) {
	if err != nil || output.Migration.ID == "" {
		return result, output, err
	}
	if alone := notionMigrationBackupsOffAlone(noted.app); alone != "" {
		output.Next = alone + ". The one question says it, with the recommendation to turn them on first (confirm.backups); the move runs either way. " + output.Next
	}
	return result, output, err
}
