package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A private page a person's screen makes from the sidebar's "새로 › 페이지", or from
// its "새 페이지" shortcut, is a draft until something is put in it. It is a page
// like any other — at its address, in the room its readers share, in the
// private pages of its maker's every screen — but no one else's list names it:
// search leaves it out, an agent's lists don't name it, and the workspace's
// activity tells of it only once it is kept. Something put in it keeps it:
// words in its title or body, an icon, a cover, a page, a database or a file
// inside it, a comment, a reaction, sharing, a favorite, a lock: what its body
// takes, or its title, icon or cover, as it reaches the server from any screen
// of its maker's (keepPageDraftPutIn), the rest as the screen that made it
// keeps or leaves it. Left by its maker's screen as it was made, once what was
// done there reached the server, it goes — never a page anything was put in.
// The server never lets go of a draft on its own: what it holds of one is only
// what has reached it, and the screen that made it may hold more, unsent —
// written while away from the server, or while the server was off. So may any
// other screen of its maker's that opened it, on another sign-in — another
// device, gone away from the server while it writes there: a draft open on a
// second sign-in that its maker leaves as made goes to the trash, for the
// trash's 30 days, as a page anyone puts there, never for good at once. A draft
// in the trash stays one until it is restored, and still takes its maker's
// writes (pageTrashHoldsOff): what that other screen wrote away from the server
// reaches it there as the screen comes back, to be seen once it is restored;
// its screens show it in the trash, read-only, all the same. A draft its making
// screen never left (its tab closed, its device away) is kept a day on, as a
// page made before a reload is.
//
// A key's call never makes a draft: a page an agent, an app or the API makes
// is kept as it is made.

// pageDraftLeftAfter is how long a draft no one left nor kept waits, unopened,
// before it is kept as a page.
const pageDraftLeftAfter = 24 * time.Hour

// pageDraftAsker says whether a request comes from a person's own screen,
// which alone makes drafts.
func pageDraftAsker(event *core.RequestEvent) bool {
	if _, keyed := userKeyOf(event); keyed {
		return false
	}
	_, internal := event.Request.Context().Value(userKeyInternalContextKey{}).(userKeyAuthority)
	return !internal
}

// recordPageDraft marks a page just made as a draft when its making asked
// for one and it is a private page made empty; it says whether it did.
func recordPageDraft(app core.App, page *core.Record, principalID string, input pageCreationAdmissionInput, at int64) (bool, error) {
	if !input.Draft || input.ParentID != "" || input.TeamspaceID != "" || input.AwaitsRow != "" || input.AnchorBlockID != "" ||
		input.Kind == pageKindDatabase || input.Imported || strings.TrimSpace(input.Title) != "" || input.Content != "" {
		return false, nil
	}
	_, err := app.DB().Insert(pageDraftsTable, dbx.Params{
		"page_id": page.Id, "made_by": principalID, "made_at": at, "opened_in": input.DraftIn,
	}).Execute()
	return err == nil, err
}

// pageIsDraft says whether a page is still a draft; one that can't be read
// counts as none, as a list that can't ask names it.
func pageIsDraft(app core.App, pageID string) bool {
	var drafts int
	query := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}`).Bind(dbx.Params{"id": pageID})
	_ = query.Row(&drafts) // dropped read: a listing only; unread, the page is named as any page
	return drafts > 0
}

type storedPageDraft struct {
	MadeBy   string `db:"made_by"`
	MadeAt   int64  `db:"made_at"`
	OpenedIn string `db:"opened_in"`
}

// pageDraftOpenedElsewhere is a draft's opened_in once a second sign-in opened it.
const pageDraftOpenedElsewhere = "*"

// notePageDraftOpened notes a page opened on a sign-in — its room joined, or
// its body read to be edited — when it is a draft: the draft's first sign-in
// is kept, and a second one marks it open elsewhere, a screen the server
// can't see the writing of once it is away. A sign-in not known (empty) notes
// nothing. It reads the draft alone, writing only for a draft a new sign-in
// opens.
func notePageDraftOpened(app core.App, pageID, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[opened_in]] FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Column(&held); err != nil || len(held) == 0 {
		return err
	}
	if held[0] == sessionID || held[0] == pageDraftOpenedElsewhere {
		return nil
	}
	// Judged again as it is written, another sign-in's note having come between.
	_, err := app.DB().NewQuery(`UPDATE {{leafen_page_drafts}} SET [[opened_in]] = CASE
			WHEN [[opened_in]] IN ('', {:session}) THEN {:session} ELSE {:elsewhere} END
		WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID, "session": sessionID, "elsewhere": pageDraftOpenedElsewhere}).Execute()
	return err
}

// pageTrashHoldsOff says whether the trash holds a person off a page's edits:
// the page is in it, or under a page there, and is no draft of theirs. A
// draft in the trash — left as made by one of their screens while another
// held it open, or put there by them before it was kept — takes its maker's
// writes all the same: their other screens may hold what they wrote in it
// away from the server, which reaches it as they come back, to be seen once
// it is restored, while it shows in the trash, read-only, as any page there
// does. Each place that holds a page in the trash off edits asks it: its
// room's text (ygo_access_recheck.go), its blocks and title
// (content_graph_mutation_owner.go), its title, icon and cover
// (page_trash_state.go).
func pageTrashHoldsOff(app core.App, pageID, actorID string) (bool, error) {
	trashed, err := pageInTrashPath(app, pageID)
	if err != nil || !trashed {
		return trashed, err
	}
	var drafts int
	err = app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id} AND [[made_by]] = {:actor}`).
		Bind(dbx.Params{"id": pageID, "actor": actorID}).Row(&drafts)
	return drafts == 0, err
}

// keepPageDraft makes a draft a page kept: no longer a draft, found by search
// and told in the workspace's activity as made when it was. It says whether
// the page was a draft kept. One in the trash stays a draft until it is
// restored, which keeps it (page_metadata_commit.go).
func keepPageDraft(app core.App, pageID string) (bool, error) {
	kept := false
	err := app.RunInTransaction(func(txApp core.App) error {
		draft := storedPageDraft{}
		err := txApp.DB().NewQuery(`DELETE FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:id} AND [[in_trash]])
			RETURNING [[made_by]], [[made_at]]`).
			Bind(dbx.Params{"id": pageID}).One(&draft)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		kept = true
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		if err := markSearchDirty(txApp, page); err != nil {
			return err
		}
		return recordWorkspacePageCreated(txApp, page, draft.MadeBy, draft.MadeAt)
	})
	return kept, err
}

// keepPageDraftPutIn keeps a draft as its body takes something, whichever
// screen put it there: its making tab keeps it at once by itself, but its
// maker's other device, another tab of theirs or an agent writes only to
// the body, which the server notes as an edit of the page
// (content_custodian_provenance.go) — so it is found by search, named by an
// agent's lists and told in the activity from then, not only once its
// making tab leaves it or a day on. It keeps a draft as leaving it would
// (pageDraftTouchedSQL): an empty line alone keeps none. A draft in the
// trash stays one until it is restored (keepPageDraft).
func keepPageDraftPutIn(app core.App, pageID string) error {
	var drafts, touched int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&drafts); err != nil || drafts == 0 {
		return err
	}
	if err := app.DB().NewQuery(pageDraftTouchedSQL).Bind(dbx.Params{"id": pageID}).Row(&touched); err != nil || touched == 0 {
		return err
	}
	_, err := keepPageDraft(app, pageID)
	return err
}

// pageDraftHoldings are what put in a page keeps it, by the table and the
// column naming the page, each with an index on it (migration 1009 adds the
// ones that had none).
var pageDraftHoldings = [][2]string{
	{"leafen_comments", "page_id"}, {"leafen_page_reactions", "page_id"}, {"leafen_page_permissions", "page_id"},
	{"leafen_public_share_links", "root_page_id"}, {"leafen_page_teamspace_roles", "page_id"}, {"leafen_page_favorites", "page_id"},
	{"leafen_database_containers", "page_id"}, {"leafen_file_references", "page_id"}, {"leafen_file_uploads", "page_id"},
	{"leafen_reminders", "page_id"}, {"leafen_page_share_access_pending", "page_id"}, {"leafen_page_invite_emails", "page_id"},
	{"leafen_access_requests", "page_id"}, {"leafen_page_history_bookmarks", "page_id"}, {"leafen_page_lock_records", "page_id"},
	{"leafen_view_links", "page_id"}, {"leafen_form_links", "page_id"}, {"leafen_app_data", "page_id"}, {"leafen_app_person_data", "page_id"},
	{"leafen_pages", "parent_id"},
}

// pageDraftTouchedSQL says whether anything was put in the page {:id}: a line
// holding anything, or any block but an empty line; words written, kept as
// they were or kept whole; anything of pageDraftHoldings. It reads indexes
// alone, the page's own rows in each, so a draft's leaving holds the server's
// one writer only as long as the page itself takes, however large the tables
// grow. A holding's second condition is the one its index keeps rows by
// (pageDraftHoldingIndexes): SQLite uses such an index only for a read that
// says it.
var pageDraftTouchedSQL = func() string {
	checks := []string{
		`EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]] = {:id}
			AND NOT ([[type]] = 'paragraph' AND [[parent_id]] = '' AND [[content]] IN ('', '{}')))`,
		`EXISTS (SELECT 1 FROM {{leafen_ygo_updates}} WHERE [[room]] = {:id})`,
		`EXISTS (SELECT 1 FROM {{leafen_ygo_documents}} WHERE [[room]] = {:id} AND [[snapshot_sequence]] > 0)`,
	}
	for _, holding := range pageDraftHoldings {
		checks = append(checks, `EXISTS (SELECT 1 FROM {{`+holding[0]+`}} WHERE [[`+holding[1]+`]] = {:id} AND [[`+holding[1]+`]] != '')`)
	}
	return `SELECT ` + strings.Join(checks, " OR ")
}()

// pageDraftUntouched says whether a draft is as its maker made it: in its
// place, edited by no one but its maker and by them in nothing — no title,
// icon, cover, lock or verification, no words in its body (words written and
// taken out again count as written), no line but empty ones, and nothing of
// pageDraftHoldings. Anything else, or anything that can't be read, keeps it.
func pageDraftUntouched(app core.App, page *core.Record, madeBy string) (bool, error) {
	spans := strings.TrimSpace(page.GetString("title_spans"))
	if page.GetBool("in_trash") || page.GetString("deletion_job_id") != "" || page.GetBool("notion_import_staging") ||
		page.GetString("parent_id") != "" || page.GetString("teamspace_id") != "" || page.GetString("kind") != pageKindPage ||
		page.GetBool("is_wiki") || page.GetString("created_by") != madeBy ||
		(page.GetString("last_edited_by") != "" && page.GetString("last_edited_by") != madeBy) ||
		page.GetInt("revision") != 0 || strings.TrimSpace(page.GetString("title")) != "" || (spans != "" && spans != "[]") ||
		page.GetString("content") != "" || page.GetString("icon") != "" || page.GetString("cover") != "" ||
		page.GetBool("is_locked") || page.GetString("verified_at") != "" {
		return false, nil
	}
	var touched int
	if err := app.DB().NewQuery(pageDraftTouchedSQL).Bind(dbx.Params{"id": page.Id}).Row(&touched); err != nil {
		return false, err
	}
	return touched == 0, nil
}

// leavePageDraft is a draft left by its maker's screen on the sign-in
// sessionID. One anything was put in is kept. One as made goes: open on no
// other sign-in, out of everyone's sight at once and for good at the
// deletions' next turn, never in the trash's list; open on another sign-in
// too, to the trash for its 30 days there, still a draft that takes what that
// other screen wrote away from the server as it comes back. It says what
// became of it: gone for good, or the moment it went to the trash. One no
// draft (kept already), or another person's, stays as it is.
func leavePageDraft(app core.App, actorID, ownerID, sessionID, pageID string) (string, pageDraftAnswer, error) {
	workspaceID, left := "", pageDraftAnswer{}
	err := app.RunInTransaction(func(txApp core.App) error {
		draft := storedPageDraft{}
		err := txApp.DB().NewQuery(`SELECT [[made_by]], [[made_at]], [[opened_in]] FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}`).
			Bind(dbx.Params{"id": pageID}).One(&draft)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if draft.MadeBy != actorID {
			return nil
		}
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		// One its maker put in the trash, or deleted for good, is theirs to
		// bring back: a draft until then (keepPageDraft).
		if page.GetBool("in_trash") || page.GetString("deletion_job_id") != "" {
			return nil
		}
		untouched, err := pageDraftUntouched(txApp, page, draft.MadeBy)
		if err != nil {
			return err
		}
		if !untouched {
			_, err := keepPageDraft(txApp, pageID)
			return err
		}
		workspaceID = page.GetString("workspace")
		applyPageTrashState(page, true, "")
		// Open on another sign-in, it may hold there what hasn't reached the
		// server yet — that screen away from it, or never seen by the one
		// leaving: it waits in the trash, a draft still, for what comes. Its
		// trash is a change of the page as any other's is, which a change
		// that screen kept from before it doesn't undo (page_metadata_state.go).
		if draft.OpenedIn != "" && draft.OpenedIn != sessionID {
			page.Set("revision", page.GetInt("revision")+1)
			if err := savePageKeepingLastEdit(txApp, page); err != nil {
				return err
			}
			if err := pageRecordTakesNextCursor(txApp, ownerID, pageID); err != nil {
				return err
			}
			left.TrashedAt = page.GetString("trashed_at")
			// Its screens open elsewhere show it in the trash.
			recheckCollaborationAccessAfterCommit(txApp)
			return nil
		}
		if err := savePageKeepingLastEdit(txApp, page); err != nil {
			return err
		}
		// Out of sight as a page deleted for good is, its 30 days over at once:
		// nothing was put in it.
		hold, _, err := holdPageForPermanentDeletion(txApp, clearingOwnWork{personAccessSubject(actorID)}, pageID, "draft-left:"+pageID)
		if err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_page_deletion_holds}} SET [[purge_at]] = [[held_at]] WHERE [[page_id]] = {:id}`).
			Bind(dbx.Params{"id": hold.PageID}).Execute(); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`DELETE FROM {{leafen_page_drafts}} WHERE [[page_id]] = {:id}`).Bind(dbx.Params{"id": pageID}).Execute()
		left.Gone = err == nil
		return err
	})
	if err != nil && !storageFailure(err) {
		// A deletion refused (a legal hold, a copy reading it) keeps the page.
		_, keepErr := keepPageDraft(app, pageID)
		return "", pageDraftAnswer{}, keepErr
	}
	return workspaceID, left, err
}

// keepUnleftPageDrafts keeps the drafts a day old that no one left nor kept
// and their makers haven't opened since, as pages like any other: their
// making screens never left them, and what those screens hold unsent of them
// comes to a page still there, however late they come back. One in the trash
// waits there, a draft, until it is restored or its 30 days end.
func keepUnleftPageDrafts(ctx context.Context, app core.App, now time.Time) error {
	before := now.Add(-pageDraftLeftAfter).UnixMilli()
	unleft := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[draft]].[[page_id]] FROM {{leafen_page_drafts}} [[draft]]
		WHERE [[draft]].[[made_at]] < {:before} AND NOT EXISTS (SELECT 1 FROM {{leafen_page_visits}} [[visit]]
			WHERE [[visit]].[[page_id]] = [[draft]].[[page_id]] AND [[visit]].[[visited_at]] >= {:before})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = [[draft]].[[page_id]] AND [[page]].[[in_trash]])
		ORDER BY [[draft]].[[made_at]] LIMIT 200
	`).Bind(dbx.Params{"before": before}).Column(&unleft); err != nil {
		return err
	}
	for _, pageID := range unleft {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := keepPageDraft(app, pageID); err != nil {
			return err
		}
	}
	return nil
}

func registerPageDraftRoutes(event *core.ServeEvent, rooms workspaceRoomInvalidator) {
	event.Router.POST(apiRoot+"/pages/{id}/draft/keep", answerPageDraft(rooms, false))
	event.Router.POST(apiRoot+"/pages/{id}/draft/leave", answerPageDraft(rooms, true))
	// Drafts their making screens never left are kept a day on, looked at the
	// start and every hour, behind both and stopped with the server
	// (server_background.go).
	sweep := func() {
		serverBackgroundOf(event.App).run("page drafts", func(ctx context.Context) {
			if err := keepUnleftPageDrafts(ctx, event.App, time.Now().UTC()); err != nil && !errors.Is(err, context.Canceled) {
				event.App.Logger().Warn("page drafts: couldn't keep drafts a day old", "error", err)
			}
		})
	}
	sweep()
	event.App.Cron().MustAdd("leafenPageDrafts", "29 * * * *", sweep)
}

// pageDraftAnswer is what became of a draft its maker kept or left: gone when
// it went for good, the moment it went to the trash when it went there,
// neither when it is a page kept, or a draft still (another person on it).
type pageDraftAnswer struct {
	Gone      bool   `json:"gone"`
	TrashedAt string `json:"trashedAt,omitempty"`
}

// answerPageDraft keeps a draft its maker put something in, or leaves one
// they went from; a page no draft, or a draft of another's, is answered as
// it stays.
func answerPageDraft(rooms workspaceRoomInvalidator, leaving bool) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		user, ok := authenticatedUser(event)
		if !ok {
			return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		pageID := strings.TrimSpace(event.Request.PathValue("id"))
		authorization, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceWrite)
		if err != nil {
			if isPermissionDenied(err) {
				return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
			}
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageUpdateFailed, "Couldn't save the page.", err)
		}
		if !leaving {
			if _, err := keepPageDraft(event.App, pageID); err != nil {
				return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageUpdateFailed, "Couldn't save the page.", err)
			}
			return event.JSON(http.StatusOK, pageDraftAnswer{})
		}
		workspaceID, left, err := leavePageDraft(event.App, user.Id, authorization.Workspace.OwnerID, currentBrowserSessionID(event), pageID)
		if err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageUpdateFailed, "Couldn't save the page.", err)
		}
		if left.Gone && rooms != nil {
			if err := invalidatePermanentPageRooms(rooms, workspaceID); err != nil {
				event.App.Logger().Warn("page drafts: a draft left went, its rooms not told", "error", err)
			}
		}
		return event.JSON(http.StatusOK, left)
	}
}
