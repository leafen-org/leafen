package v3

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

// A presentation's audience questions, as the original's Q&A: whoever
// presents it opens a session from the presenter view, its audience asks at
// the session's short address and votes on what others asked, the presenter
// shows one on the slides, and Tools › Q&A history lists the sessions that
// were. Leafen's resource beside Google's (the original's has no API); kept
// beside the presentation and gone with it.
//
// A session takes questions from the organization's people, or from anyone
// with its address (audienceAnyone) — as the original's "anyone" — who need
// no sign-in here: such a one is told apart by a key their page makes and
// keeps (audienceKeyHeader), which says which questions are theirs and which
// votes. What anyone may leave is bounded: a question's length, and a
// session's number of questions and of votes, taken only while it takes
// questions (audience_leave.go).

// Who may ask in a session.
const (
	audienceAnyone       = "anyone"
	audienceOrganization = "organization"
)

// audienceKeyHeader carries the key of a page with no sign-in.
const audienceKeyHeader = "X-Leafen-Audience-Key"

// audienceTextLimit is the longest a question may be, as the original's box allows.
const audienceTextLimit = 300

// audienceSessionLimit is the most questions one session keeps.
const audienceSessionLimit = 1000

// audienceCodeLetters are those a session's code is made of: no two alike to the eye.
const audienceCodeLetters = "abcdefghjkmnpqrstuvwxyz23456789"

func (api *API) audienceRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(audienceSessionsCreateHTTPMethod+" "+audienceSessionsCreatePath, api.startAudience)
	handle(audienceSessionsListHTTPMethod+" "+audienceSessionsListPath, api.listAudience)
	handle(audienceSessionsUpdateHTTPMethod+" "+audienceSessionsUpdatePath, api.updateAudience)
}

// audienceCode is a new session's code: eight of audienceCodeLetters.
func audienceCode() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	for at, one := range bytes {
		bytes[at] = audienceCodeLetters[int(one)%len(audienceCodeLetters)]
	}
	return string(bytes)
}

type audienceSession struct {
	id, fileID, presenter, code, audience, presented, started, ended string
	accepting                                                        bool
}

const audienceSessionSelect = `SELECT id, file_id, presenter_id, code, audience, accepting, presented_id, started_time, ended_time FROM audience_sessions`

func scanAudience(row scanner) (audienceSession, error) {
	var one audienceSession
	err := row.Scan(&one.id, &one.fileID, &one.presenter, &one.code, &one.audience, &one.accepting, &one.presented, &one.started, &one.ended)
	return one, err
}

// asker is who asks or votes: their account, or the key of their page with no sign-in.
func asker(request *http.Request, person member) string {
	if !person.anonymous() {
		return person.UserID
	}
	key := strings.TrimSpace(request.Header.Get(audienceKeyHeader))
	if key == "" || len(key) > 64 {
		return ""
	}
	return "~" + key
}

// audienceQuestions are a session's questions, the most liked first, each
// with its votes and whether it is the asker's own and how they voted.
func (api *API) audienceQuestions(ctx context.Context, person member, session audienceSession, who string) ([]audienceQuestionWire, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT q.id, q.text, q.asker_key, q.named, q.created_time, COALESCE(m.display_name, ''),
		q.likes, q.dislikes, COALESCE((SELECT v.value FROM audience_votes v WHERE v.question_id = q.id AND v.voter = ?), 0)
		FROM audience_questions q LEFT JOIN members m ON m.user_id = q.asker_id
		WHERE q.session_id = ? ORDER BY q.likes - q.dislikes DESC, q.created_time, q.id`, who, session.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []audienceQuestionWire{}
	for rows.Next() {
		var id, text, key, created, name string
		var named bool
		var likes, dislikes, vote int
		if err := rows.Scan(&id, &text, &key, &named, &created, &name, &likes, &dislikes, &vote); err != nil {
			return nil, err
		}
		if !named {
			name = ""
		}
		list = append(list, audienceQuestionWire{ID: id, Text: text, AskedBy: name, CreatedTime: created, Likes: likes, Dislikes: dislikes,
			MyVote: vote, Mine: who != "" && key == who, Presented: id == session.presented})
	}
	return list, rows.Err()
}

// audienceResource is a session as its presenter, its audience and its history see it.
func (api *API) audienceResource(ctx context.Context, person member, session audienceSession, who string) (audienceSessionWire, error) {
	questions, err := api.audienceQuestions(ctx, person, session, who)
	if err != nil {
		return audienceSessionWire{}, err
	}
	var title, presenter string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT f.name, COALESCE(m.display_name, '') FROM files f LEFT JOIN members m ON m.user_id = ?
		WHERE f.id = ?`, session.presenter, session.fileID).Scan(&title, &presenter); err != nil {
		return audienceSessionWire{}, err
	}
	link := "/office/qa/" + session.code
	if person.origin != "" {
		link = person.origin + link
	}
	return audienceSessionWire{Kind: "drive#audienceSession", ID: session.id, Code: session.code, Link: link, Audience: session.audience,
		Accepting: session.accepting && session.ended == "", Ended: session.ended != "", StartedTime: session.started, EndedTime: session.ended,
		Title: title, Presenter: presenter, Mine: session.presenter == person.UserID, Questions: questions}, nil
}

// startAudience opens a session for whoever may present the presentation —
// anyone who may read it —, ending any they had open on it, as the original's
// New session does.
func (api *API) startAudience(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	var wanted audienceSessionStartWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Audience != audienceAnyone && wanted.Audience != audienceOrganization {
		writeInvalid(response, "A session takes questions from anyone or from the organization.")
		return
	}
	ctx := request.Context()
	now := Now()
	session := audienceSession{id: NewID(), fileID: item.ID, presenter: person.UserID, code: audienceCode(), audience: wanted.Audience, started: now, accepting: true}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE audience_sessions SET ended_time = ?, accepting = 0 WHERE file_id = ? AND presenter_id = ? AND ended_time = ''`,
		now, item.ID, person.UserID); err != nil {
		writeBackendError(response)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audience_sessions (id, file_id, presenter_id, code, audience, started_time) VALUES (?, ?, ?, ?, ?, ?)`,
		session.id, session.fileID, session.presenter, session.code, session.audience, session.started); err != nil || tx.Commit() != nil {
		writeBackendError(response)
		return
	}
	api.answerAudience(response, request, person, session)
}

func (api *API) answerAudience(response http.ResponseWriter, request *http.Request, person member, session audienceSession) {
	resource, err := api.audienceResource(request.Context(), person, session, asker(request, person))
	if err != nil {
		writeBackendError(response)
		return
	}
	writeFields(response, fieldsOr(request, "*"), resource)
}

// listAudience is Tools › Q&A history: the presentation's sessions, the
// newest first — all of them to whoever may edit it, else their own.
func (api *API) listAudience(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	_, _, err := api.find(ctx, api.store.DB(), person, item.ID, "writer")
	editor := err == nil
	rows, err := api.store.DB().QueryContext(ctx, audienceSessionSelect+` WHERE file_id = ? AND (? OR presenter_id = ?) ORDER BY started_time DESC, id LIMIT 200`,
		item.ID, editor, person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	sessions := []audienceSession{}
	for rows.Next() {
		session, err := scanAudience(rows)
		if err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		sessions = append(sessions, session)
	}
	rows.Close()
	list := []audienceSessionWire{}
	for _, session := range sessions {
		resource, err := api.audienceResource(ctx, person, session, person.UserID)
		if err != nil {
			writeBackendError(response)
			return
		}
		list = append(list, resource)
	}
	writeFields(response, fieldsOr(request, "*"), audienceSessionListWire{Kind: "drive#audienceSessionList", Sessions: list})
}

// updateAudience is the presenter's: taking questions or not, a question
// shown on the slides or none, and the session ended.
func (api *API) updateAudience(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	session, err := scanAudience(api.store.DB().QueryRowContext(ctx, audienceSessionSelect+` WHERE id = ? AND file_id = ?`, request.PathValue("sessionId"), item.ID))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && session.presenter != person.UserID) {
		writeError(response, http.StatusNotFound, "notFound", "Session not found.")
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	var wanted audienceSessionChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Accepting != nil {
		session.accepting = *wanted.Accepting
	}
	if wanted.Presented != nil {
		session.presented = *wanted.Presented
		var found int
		if session.presented != "" && (api.store.DB().QueryRowContext(ctx, `SELECT 1 FROM audience_questions WHERE id = ? AND session_id = ?`,
			session.presented, session.id).Scan(&found) != nil) {
			writeInvalid(response, "No such question in the session.")
			return
		}
	}
	if wanted.Ended && session.ended == "" {
		session.ended, session.accepting, session.presented = Now(), false, ""
	}
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE audience_sessions SET accepting = ?, presented_id = ?, ended_time = ? WHERE id = ?`,
		session.accepting, session.presented, session.ended, session.id); err != nil {
		writeBackendError(response)
		return
	}
	api.answerAudience(response, request, person, session)
}

// audienceFor finds the session a code names for whoever may ask in it: one
// of the organization's people, or anyone with its address where it takes
// anyone's questions.
func (api *API) audienceFor(response http.ResponseWriter, request *http.Request, person member) (audienceSession, bool) {
	session, err := scanAudience(api.store.DB().QueryRowContext(request.Context(), audienceSessionSelect+` WHERE code = ?`, strings.ToLower(request.PathValue("code"))))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Session not found.")
		return session, false
	}
	if err != nil {
		writeBackendError(response)
		return session, false
	}
	if person.anonymous() && session.audience != audienceAnyone {
		writeUnsigned(response)
		return session, false
	}
	return session, true
}

// askedAudience is the session as its audience sees it.
func (api *API) askedAudience(response http.ResponseWriter, request *http.Request, person member) {
	if session, ok := api.audienceFor(response, request, person); ok {
		api.answerAudience(response, request, person, session)
	}
}

// askAudience puts a question in, while the session takes them.
func (api *API) askAudience(response http.ResponseWriter, request *http.Request, person member) {
	session, ok := api.audienceFor(response, request, person)
	if !ok {
		return
	}
	who := asker(request, person)
	var wanted audienceQuestionAskedWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	text := strings.TrimSpace(wanted.Text)
	switch {
	case who == "":
		writeInvalid(response, "A question needs who asks it.")
		return
	case text == "" || utf8.RuneCountInString(text) > audienceTextLimit:
		writeInvalid(response, "A question is 1 to 300 characters.")
		return
	}
	askerID := ""
	if !person.anonymous() {
		askerID = person.UserID
	}
	api.leaveInAudience(response, request, person, session, func(ctx context.Context, tx querier) error {
		return keepQuestion(ctx, tx, session, text, askerID, who, askerID != "" && !wanted.Anonymous)
	})
}

// voteAudience likes a question, dislikes it, or takes the vote back (0),
// while the session takes questions.
func (api *API) voteAudience(response http.ResponseWriter, request *http.Request, person member) {
	session, ok := api.audienceFor(response, request, person)
	if !ok {
		return
	}
	who := asker(request, person)
	var wanted audienceVoteWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if who == "" || wanted.Value < -1 || wanted.Value > 1 {
		writeInvalid(response, "A vote is 1, -1 or 0, by who gives it.")
		return
	}
	api.leaveInAudience(response, request, person, session, func(ctx context.Context, tx querier) error {
		return keepVote(ctx, tx, session, request.PathValue("questionId"), who, wanted.Value)
	})
}
