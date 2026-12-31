package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// What an app tells the people who use it: a notice from its worker
// (leafen_notify) to the person it ran for or to others the app is open to,
// in the app's name and never in Leafen's or a person's. Each is kept here,
// counted on the app's card until its person opens the app, and goes by
// push to the browsers they turned push on in and to the pages' phone app,
// through the server's delivery. A person turns an app's notices off on the app's page.
// An app says in its manifest that it sends them (notices: true), which its
// administrator reads before installing it.

const (
	// maxNoticePeople is how many people one call tells.
	maxNoticePeople = 20
	// maxStandingPeople is how many people leafen_people is asked of at once.
	maxStandingPeople = 200
	// maxNoticesHour is how many notices an app sends a person in an hour.
	maxNoticesHour = 30
	maxNoticeTitle = 120
	maxNoticeText  = 500
	maxNoticeOpen  = 200
	// noticesKept is how long a notice is kept.
	noticesKept = 30 * 24 * time.Hour
	// pushOutbox is the table its pushes wait in.
	pushOutbox = "platform_push_outbox"
	// pagesPhoneApp is the pages' phone app, as it names its service where it
	// asks for pushes. The apps' notices go to it: they have no phone app of
	// their own, and its start screen is where they are opened from.
	pagesPhoneApp = "docs"
)

// noticed is the platform's outbox, once the server's delivery and the
// platform's file are both there.
type noticed struct {
	mu     sync.Mutex
	server *delivery.Server
	push   *delivery.PushOutbox
}

// UseDelivery takes the server's delivery, which sends the apps' notices by
// push; its outbox runs once platform.db is open.
func (service *Service) UseDelivery(server *delivery.Server) {
	service.notices.mu.Lock()
	service.notices.server = server
	service.notices.mu.Unlock()
	service.startNotices()
}

func (service *Service) startNotices() {
	service.notices.mu.Lock()
	defer service.notices.mu.Unlock()
	if service.notices.server == nil || service.notices.push != nil || service.openings.Now().Over() {
		return
	}
	service.notices.push = service.notices.server.PushOutbox(delivery.PushQueue{Store: openFile{service}, Table: pushOutbox, Data: Name,
		Operation: "platform-push", Service: Name, PhoneApp: pagesPhoneApp, Push: service.pushOf, Unread: service.unread})
	service.notices.server.Run(service.notices.push)
	service.startMails(service.notices.server)
}

// records is platform.db as the server has it open now.
func (service *Service) records() *recordsFile {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.db
}

// openFile is the platform's open file as the delivery's store.
type openFile struct{ service *Service }

func (file openFile) DB() dbx.Builder { return dbx.NewFromDB(file.service.records().whole(), "sqlite") }

func (file openFile) RunInTransaction(fn func(delivery.Store) error) error {
	return delivery.FileStore(dbx.NewFromDB(file.service.records().whole(), "sqlite")).RunInTransaction(fn)
}

// noticeRequest is what a worker sends leafen_notify: whom (the person it
// runs for without any), a title, what else it says, and what the app's
// page is told to open (context.open) when they press it. In place of a
// title and a text it names words of the app's (saidAsked), which each
// person is told in the language they read.
type noticeRequest struct {
	People []string `json:"people"`
	saidAsked
	Title string `json:"title"`
	Text  string `json:"text"`
	Open  string `json:"open"`
}

func (asked noticeRequest) check() error {
	if asked.Say != "" {
		if asked.Title != "" || asked.Text != "" {
			return saysNo(reasonRequest, "a notice says words by their name (say), or a title and a text, not both")
		}
		if err := asked.saidAsked.check(); err != nil {
			return err
		}
	}
	switch {
	case asked.Say != "":
	case strings.TrimSpace(asked.Title) == "":
		return saysNo(reasonRequest, "a notice has a title of 1–%d characters", maxNoticeTitle)
	case utf8.RuneCountInString(asked.Title) > maxNoticeTitle:
		return saysNo(reasonSize, "a notice has a title of 1–%d characters", maxNoticeTitle)
	case utf8.RuneCountInString(asked.Text) > maxNoticeText:
		return saysNo(reasonSize, "a notice's text is at most %d characters", maxNoticeText)
	}
	switch {
	case len(asked.Open) > maxNoticeOpen:
		return saysNo(reasonSize, "a notice's open is at most %d bytes", maxNoticeOpen)
	case len(asked.People) > maxNoticePeople:
		return saysNo(reasonSize, "one call tells at most %d people", maxNoticePeople)
	}
	return nil
}

// notifier is the host function leafen_notify for one run of an app's
// worker: it answers whom it told and whom it didn't, and why.
func (service *Service) notifier(app *installed, person account.Identity) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := noticeRequest{}
		if json.Unmarshal(payload, &asked) != nil {
			return nil, saysNo(reasonRequest, `leafen_notify takes {"people": ["…"], "title": "…", "text": "…", "open": "…"}`)
		}
		if !app.manifest.Notices {
			if app.whole.Notices {
				return nil, service.doorOpen(ctx, app, "notices")
			}
			return nil, saysNo(reasonNotDeclared, "the manifest doesn't say the app sends notices (notices: true)")
		}
		if err := asked.check(); err != nil {
			return nil, err
		}
		people := asked.People
		// A list that came out empty is no one to a call that says words by
		// their name; the rest go on telling the person the run is for.
		if people == nil || len(people) == 0 && asked.Say == "" {
			people = []string{person.UserID}
		}
		// Read for each before any is told: words the app hasn't tell no one.
		said, err := service.inLanguages(ctx, app, asked, people)
		if err != nil {
			return nil, err
		}
		told, left := []string{}, map[string]string{}
		for index, each := range people {
			why, err := service.notify(ctx, app, each, said[index])
			switch {
			case err != nil:
				return nil, err
			case why != "":
				left[each] = why
			default:
				told = append(told, each)
			}
		}
		return json.Marshal(map[string]any{"told": told, "left": left})
	}
}

// inLanguages is a notice as each of some people is told it: as it was
// written, or where it names words of the app's (say), those in the language
// they read — "title" and "text" of the table at that name in ui/locales.
// What a value makes longer than a notice holds is cut.
func (service *Service) inLanguages(ctx context.Context, app *installed, asked noticeRequest, people []string) ([]noticeRequest, error) {
	// Alike for all who read one language, and with a date in it one clock and format.
	type reads struct {
		language string
		dates    dateReader
	}
	read, said, withDates := map[reads]noticeRequest{}, make([]noticeRequest, 0, len(people)), hasDates(asked.Values)
	for _, each := range people {
		if asked.Say == "" {
			said = append(said, asked)
			continue
		}
		as := reads{language: service.language(ctx, each)}
		if withDates {
			as.dates = service.datesOf(ctx, each)
		}
		notice, done := read[as]
		if !done {
			words, _, err := service.said(ctx, app, as.language, as.dates, asked.saidAsked, "", "title", "text")
			if err != nil {
				return nil, err
			}
			notice = asked
			notice.Title, notice.Text = cutTo(oneLine(words["title"]), maxNoticeTitle), cutTo(words["text"], maxNoticeText)
			if notice.Title == "" {
				return nil, saysNo(reasonRequest, "%s.title says nothing", asked.Say)
			}
			read[as] = notice
		}
		said = append(said, notice)
	}
	return said, nil
}

// cutTo is a text of at most so many characters, one cut ending in "…".
func cutTo(text string, most int) string {
	letters := []rune(strings.TrimSpace(text))
	if len(letters) <= most {
		return string(letters)
	}
	return strings.TrimSpace(string(letters[:most-1])) + "…"
}

// standing is the host function leafen_people: which of some people may use
// the app now, as leafen_notify tells them apart, with nothing sent. It
// answers of the ids an app has, and names no one: named does, where asked.
func (service *Service) standing(app *installed) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := struct {
			People []string `json:"people"`
		}{}
		unread := json.Unmarshal(payload, &asked) != nil
		if unread || len(asked.People) > maxStandingPeople {
			why := reasonSize
			if unread {
				why = reasonRequest
			}
			return nil, saysNo(why, `leafen_people takes {"people": ["…"]}, at most %d`, maxStandingPeople)
		}
		may, err := service.reachesAmong(ctx, app, asked.People)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"may": may})
	}
}

// reachesAmong is reaches of each of some people.
func (service *Service) reachesAmong(ctx context.Context, app *installed, people []string) (map[string]bool, error) {
	may := make(map[string]bool, len(people))
	for _, each := range people {
		reached, err := service.reaches(ctx, app, each)
		if err != nil {
			return nil, err
		}
		may[each] = reached
	}
	return may, nil
}

// reaches says whether a person may use an app now: it is open to them, and
// their account may act.
func (service *Service) reaches(ctx context.Context, app *installed, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	if !service.mayUse(ctx, app, userID) {
		// Where the run ended as it was looked up, no one said no.
		return false, ctx.Err()
	}
	if service.checks.MayAct == nil {
		return true, nil
	}
	return service.checks.MayAct(ctx, userID)
}

// notify keeps a notice for a person and queues its push; why says it
// wasn't kept: someone the app isn't open to, who turned its notices off,
// or who had enough of them this hour.
func (service *Service) notify(ctx context.Context, app *installed, userID string, asked noticeRequest) (why string, err error) {
	if reached, err := service.reaches(ctx, app, userID); err != nil || !reached {
		return "not_given", err
	}
	db, id, now := service.records(), actorID(app.manifest.ID), appNow()
	off, sent := false, 0
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notices_off WHERE app_id = ? AND user_id = ?),
		(SELECT COUNT(*) FROM notices WHERE app_id = ? AND user_id = ? AND at >= ? AND at <= ? AND substr(id, 1, ?) <> ?)`, id, userID, id, userID,
		stamp(now.Add(-time.Hour)), yetToCome(now), len(guestNotice), guestNotice).Scan(&off, &sent); err != nil {
		return "", err
	}
	if off {
		return "turned_off", nil
	}
	if byGuestsRun(ctx) {
		return service.tellOfGuest(ctx, id, userID, asked, now)
	}
	if sent >= maxNoticesHour {
		return "too_many", nil
	}
	// A piece of those past their days at a time (pieces.go): what a long stop left goes over the next notices.
	if err := deleteOnePiece(ctx, db, "notices", `at < ?`, stamp(now.Add(-noticesKept))); err != nil {
		return "", err
	}
	notice := rand.Text()
	if _, err := db.ExecContext(ctx, `INSERT INTO notices (id, app_id, user_id, title, text, open, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		notice, id, userID, oneLine(asked.Title), strings.TrimSpace(asked.Text), asked.Open, stamp(now)); err != nil {
		return "", err
	}
	service.unreadChanged(userID)
	service.queuePush(ctx, notice, userID, now)
	return "", nil
}

// unreadChanged says how many of a person's notices wait unseen changed, for
// their desktop apps.
func (service *Service) unreadChanged(userID string) {
	service.notices.mu.Lock()
	server := service.notices.server
	service.notices.mu.Unlock()
	if server != nil {
		server.DesktopChanged(userID)
	}
}

// queuePush queues a notice's push for a person with a device that takes
// one, to go as it is due; the notice itself is kept all the same.
func (service *Service) queuePush(ctx context.Context, notice, userID string, due time.Time) {
	service.notices.mu.Lock()
	push := service.notices.push
	service.notices.mu.Unlock()
	if push == nil {
		return
	}
	if has, err := push.Subscribed(ctx, nil, userID); err != nil || !has {
		return
	}
	// The line of pushes goes by the wall's clock.
	at := time.Now()
	_ = push.Queue(ctx, nil, at.UnixMilli(), delivery.Queued{ID: notice, Place: Name, UserID: userID, Due: at.Add(max(due.Sub(appNow()), 0)).UnixMilli()})
}

// oneLine is a text on one line, as a title is shown.
func oneLine(text string) string { return meant.OneLine(text, len(text)) }

// pushOf is the push a notice becomes as it falls due; none for one seen
// meanwhile, or of an app no longer there or open to its person.
func (service *Service) pushOf(ctx context.Context, item delivery.Queued, _ time.Time) (delivery.Push, bool, error) {
	appID, title, text, open, seen := "", "", "", "", ""
	err := service.records().QueryRowContext(ctx, `SELECT app_id, title, text, open, seen_at FROM notices WHERE id = ? AND user_id = ?`, item.ID, item.UserID).
		Scan(&appID, &title, &text, &open, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return delivery.Push{}, false, nil
	}
	if err != nil {
		return delivery.Push{}, false, err
	}
	app, held := service.appByActor(appID)
	if seen != "" || !held || !service.mayUse(ctx, app, item.UserID) {
		return delivery.Push{}, false, nil
	}
	// The app's name first: the notice is the app's, not Leafen's.
	language := service.language(ctx, item.UserID)
	said := service.withFolded(ctx, appID, item.UserID, language, item.ID, noticeSaid{title, text, open})
	return delivery.Push{Title: app.manifest.NameIn(language) + " · " + said.title, Body: said.text, URL: appLink(app, said.open), Tag: "app-" + item.ID}, true, nil
}

// appLink is an app's page, told what to open: a place of its guests' too in
// the path, short enough to say and to type, and any other as the address's
// own value (platform-web/src/places.ts placePath, which reads both).
func appLink(app *installed, open string) string {
	page := Prefix + app.manifest.Slug + "/"
	switch {
	case open == "":
		return page
	case partOf(app.manifest.Guests).holds(open) && plainPlace.MatchString(open):
		return page + open
	}
	return page + "?open=" + url.QueryEscape(open)
}

// appByActor is the installed app of an id people let act as them.
func (service *Service) appByActor(id string) (*installed, bool) {
	for _, app := range service.installedApps() {
		if actorID(app.manifest.ID) == id {
			return app, true
		}
	}
	return nil, false
}

// unseen is how many of an app's notices a person hasn't opened the app since.
func (service *Service) unseen(ctx context.Context, app *installed, userID string) int {
	count := 0
	if err := service.records().QueryRowContext(ctx, `SELECT COUNT(*) FROM notices WHERE app_id = ? AND user_id = ? AND seen_at = ''`,
		actorID(app.manifest.ID), userID).Scan(&count); err != nil {
		return 0
	}
	return count
}

// unread is how many of a person's notices wait unseen on the cards of the
// apps they may open, as the service chooser counts them: the desktop apps
// add it to the count on their icon.
func (service *Service) unread(ctx context.Context, userID string) (int, error) {
	count, usable := 0, service.usable(ctx, userID)
	for _, app := range service.installedApps() {
		if usable(app) {
			count += service.unseen(ctx, app, userID)
		}
	}
	return count, nil
}

// noticesOff says whether a person turned an app's notices off.
func (service *Service) noticesOff(ctx context.Context, app *installed, userID string) bool {
	off := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notices_off WHERE app_id = ? AND user_id = ?)`,
		actorID(app.manifest.ID), userID).Scan(&off)
	return err == nil && off
}

// seeNotices marks an app's notices seen as its person opens the app's page,
// comes back to it or leaves it (platform-web/src/seenNotices.ts): most times
// none waits, and nothing is written then.
func (service *Service) seeNotices(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	id, waits := actorID(app.manifest.ID), false
	err := service.records().QueryRowContext(request.Context(), `SELECT EXISTS (SELECT 1 FROM notices WHERE app_id = ? AND user_id = ? AND seen_at = '')`, id, identity.UserID).Scan(&waits)
	if err == nil && waits {
		_, err = service.records().ExecContext(request.Context(), `UPDATE notices SET seen_at = ? WHERE app_id = ? AND user_id = ? AND seen_at = ''`, stamp(appNow()), id, identity.UserID)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "notices_unread", "The notices weren't marked seen.")
		return
	}
	if waits {
		service.unreadChanged(identity.UserID)
	}
	answer(response, map[string]any{"ok": true})
}

// switchNotices turns an app's notices on or off for its person: {"on": false}.
func (service *Service) switchNotices(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	asked := struct {
		On *bool `json:"on"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.On == nil {
		refuse(response, http.StatusBadRequest, "notices_invalid", `Turning notices on or off takes {"on": true} or {"on": false}.`)
		return
	}
	statement := `INSERT INTO notices_off (app_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`
	if *asked.On {
		statement = `DELETE FROM notices_off WHERE app_id = ? AND user_id = ?`
	}
	if _, err := service.records().ExecContext(request.Context(), statement, actorID(app.manifest.ID), identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "notices_unkept", "It wasn't kept.")
		return
	}
	answer(response, map[string]any{"ok": true, "on": *asked.On})
}

// dropNotices lets go of the notices of an app ("" for every app) to a
// person ("" for everyone), a piece at a time (pieces.go).
func (service *Service) dropNotices(ctx context.Context, appID, userID string) error {
	db := service.records()
	for _, each := range [][2]string{
		{pushOutbox, `notification_id IN (SELECT id FROM notices WHERE (? = '' OR app_id = ?) AND (? = '' OR user_id = ?))`},
		{"notices", `(? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`},
		{"notices_off", `(? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`},
	} {
		if err := deleteInPieces(ctx, db, each[0], each[1], appID, appID, userID, userID); err != nil {
			return err
		}
	}
	return nil
}
