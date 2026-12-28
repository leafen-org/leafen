package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// What an app does only with its person's yes each time — deleting for
// good, sharing, publishing — it asks for by making the request
// (leafen_call): the server answers with the question instead of doing it
// (account.AppAnswer.Asks), the platform holds the request as it was sent and
// tells the worker it waits, and once the action is over the platform's own
// page asks the person, outside the app's screen. On their yes the platform
// makes that one request, once; the action isn't run again. What they said no
// to isn't asked again for a day, whoever runs it, and an app that was
// refused a few times in an hour asks nothing more for that hour.

const (
	// askHeld is how long a request waits for its person.
	askHeld = time.Hour
	// askKept is how long a no holds for the same request.
	askKept = 24 * time.Hour
	// maxAsksWaiting is how many of an app's requests wait on one person.
	maxAsksWaiting = 5
	// maxAsksDeclined is how many a person declines in askHeld before the app asks no more.
	maxAsksDeclined = 3
	// askCallWait is how long the one request may take.
	askCallWait = 30 * time.Second
)

// ask is a request of an app's that waits for its person.
type ask struct {
	ID       string              `json:"id"`
	Question account.AppQuestion `json:"question"`
	// Seen names the question as it is shown, for the answer to say which it is to.
	Seen string `json:"seen"`
}

func shownAsk(id string, question account.AppQuestion) ask {
	return ask{ID: id, Question: question, Seen: question.Key()}
}

// asksOfRun are the requests one run of an action left waiting, and what it lacked.
type asksOfRun struct {
	mu   sync.Mutex
	asks []ask
	// need are the other apps it needed and wasn't given (app_asks.go).
	need []appNeed
	// anew says that its person is to be asked again what they let the app do (out_consent.go).
	anew bool
}

func (run *asksOfRun) askAnew() {
	run.mu.Lock()
	defer run.mu.Unlock()
	run.anew = true
}

func (run *asksOfRun) outgrown() bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.anew
}

func (run *asksOfRun) add(waiting ask) {
	run.mu.Lock()
	defer run.mu.Unlock()
	for index, each := range run.asks {
		if each.ID == waiting.ID {
			run.asks[index] = waiting
			return
		}
	}
	run.asks = append(run.asks, waiting)
}

func (run *asksOfRun) all() []ask {
	run.mu.Lock()
	defer run.mu.Unlock()
	return append([]ask{}, run.asks...)
}

// requestKey names a request by all it sends.
func requestKey(made account.AppCall, organization string) string {
	whole := sha256.New()
	for _, part := range []string{made.Method, made.Target, made.Header.Get("Content-Type")} {
		whole.Write([]byte(part + "\x00"))
	}
	whole.Write(made.Body)
	// Named only where it is, so a request held before stays the one it was.
	if organization != "" {
		whole.Write([]byte("\x00organization\x00" + organization))
	}
	return hex.EncodeToString(whole.Sum(nil))
}

func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339) }

// hold keeps a request for its person to answer, the same one still waiting
// as it is, with its question as it reads now — made as them in the app's
// place in organization, where one is named; refused says why they aren't
// asked.
func (service *Service) hold(ctx context.Context, made account.AppCall, organization string, question account.AppQuestion) (waiting ask,
	refused *account.AppAnswer, err error) {
	if made.Person.SessionID == "" {
		said := refusedCall(http.StatusForbidden, "asks_person",
			"This needs the person's yes, on the app's own page: an agent can't give it. They run the action there.")
		return waiting, &said, nil
	}
	now, request := appNow(), requestKey(made, organization)
	said, _ := json.Marshal(question)
	header, _ := json.Marshal(made.Header)
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return waiting, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM asks WHERE asked_at < ? OR state = 'waiting' AND asked_at < ?`,
		stamp(now.Add(-askKept)), stamp(now.Add(-askHeld))); err != nil {
		return waiting, nil, err
	}
	id, state := "", ""
	err = tx.QueryRowContext(ctx, `SELECT id, state FROM asks WHERE app_id = ? AND user_id = ? AND request = ?`,
		made.App.ID, made.Person.UserID, request).Scan(&id, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return waiting, nil, err
	}
	held, declined := 0, 0
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(state = 'waiting'), 0), COALESCE(SUM(state = 'declined' AND answered_at >= ?), 0)
		FROM asks WHERE app_id = ? AND user_id = ?`, stamp(now.Add(-askHeld)), made.App.ID, made.Person.UserID).Scan(&held, &declined); err != nil {
		return waiting, nil, err
	}
	switch {
	case state == "declined" || id == "" && declined >= maxAsksDeclined:
		said := refusedCall(http.StatusForbidden, "declined", "The person said no. Don't ask them again.")
		return waiting, &said, nil
	case id == "" && held >= maxAsksWaiting:
		said := refusedCall(http.StatusTooManyRequests, "too_many_asks", "Enough of this app's requests wait for the person already.")
		return waiting, &said, nil
	case id != "":
		_, err = tx.ExecContext(ctx, `UPDATE asks SET question = ? WHERE id = ?`, string(said), id)
	default:
		id = rand.Text()
		_, err = tx.ExecContext(ctx, `INSERT INTO asks (id, app_id, user_id, request, method, target, header, body, question, state, asked_at,
			organization) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'waiting', ?, ?)`, id, made.App.ID, made.Person.UserID, request, made.Method,
			made.Target, string(header), made.Body, string(said), stamp(now), organization)
	}
	if err == nil {
		err = tx.Commit()
	}
	return shownAsk(id, question), nil, err
}

// waitingAsks are the requests of an app's that wait for a person.
func (service *Service) waitingAsks(ctx context.Context, app *installed, userID string) ([]ask, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT id, question FROM asks WHERE app_id = ? AND user_id = ? AND state = 'waiting' AND asked_at >= ?
		ORDER BY asked_at, id`, actorID(app.manifest.ID), userID, stamp(appNow().Add(-askHeld)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	waiting := []ask{}
	for rows.Next() {
		id, said, question := "", "", account.AppQuestion{}
		if err := rows.Scan(&id, &said); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(said), &question) == nil {
			waiting = append(waiting, shownAsk(id, question))
		}
	}
	return waiting, rows.Err()
}

// dropAsks lets go of requests held: those a failed action made, or those
// of an app ("" for every app) that a person ("" for everyone) lets do nothing more.
func (service *Service) dropAsks(ctx context.Context, appID, userID string) error {
	_, err := service.db.ExecContext(ctx, `DELETE FROM asks WHERE (? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`, appID, appID, userID, userID)
	return err
}

func (service *Service) dropRun(ctx context.Context, asks []ask) {
	for _, each := range asks {
		_, _ = service.db.ExecContext(ctx, `DELETE FROM asks WHERE id = ? AND state = 'waiting'`, each.ID)
	}
}

// listAsks answers what waits for the person in an app.
func (service *Service) listAsks(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	waiting, err := service.waitingAsks(request.Context(), app, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "asks_unread", "What waits for you couldn't be read.")
		return
	}
	answer(response, map[string]any{"asks": waiting})
}

// answerAsk takes the person's yes or no to the question they were shown:
// {"allow": true, "seen": "…"}. A yes makes the request, once, and answers
// what came of it; one that would ask something else by now asks that.
func (service *Service) answerAsk(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	given := struct {
		Allow bool   `json:"allow"`
		Seen  string `json:"seen"`
	}{}
	if err := readJSON(request, &given); err != nil || given.Seen == "" {
		refuse(response, http.StatusBadRequest, "answer_invalid", `An answer is {"allow": true, "seen": "…"}, seen as the question was shown.`)
		return
	}
	ctx, id, appID := request.Context(), request.PathValue("ask"), actorID(app.manifest.ID)
	made := account.AppCall{App: actor(app, service.language(ctx, identity.UserID)), Person: identity, For: request, Yes: given.Seen}
	header, said, question, organization := "", "", account.AppQuestion{}, ""
	err := service.db.QueryRowContext(ctx, `SELECT method, target, header, body, question, organization FROM asks
		WHERE id = ? AND app_id = ? AND user_id = ? AND state = 'waiting' AND asked_at >= ?`, id, appID, identity.UserID,
		stamp(appNow().Add(-askHeld))).Scan(&made.Method, &made.Target, &header, &made.Body, &said, &organization)
	if err != nil || json.Unmarshal([]byte(header), &made.Header) != nil || json.Unmarshal([]byte(said), &question) != nil {
		refuse(response, http.StatusGone, "ask_gone", "This isn't waiting for you any more.")
		return
	}
	if question.Key() != given.Seen {
		service.askAgain(response, id, question)
		return
	}
	state := "declined"
	if given.Allow {
		state = "allowed"
	}
	// One answer, however often it is pressed.
	changed, err := service.db.ExecContext(ctx, `UPDATE asks SET state = ?, answered_at = ?, body = CASE WHEN ? = 'declined' THEN NULL ELSE body END
		WHERE id = ? AND state = 'waiting'`, state, stamp(appNow()), state, id)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "answer_failed", "Your answer wasn't kept.")
		return
	}
	if count, err := changed.RowsAffected(); err != nil || count != 1 {
		refuse(response, http.StatusGone, "ask_gone", "This isn't waiting for you any more.")
		return
	}
	if !given.Allow {
		answer(response, map[string]any{"ok": true, "allowed": false, "quiet": service.quieted(ctx, appID, identity.UserID)})
		return
	}
	calling, stop := context.WithTimeout(context.WithoutCancel(ctx), askCallWait)
	defer stop()
	came, err := account.AppAnswer{}, error(nil)
	if organization != "" {
		// Asked as them in the app's place there: their own tables (tables.go).
		came, err = service.callAsApp(calling, app, identity, request, organization, account.AppRequest{Method: made.Method,
			Target: made.Target, Header: made.Header, Body: made.Body, Person: identity.UserID, Yes: given.Seen})
	} else {
		came, err = service.callWithin(calling, made)
	}
	if err == nil && came.Asks != nil {
		next, _ := json.Marshal(came.Asks)
		if _, err := service.db.ExecContext(calling, `UPDATE asks SET state = 'waiting', answered_at = '', question = ? WHERE id = ?`, string(next), id); err == nil {
			service.askAgain(response, id, *came.Asks)
			return
		}
	}
	_, _ = service.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM asks WHERE id = ?`, id)
	if err != nil {
		refuse(response, http.StatusBadGateway, "call_failed", "The request didn't finish. Look whether it was done before trying again.")
		return
	}
	reply, err := callReply(came)
	if err != nil {
		refuse(response, http.StatusBadGateway, "call_failed", "The request's answer couldn't be read.")
		return
	}
	answer(response, map[string]any{"ok": true, "allowed": true, "answer": json.RawMessage(reply)})
}

// quieted says whether a person declined an app often enough that it asks
// them no more for now; what else of it waited is let go then.
func (service *Service) quieted(ctx context.Context, appID, userID string) bool {
	declined := 0
	if err := service.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM asks WHERE app_id = ? AND user_id = ? AND state = 'declined' AND answered_at >= ?`,
		appID, userID, stamp(appNow().Add(-askHeld))).Scan(&declined); err != nil || declined < maxAsksDeclined {
		return false
	}
	_, err := service.db.ExecContext(ctx, `DELETE FROM asks WHERE app_id = ? AND user_id = ? AND state = 'waiting'`, appID, userID)
	return err == nil
}

// askAgain answers with the question as it reads now.
func (service *Service) askAgain(response http.ResponseWriter, id string, question account.AppQuestion) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(response).Encode(map[string]any{"ok": false, "error": "asks_again", "message": "What it would do changed since it was shown.",
		"ask": shownAsk(id, question)})
}
