package app

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A cancel that comes too late is refused 409 under its route's own code,
// and every route that refuses one says it the same way, here: why it can't
// be stopped now, about how long it still takes, and what to do once it is
// done. Too late is one of two things. The job is in its last step, which is
// never cut part way — a Notion import whose pages already show, an import
// tidying up after its pages are in place — so what it brought isn't left
// half set up; it ends by itself, soon. Or the job ended before the cancel
// came — finished, or stopped by a failure — and there is nothing left to
// stop. Told only "can't be canceled", a person pressed again and an agent
// asked its person what was wrong.
//
// The routes, each with its own code (the screen and scripts read those):
// a Notion import (cancelNotionImportJob, LEAFEN_JOB_CANCEL_UNAVAILABLE),
// a file or Markdown import (cancelWorkspaceImport,
// LEAFEN_WORKSPACE_IMPORT_STATE_INVALID), an export (cancelWorkspaceExport,
// LEAFEN_JOB_CANCEL_UNAVAILABLE), a backup (controlAdministratorBackup,
// LEAFEN_ADMINISTRATOR_BACKUP_CANCEL_UNAVAILABLE) and any other operation
// (cancelJob, LEAFEN_JOB_CANCEL_UNAVAILABLE). An agent's leafen_call reads
// these words as they are.

// jobCancelLate is a cancel that came too late, as its route knows it.
type jobCancelLate struct {
	// noun names the job: "Notion import", "import", "export", "backup", "operation".
	noun string
	// finishing: in its last step; otherwise it ended, as ended says
	// (a durable job's status).
	finishing bool
	ended     string
	// doing is what its last step does, after "it is ".
	doing string
	// minutesLeft is what its progress reckons it still takes: 0 a few
	// moments, -1 unknown.
	minutesLeft int
	// after is what to do once it is done, a sentence or two of its own.
	after string
}

// refuseJobCancel answers a cancel that came too late.
func refuseJobCancel(event *core.RequestEvent, code string, late jobCancelLate) error {
	return apiError(event, http.StatusConflict, code, late.message())
}

// message is the refusal's words: why, how long, what then.
func (late jobCancelLate) message() string {
	words := []string{}
	if late.finishing {
		words = append(words, fmt.Sprintf("This %s can't be canceled any more: it is %s. Stopped part way, it "+
			"would leave what it brought half set up, so it is let finish.", late.noun, late.doing))
		switch {
		case late.minutesLeft > 0:
			words = append(words, "It ends by itself in about "+jobMinutesWords(late.minutesLeft)+".")
		case late.minutesLeft == 0:
			words = append(words, "It ends by itself in a few moments.")
		default:
			words = append(words, "It ends by itself; its progress shows how far it is.")
		}
	} else {
		words = append(words, fmt.Sprintf("This %s %s, so there is nothing left to cancel.", late.noun, jobEndedWords(late.ended)))
	}
	if after := strings.TrimSpace(late.after); after != "" {
		words = append(words, after)
	}
	return strings.Join(words, " ")
}

// jobEndedWords says how a job ended, after its name.
func jobEndedWords(status string) string {
	switch status {
	case durableJobStatusCompleted:
		return "has already finished"
	case durableJobStatusFailed:
		return "has already stopped, as it failed"
	case durableJobStatusCanceled:
		return "was already canceled"
	}
	return "has already ended"
}

// jobMinutesWords says a time in minutes, in hours and minutes past an hour.
func jobMinutesWords(minutes int) string {
	unit := func(count int, one string) string {
		if count == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", count, one)
	}
	hours, rest := minutes/60, minutes%60
	switch {
	case hours == 0:
		return unit(rest, "minute")
	case rest == 0:
		return unit(hours, "hour")
	}
	return unit(hours, "hour") + " " + unit(rest, "minute")
}

// notionImportLateCancel is a Notion import's cancel that came too late:
// finishing once its pages show, the time its progress reckons left
// (notionImportResponseFor); ended otherwise.
func notionImportLateCancel(event *core.RequestEvent, app core.App, jobID, owner, workspaceID string, finishing bool, status string) jobCancelLate {
	late := jobCancelLate{noun: "Notion import", finishing: finishing, ended: status, minutesLeft: -1}
	if !finishing {
		late.after = "Import → Completed opens what it brought."
		if status == durableJobStatusFailed {
			late.after = "It stopped before finishing; Import says why and offers to go on from where it stopped."
		}
		return late
	}
	late.doing = "in its last step, finishing the pages that already show in the workspace — their links, the moves its " +
		"plan asks for, the people it names, and its report"
	// dropped read: the time left only; unread, the refusal says its progress shows it
	if job, err := notionImportResponseFor(event.Request.Context(), app, jobID, owner, workspaceID); err == nil &&
		job.Progress != nil && job.Progress.MinutesLeft > 0 {
		late.minutesLeft = job.Progress.MinutesLeft
	}
	late.after = "Once it ends, Import → Completed opens its top pages: move them to the trash if you don't want what it " +
		"brought, or keep them and import the changes again later."
	return late
}

// workspaceImportLateCancel is a file or Markdown import's cancel that came
// too late: finishing while it tidies up after what it brought is in place
// (its publish cleanup), ended otherwise. What it brought into a page that
// was there — a Markdown replace or append — is taken back through that
// page's version history, rows it joined to a database are deleted, and the
// page anything else made goes to the trash.
func workspaceImportLateCancel(payload workspaceImportJobPayload, finishing bool, status string) jobCancelLate {
	into := workspaceImportInto(payload)
	late := jobCancelLate{noun: "import", finishing: finishing, ended: status}
	// A moved workspace's history and who could open what go in then, which
	// may take a while; anything else only lets go of the files it read.
	if payload.History != nil && !payload.History.Done || payload.MoveAccess != nil && !payload.MoveAccess.Applied {
		late.minutesLeft = -1
	}
	takeBack := "move the page it made to the trash if you don't want it (Import → Completed opens it)."
	switch into {
	case "database":
		takeBack = "delete the rows it added to the database if you don't want them."
	case "page":
		takeBack = "take it back from that page's version history if you don't want it."
	}
	switch {
	case finishing && into == "database":
		late.doing = "tidying up after itself, with the rows it brought already in the database"
	case finishing && into == "page":
		late.doing = "tidying up after itself, with what it brought already in the page"
	case finishing:
		late.doing = "tidying up after itself, with the pages it brought already in place"
	case status == durableJobStatusCompleted:
		late.after = "What it brought is in place: " + takeBack
		return late
	default:
		late.after = "It stopped before finishing; Import → Completed says why and what it left."
		return late
	}
	late.after = "Once it ends, " + takeBack
	return late
}
