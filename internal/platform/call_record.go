package platform

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// The record of calls: what each app asked of the server's services, as
// whom, and how it was answered. The administrator reads it an app at a
// time, from the latest call to the first one kept, a window at a time.

// callsKept is how many calls the record keeps of each app, its latest: one
// app's many never push another's out.
const callsKept = 10_000

// callsWindow is how many calls one read of the record answers.
const callsWindow = 100

// record keeps a call in the record of calls, with the app and the person
// as they were called then. A status of 0 is a call whose answer never came.
func (service *Service) record(ctx context.Context, app account.App, person account.Identity, method, path string, status int) {
	service.recordBy(ctx, app, account.App{}, person, method, path, status)
}

// recordAction keeps a call of another app's action in the records of both:
// the caller's as any call of its, and the called app's with who called.
func (service *Service) recordAction(ctx context.Context, run performance, person account.Identity, method, path string, status int) {
	language := service.language(ctx, person.UserID)
	by := actor(run.app, language)
	service.record(ctx, by, person, method, path, status)
	service.counted(ctx, by.ID, status)
	slug, _, _ := strings.Cut(strings.TrimPrefix(path, Prefix), "/")
	if callee, held := service.app(slug); held && callee.manifest.ID != run.app.manifest.ID {
		service.recordBy(ctx, actor(callee, language), by, person, method, path, status)
	}
}

func (service *Service) recordBy(ctx context.Context, app, by account.App, person account.Identity, method, path string, status int) {
	if _, err := service.db.ExecContext(ctx, `INSERT INTO calls (app, app_name, by_app, by_name, user_id, user_name, method, path, status, at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, app.ID, app.Name, by.ID, by.Name, person.UserID, person.Name, method, path, status,
		appNow().UTC().Format(time.RFC3339)); err == nil && service.recorded.clears(app.ID) {
		_, _ = service.db.ExecContext(ctx, `DELETE FROM calls WHERE app = ? AND id <=
			(SELECT id FROM calls WHERE app = ? ORDER BY id DESC LIMIT 1 OFFSET ?)`, app.ID, app.ID, callsKept)
	}
}

// recordedCalls counts each app's calls since the server started, for what
// the record no longer keeps of it to be cleared now and then.
type recordedCalls struct {
	mu   sync.Mutex
	apps map[string]int
}

// clears counts a call of an app's, and says whether its oldest are cleared
// with it: with the first since the server started, then every hundredth.
func (counts *recordedCalls) clears(app string) bool {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if counts.apps == nil {
		counts.apps = map[string]int{}
	}
	before := counts.apps[app]
	counts.apps[app] = (before + 1) % 100
	return before == 0
}

// call is one kept call, for the administrator.
type call struct {
	ID      int64  `json:"id"`
	App     string `json:"app"`
	AppName string `json:"appName"`
	// By and ByName are the app that called this one, "" for a call this one made.
	By       string `json:"by,omitempty"`
	ByName   string `json:"byName,omitempty"`
	UserID   string `json:"userId"`
	UserName string `json:"userName"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Status   int    `json:"status"`
	At       string `json:"at"`
}

// calls are a window of the calls kept, the latest first: of one app, named
// as it calls (actorID), or of all for ""; those before the call named, or
// from the latest for 0. more says others are kept before them.
func (service *Service) calls(ctx context.Context, app string, before int64) (kept []call, more bool, err error) {
	where, args := "", []any{}
	if app != "" {
		where, args = " AND app = ?", append(args, app)
	}
	if before > 0 {
		where, args = where+" AND id < ?", append(args, before)
	}
	rows, err := service.db.QueryContext(ctx, `SELECT id, app, app_name, by_app, by_name, user_id, user_name, method, path, status, at FROM calls
		WHERE TRUE`+where+` ORDER BY id DESC LIMIT ?`, append(args, callsWindow+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	kept = []call{}
	for rows.Next() {
		each := call{}
		if err := rows.Scan(&each.ID, &each.App, &each.AppName, &each.By, &each.ByName, &each.UserID, &each.UserName, &each.Method, &each.Path, &each.Status, &each.At); err != nil {
			return nil, false, err
		}
		kept = append(kept, each)
	}
	return kept[:min(len(kept), callsWindow)], len(kept) > callsWindow, rows.Err()
}

// adminCalls answers a window of the record: of the app named, installed or
// removed, or of all. before goes on from the last call of the window before
// — the answer's next, absent once the first call kept was read —, and keeps
// is how many the record keeps of each app.
func (service *Service) adminCalls(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	query, ctx := request.URL.Query(), request.Context()
	before, err := int64(0), error(nil)
	if from := query.Get("before"); from != "" {
		if before, err = strconv.ParseInt(from, 10, 64); err != nil || before <= 0 {
			refuse(response, http.StatusBadRequest, "before_invalid", "before is the next of the window before.")
			return
		}
	}
	app := ""
	if named := query.Get("app"); named != "" {
		slug, _ := appSlug(named)
		if held, found := service.app(slug); found {
			app = actorID(held.manifest.ID)
		} else if gone, found, err := service.removedApp(ctx, slug); err == nil && found {
			app = actorID(gone.AppID)
		} else {
			refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
			return
		}
	}
	kept, more, err := service.calls(ctx, app, before)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "calls_unread", "The record of calls couldn't be read.")
		return
	}
	body := map[string]any{"calls": service.callsShown(ctx, identity.UserID, kept), "keeps": callsKept}
	if more {
		body["next"] = kept[len(kept)-1].ID
	}
	answer(response, body)
}
