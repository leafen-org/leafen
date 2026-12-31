package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// A change an app has another make is done once for its request's name, the
// calling app's own (Idempotency-Key): a press sent twice, a worker that
// asks again when no answer came, an event handed again. platform.db keeps
// each with whom it ran as and what it was answered, for a week and the
// app's latest requestsKept: the same one again is answered as it was the
// first time, or waits for that one while it still runs. What it was
// answered goes only to the person it ran as — another, however they came by
// the name, learns that it was done and nothing of it — and only while they
// may still run the action, which is asked before it comes here (mayCall).
// One that was refused, or never began, wasn't done, and its name is free
// again; one that ran out of time, or whose server stopped midway, may have
// been, so it isn't run again under that name.

// requestPattern is a request's name.
var requestPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)

const (
	requestsKept    = 10_000
	requestLife     = 7 * 24 * time.Hour
	requestAnswer   = 16 << 10
	requestsCleared = 100
)

type appRequest struct {
	caller, callee, action, request, person string
	input                                   json.RawMessage
}

func (asked appRequest) key() string {
	return asked.caller + "\x00" + asked.callee + "\x00" + asked.request
}

// requestOutcome is what came of a change: done, left undone, or not known.
type requestOutcome string

const (
	requestRunning requestOutcome = "running"
	requestDone    requestOutcome = "done"
	requestUnknown requestOutcome = "unknown"
	requestLeft    requestOutcome = "left"
)

// underWayRequests are the changes under way, each with what is closed as it ends.
type underWayRequests struct {
	mu   sync.Mutex
	ends map[string]chan struct{}
	made int
}

// once does a change under its request's name, or answers for the one done
// under it before.
func (service *Service) once(ctx context.Context, asked appRequest, do func() (account.AppAnswer, requestOutcome)) account.AppAnswer {
	db, sum := service.records(), sha256.Sum256(canonical(asked.input))
	digest := hex.EncodeToString(sum[:])
	for {
		ended, began, clears, err := service.beginRequest(ctx, db, asked, digest)
		if err != nil {
			return refusedCall(http.StatusInternalServerError, "request_unkept", "The request couldn't be kept, so nothing was done.")
		}
		if began {
			answer, outcome := account.AppAnswer{}, requestUnknown
			func() {
				defer func() { service.endRequest(context.WithoutCancel(ctx), db, asked, answer, outcome, ended, clears) }()
				answer, outcome = do()
			}()
			return answer
		}
		person, action, input, state, answer := "", "", "", requestOutcome(""), []byte(nil)
		err = db.QueryRowContext(ctx, `SELECT user_id, action, input, state, answer FROM app_requests WHERE caller_id = ? AND callee_id = ? AND request = ?`,
			asked.caller, asked.callee, asked.request).Scan(&person, &action, &input, &state, &answer)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			continue
		case err != nil:
			return refusedCall(http.StatusInternalServerError, "request_unread", "The request made before couldn't be read, so nothing was done.")
		case person != asked.person:
			return refusedCall(http.StatusConflict, "request_done", "This request's name was used for another person. Nothing was done for this one.")
		case action != asked.action || input != digest:
			return refusedCall(http.StatusConflict, "request_differs", "This request's name was used with another action or input. Nothing was done for this one.")
		case state == requestDone && answer == nil:
			return refusedCall(http.StatusConflict, "request_done", "This request was done already; its answer was too long to keep.")
		case state == requestDone:
			return account.AppAnswer{Status: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: answer}
		case state == requestUnknown || ended == nil:
			return refusedCall(http.StatusConflict, "request_unknown",
				"This request ran before and didn't come to its end: look whether it was done, then ask under another name if it wasn't.")
		}
		select {
		case <-ended:
		case <-ctx.Done():
			return refusedCall(http.StatusConflict, "request_running", "This request is still under way.")
		}
	}
}

// beginRequest keeps a change as under way, where its name is free; else
// ended is what closes as the one under it ends, nil for one not under way.
func (service *Service) beginRequest(ctx context.Context, db *recordsFile, asked appRequest, digest string) (ended chan struct{}, began, clears bool, err error) {
	requests := &service.appRequests
	requests.mu.Lock()
	defer requests.mu.Unlock()
	kept, err := db.ExecContext(ctx, `INSERT INTO app_requests (caller_id, callee_id, request, user_id, action, input, state, at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, asked.caller, asked.callee, asked.request, asked.person, asked.action, digest,
		requestRunning, stamp(appNow()))
	if err != nil {
		return nil, false, false, err
	}
	if count, err := kept.RowsAffected(); err != nil || count == 0 {
		return requests.ends[asked.key()], false, false, err
	}
	if requests.ends == nil {
		requests.ends = map[string]chan struct{}{}
	}
	ended = make(chan struct{})
	requests.ends[asked.key()] = ended
	requests.made++
	return ended, true, requests.made%requestsCleared == 1, nil
}

// endRequest keeps what came of a change, and lets those waiting for it go on.
func (service *Service) endRequest(ctx context.Context, db *recordsFile, asked appRequest, answer account.AppAnswer, outcome requestOutcome,
	ended chan struct{}, clears bool) {
	where, named := ` WHERE caller_id = ? AND callee_id = ? AND request = ?`, []any{asked.caller, asked.callee, asked.request}
	if outcome == requestLeft {
		// dropped write: a name left taken is answered as not known, and never runs twice
		_, _ = db.ExecContext(ctx, `DELETE FROM app_requests`+where, named...)
	} else {
		body := any(nil)
		if outcome == requestDone && answer.Status == http.StatusOK && len(answer.Body) <= requestAnswer {
			body = answer.Body
		}
		// dropped write: as above
		_, _ = db.ExecContext(ctx, `UPDATE app_requests SET state = ?, answer = ?`+where, append([]any{outcome, body}, named...)...)
	}
	service.appRequests.mu.Lock()
	delete(service.appRequests.ends, asked.key())
	service.appRequests.mu.Unlock()
	close(ended)
	if clears {
		_, _ = db.ExecContext(ctx, `DELETE FROM app_requests WHERE at < ?`, stamp(appNow().Add(-requestLife)))
		_, _ = db.ExecContext(ctx, `DELETE FROM app_requests WHERE caller_id = ? AND rowid IN
			(SELECT rowid FROM app_requests WHERE caller_id = ? ORDER BY rowid DESC LIMIT -1 OFFSET ?)`, asked.caller, asked.caller, requestsKept)
	}
}

// canonical is an input as every way of writing it comes to: without its
// spaces, each object's keys in their order. A worker that asks again may
// have built the same one otherwise.
func canonical(input json.RawMessage) []byte {
	read, decoder := any(nil), json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	if decoder.Decode(&read) != nil {
		return input
	}
	written, err := json.Marshal(read)
	if err != nil {
		return input
	}
	return written
}
