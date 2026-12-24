package platform

import (
	"context"
	"database/sql"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
)

// What the apps do later, as the server's administrator sees it: at an app's
// line how much of each kind waits, was missed or failed, and why; and, where
// the data came from another server's backup, the one question whether this
// server does what the apps had planned there. Until it is answered that work
// is held and what the apps set anew runs; told to leave it, it stays held,
// and may be taken up at any time.

// settingLaterHeld is "stopped" once the administrator said to leave held
// what another server's apps had planned (platform_settings.go).
const settingLaterHeld = "later.held"

// heldLines is how many of an app's lines wait for the administrator's word,
// what it only hears at a moment told of where it has nothing else.
const heldLines = `coalesce(nullif(sum(state = 'held' AND moment = ''), 0), sum(state = 'held'), 0)`

// laterView is one of the actions an app does later.
type laterView struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	// Waiting is how many lines wait, those under way among them, and Held
	// how many for the administrator's word; Missed is how many of the week
	// weren't done as their data came back from a backup, Failed how many
	// failed for good and LastError why the last did (runFailureCode).
	Waiting   int    `json:"waiting,omitempty"`
	Held      int    `json:"held,omitempty"`
	Missed    int    `json:"missed,omitempty"`
	Failed    int    `json:"failed,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

// laterOfApp is what an app does later, for its administrator.
func (service *Service) laterOfApp(ctx context.Context, app *installed, language string) []laterView {
	views := []laterView{}
	for _, each := range app.manifest.Jobs {
		views = append(views, laterView{Action: each.Action, Name: nameIn(each.Name, language)})
	}
	if len(views) == 0 || app.data == nil || !app.data.keepsLater.Load() || app.data.take(ctx) != nil {
		return views
	}
	defer app.data.give()
	rows, err := app.data.conn.QueryContext(ctx, `SELECT action, state, count(*) FROM _leafen_later GROUP BY action, state`)
	if err != nil {
		return views
	}
	at := func(action string) int {
		return slices.IndexFunc(views, func(view laterView) bool { return view.Action == action })
	}
	for rows.Next() {
		action, state, count := "", "", 0
		if rows.Scan(&action, &state, &count) != nil || at(action) < 0 {
			continue
		}
		switch view := &views[at(action)]; state {
		case laterHeld:
			view.Held = count
		case laterMissed:
			view.Missed = count
		case laterFailed:
			view.Failed = count
		default:
			view.Waiting += count
		}
	}
	_ = rows.Close()
	for index := range views {
		if views[index].Failed > 0 {
			_ = app.data.conn.QueryRowContext(ctx, `SELECT error FROM _leafen_later WHERE action = ? AND state = 'failed' ORDER BY next DESC LIMIT 1`, views[index].Action).
				Scan(&views[index].LastError)
		}
	}
	return views
}

// laterHeldOn says whether anything of the apps waits for the administrator's
// word, and whether they were asked and said to leave it.
func (service *Service) laterHeldOn(ctx context.Context) (held int, stopped bool) {
	service.eachLater(func(app *installed) {
		if app.data.take(ctx) != nil {
			return
		}
		defer app.data.give()
		count := 0
		// dropped read: the next look has it
		_ = app.data.conn.QueryRowContext(ctx, `SELECT `+heldLines+` FROM _leafen_later`).Scan(&count)
		held += count
	})
	if held == 0 {
		return 0, false
	}
	// dropped read: unread, they are asked again
	said, _ := service.platformSetting(ctx, settingLaterHeld)
	return held, said != ""
}

// adminLater answers the question for the whole server: {"run": true} has it
// do what the apps had planned on the server the data came from, what came due
// meanwhile first; false leaves it held.
func (service *Service) adminLater(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		Run *bool `json:"run"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Run == nil {
		refuse(response, http.StatusBadRequest, "later_invalid", `This takes {"run": true} for this server to do what its apps had planned, or false to leave it.`)
		return
	}
	ctx, said, failed := request.Context(), "stopped", error(nil)
	waited, left := service.laterHeldOn(ctx)
	if *asked.Run {
		said = ""
		service.eachLater(func(app *installed) {
			if err := app.data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
				_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'waiting' WHERE state = 'held'`)
				return 0, 0, err
			}); err != nil {
				failed = err
			}
		})
	}
	if failed == nil {
		failed = service.setPlatformSetting(ctx, settingLaterHeld, said, identity.UserID)
	}
	if failed != nil {
		refuse(response, http.StatusInternalServerError, "later_failed", "It wasn't kept.")
		return
	}
	if waited == 0 || left && !*asked.Run {
		nothingChanged(ctx)
	} else {
		service.noted(ctx, identity.UserID, account.Administered{What: account.AppsLater, From: "held", To: map[bool]string{true: "on", false: "held"}[*asked.Run]})
	}
	held, stopped := service.laterHeldOn(ctx)
	answer(response, map[string]any{"ok": true, "laterHeld": held, "laterStopped": stopped})
}
