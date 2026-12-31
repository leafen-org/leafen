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
// another server may have the data too, the one question whether this server
// does what the apps had planned there, and what they do at set times and keep
// running (work_held.go). Until it is answered that work is held and what the
// apps set anew runs; told to leave it, it stays held, and may be taken up at
// any time.

// settingLaterHeld is "stopped" once the administrator said to leave held
// what another server may do too (platform_settings.go).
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

// heldHere is what of the apps waits for the administrator's word: how much,
// whether any of it is work at set times, kept running or a webhook's call
// (Work) — a server whose data came before that was held has only what was
// planned waiting, and does the rest —, and whether they were asked and said
// to leave it.
type heldHere struct {
	Count   int  `json:"laterHeld"`
	Work    bool `json:"workHeld"`
	Stopped bool `json:"laterStopped"`
}

func (service *Service) laterHeldOn(ctx context.Context) (held heldHere) {
	for _, app := range service.installedApps() {
		count, work := service.heldOf(ctx, app)
		held.Count, held.Work = held.Count+count, held.Work || work
	}
	if held.Count == 0 {
		return heldHere{}
	}
	// dropped read: unread, they are asked again
	said, _ := service.platformSetting(ctx, settingLaterHeld)
	held.Stopped = said != ""
	return held
}

// heldOf is how much of an app waits for the administrator's word, its own work
// (work) with what it set for later. A moment it is to hear of counts where
// nothing else of it does.
func (service *Service) heldOf(ctx context.Context, app *installed) (count int, work bool) {
	count = service.heldWork(ctx, app)
	if app.data == nil || !app.data.keepsLater.Load() || app.data.take(ctx) != nil {
		return count, count > 0
	}
	defer app.data.give()
	lines, planned := 0, 0
	// dropped read: the next look has it
	_ = app.data.conn.QueryRowContext(ctx, `SELECT `+heldLines+`, coalesce(sum(state = 'held' AND moment = ''), 0) FROM _leafen_later`).Scan(&lines, &planned)
	if count > 0 {
		return count + planned, true
	}
	return lines, false
}

// adminLaterHeld says how the question stands by itself, for the band that asks
// it wherever an administrator first comes (useHeldAppWorkNotice.tsx).
func (service *Service) adminLaterHeld(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); ok {
		answer(response, service.laterHeldOn(request.Context()))
	}
}

// adminLater answers the question for the whole server: {"run": true} has it
// do what the apps had planned on the server the data came from, what came due
// meanwhile first, and their own work from here; false leaves it all held.
func (service *Service) adminLater(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		Run *bool `json:"run"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Run == nil {
		refuse(response, http.StatusBadRequest, "later_invalid", `This takes {"run": true} for this server to do what its apps do on their own, or false to leave it.`)
		return
	}
	ctx, said, failed := request.Context(), "stopped", error(nil)
	before := service.laterHeldOn(ctx)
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
		if failed == nil {
			failed = service.takeUpWork(ctx)
		}
	}
	if failed == nil {
		failed = service.setPlatformSetting(ctx, settingLaterHeld, said, identity.UserID)
	}
	if failed != nil {
		refuse(response, http.StatusInternalServerError, "later_failed", "It wasn't kept.")
		return
	}
	if before.Count == 0 || before.Stopped && !*asked.Run {
		nothingChanged(ctx)
	} else {
		service.noted(ctx, identity.UserID, account.Administered{What: account.AppsLater, From: "held", To: map[bool]string{true: "on", false: "held"}[*asked.Run]})
		// Asked of every administrator, it is answered for all of them.
		service.appsChanged()
	}
	answer(response, struct {
		OK bool `json:"ok"`
		heldHere
	}{true, service.laterHeldOn(ctx)})
}
