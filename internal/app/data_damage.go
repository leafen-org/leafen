package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/datafiles"
)

// A server checks its data files once, a minute after it starts and behind
// it (datafiles.Damaged), and a file found damaged is said where its
// administrators and their agents look — nowhere while all of them are whole:
// in the server's log as it is found, in Server admin → Restore and move and
// the band over the app (GET /admin/backups/schedule's damagedFiles, and its
// services' lines), and in the answers of an administrator's agent, inside
// them as Leafen's notes go (mcp_answer_notes.go). Each says which file it is,
// what the check found and the way back from a backup. The server serves on:
// what isn't in the damaged part opens and saves as before (2026-12-20: a
// server whose data.db two processes had damaged started without a word,
// took its upgrades, and only the pages in the damaged part failed).

const (
	dataDamageStoreKey = "leafen.dataDamage"
	// dataDamageCheckAfter is how long after the server starts its files are
	// checked: past the start's own reads, the first minute's
	// (sqlite_read_connections_kept.go).
	dataDamageCheckAfter = time.Minute
	// An agent is told of a damaged file at most this often.
	dataDamageAgentEvery = 12 * time.Hour
)

// startDataDamageCheck has the server's files checked behind it, once — or
// those of the services named, turned on since (service_turn_on.go), which a
// start left closed.
func startDataDamageCheck(app core.App, among ...string) {
	serverBackgroundOf(app).run("data files' check", func(ctx context.Context) {
		if !waitUnlessStopped(ctx, dataDamageCheckAfter) {
			return
		}
		began := time.Now()
		damaged, err := datafiles.Damaged(ctx, app.DataDir(), among...)
		if ctx.Err() != nil {
			return
		}
		// Seen in a server run with --dev alone: a server whose files are whole says nothing.
		app.Logger().Debug("The server's data files were checked", "took", time.Since(began).String(), "damaged", len(damaged))
		if err != nil {
			app.Logger().Warn("Some of the server's data files couldn't be checked", "error", err)
		}
		noteDataDamage(app, damaged)
		for _, damage := range damaged {
			said := dataDamageSaid(damage)
			app.Logger().Error(said, "file", damage.Name, "found", strings.Join(damage.Found, "; "))
			// For whoever runs the server and reads its output, a container's log among them.
			fmt.Println("Warning: " + said)
		}
	})
}

var dataDamageNoting sync.Mutex

// noteDataDamage keeps what a check found beside what another found of other files.
func noteDataDamage(app core.App, damaged []datafiles.Damage) {
	dataDamageNoting.Lock()
	defer dataDamageNoting.Unlock()
	for _, before := range dataDamageOf(app) {
		if !slices.ContainsFunc(damaged, func(each datafiles.Damage) bool { return each.Name == before.Name }) {
			damaged = append(damaged, before)
		}
	}
	app.Store().Set(dataDamageStoreKey, damaged)
}

// dataDamageOf is what the check found damaged, none before it has run.
func dataDamageOf(app core.App) []datafiles.Damage {
	damaged, _ := app.Store().Get(dataDamageStoreKey).([]datafiles.Damage)
	return damaged
}

// dataDamageSaid is what the log and an agent are told of a damaged file:
// which it is, what was found and the way back from a backup.
func dataDamageSaid(damage datafiles.Damage) string {
	found := ""
	if len(damage.Found) > 0 {
		found = ": SQLite's check of it found “" + damage.Found[0] + "”"
	}
	what := "What is in its damaged part fails to open or save; the rest of the server serves as before."
	switch damage.Service {
	case datafiles.Documents:
		return fmt.Sprintf("The server's data file %s, its accounts, settings and pages, is damaged%s. %s "+
			"The way back is a backup from before the damage: an administrator restores the server from it in Server admin → Restore and move.",
			damage.Name, found, what)
	case "":
		return fmt.Sprintf("The server's log database %s is damaged%s. It holds the server's request log and what the server notes for itself, "+
			"none of the pages or the services' data, and backups leave it out: with the server stopped, moving it out of the data folder has "+
			"the next start make a new, empty one.", damage.Name, found)
	}
	return fmt.Sprintf("The server's data file %s, %s's data, is damaged%s. %s The way back is a backup from before the damage: "+
		"an administrator puts %s's data alone back from it in Server admin → Restore and move, or with leafen restore-service %s "+
		"--input <backup> while the server is stopped.", damage.Name, damage.Service, found, what, damage.Service, damage.Service)
}

// projectDamagedFiles are the damaged files as Restore and move and the band
// read them; none while all are whole.
func projectDamagedFiles(app core.App) []administratorDamagedFile {
	damaged := dataDamageOf(app)
	if len(damaged) == 0 {
		return nil
	}
	files := make([]administratorDamagedFile, 0, len(damaged))
	for _, damage := range damaged {
		files = append(files, administratorDamagedFile{File: damage.Name, Service: damage.Service, Found: damage.Found})
	}
	return files
}

// serviceDamage is what the check found of a service's file, false for one
// it found whole or hasn't checked.
func serviceDamage(app core.App, service string) (string, bool) {
	for _, damage := range dataDamageOf(app) {
		if damage.Service == service {
			if len(damage.Found) == 0 {
				return "", true
			}
			return damage.Found[0], true
		}
	}
	return "", false
}

// mcpDataDamageInResponses adds to the answers of an administrator's agent,
// at most twice a day, that a file of the server's data is damaged and the way
// back, so the agent tells its person (2026-12-20: nothing said so). It holds
// leafen_call's answer of a tool it names too (mcpNamedTools), as the key's
// end does (mcpKeyEndInResponses).
func mcpDataDamageInResponses(app core.App) mcp.Middleware {
	told := sync.Map{}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			called, ok := result.(*mcp.CallToolResult)
			if err != nil || method != "tools/call" || !ok || called == nil {
				return result, err
			}
			damaged := dataDamageOf(app)
			if len(damaged) == 0 {
				return result, err
			}
			authority, authorityErr := mcpAuthorityFromContext(ctx)
			if authorityErr != nil {
				return result, err
			}
			now := time.Now()
			if last, seen := told.Load(authority.ConnectionID); seen && now.Sub(last.(time.Time)) < dataDamageAgentEvery {
				return result, err
			}
			// Whether the person administers the server is asked as often.
			told.Store(authority.ConnectionID, now)
			// dropped read: a notice only; unread, this answer goes without it and the next, past the wait, asks again
			if administrator, adminErr := isAdministrator(app, authority.owner()); adminErr != nil || !administrator {
				return result, err
			}
			said := make([]string, 0, len(damaged))
			for _, damage := range damaged {
				said = append(said, dataDamageSaid(damage))
			}
			notice := strings.Join(said, " ") + " Left to do: that to your person, who administers this server."
			mcpAnswerNote(called, mcpAnswerServerField, notice, "Leafen: "+notice)
			return result, err
		}
	}
}
