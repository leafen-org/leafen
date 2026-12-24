package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

// What a session's audience leaves in it — a question, a vote — is taken
// here alone, for those who leave it with no sign-in may be anyone and any
// number of them: only while the session takes questions (its presenter may
// stop taking them, or end it), and within what a session keeps — its
// questions (audienceSessionLimit) and its votes (audienceVotesLimit), one for
// each person and question: an account's, or a page's key with no sign-in.
// Past them the next is refused, saying why, and what was left stays as it
// was. A session's state and what it holds are read in the one transaction
// that makes the change, so that two at once can't both take the last room.

// audienceVotesLimit is the most votes one session keeps: ten for each
// question it may keep.
const audienceVotesLimit = 10 * audienceSessionLimit

// audienceRefused is what someone left in a session refused, as it is said.
type audienceRefused struct {
	status          int
	reason, message string
}

func (refused audienceRefused) Error() string { return refused.message }

var (
	audienceClosed      = audienceRefused{http.StatusForbidden, "sessionClosed", "The session no longer takes questions or votes."}
	audienceNoQuestions = audienceRefused{http.StatusForbidden, "sessionFull", "The session has as many questions as it keeps."}
	audienceNoVotes     = audienceRefused{http.StatusForbidden, "sessionFull", "The session has as many votes as it keeps."}
	audienceNoQuestion  = audienceRefused{http.StatusNotFound, "notFound", "Question not found."}
)

// leaveInAudience makes what someone leaves in a session, in one transaction
// that first finds the session still taking it: refused, it says why and
// changes nothing; made, it answers the session as they see it.
func (api *API) leaveInAudience(response http.ResponseWriter, request *http.Request, person member, session audienceSession,
	leave func(ctx context.Context, tx querier) error) {
	ctx := request.Context()
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		var accepting bool
		var ended string
		if err := tx.QueryRowContext(ctx, `SELECT accepting, ended_time FROM audience_sessions WHERE id = ?`, session.id).Scan(&accepting, &ended); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return audienceClosed
			}
			return err
		}
		if !accepting || ended != "" {
			return audienceClosed
		}
		return leave(ctx, tx)
	})
	var refused audienceRefused
	switch {
	case errors.As(err, &refused):
		writeError(response, refused.status, refused.reason, refused.message)
	case err != nil:
		writeBackendError(response, err)
	default:
		api.answerAudience(response, request, person, session)
	}
}

// keepQuestion keeps a question asked in a session, while it has room for one.
func keepQuestion(ctx context.Context, tx querier, session audienceSession, text, askerID, who string, named bool) error {
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM audience_questions WHERE session_id = ?`, session.id).Scan(&count); err != nil {
		return err
	}
	if count >= audienceSessionLimit {
		return audienceNoQuestions
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audience_questions (id, session_id, text, asker_id, asker_key, named, created_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		NewID(), session.id, text, askerID, who, named, Now())
	return err
}

// keepVote keeps who's vote on a question of the session — 1, -1, or 0 for
// none — and the question's tally of them with it: one that changes or takes
// back theirs always may, one new to the question while the session has room
// for it.
func keepVote(ctx context.Context, tx querier, session audienceSession, question, who string, value int) error {
	var had int
	err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT value FROM audience_votes WHERE question_id = q.id AND voter = ?), 0)
		FROM audience_questions q WHERE q.id = ? AND q.session_id = ?`, who, question, session.id).Scan(&had)
	if errors.Is(err, sql.ErrNoRows) {
		return audienceNoQuestion
	}
	if err != nil || had == value {
		return err
	}
	if had == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(likes + dislikes), 0) FROM audience_questions WHERE session_id = ?`, session.id).Scan(&count); err != nil {
			return err
		}
		if count >= audienceVotesLimit {
			return audienceNoVotes
		}
	}
	if value == 0 {
		_, err = tx.ExecContext(ctx, `DELETE FROM audience_votes WHERE question_id = ? AND voter = ?`, question, who)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO audience_votes (question_id, voter, value) VALUES (?, ?, ?)
			ON CONFLICT (question_id, voter) DO UPDATE SET value = excluded.value`, question, who, value)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE audience_questions SET likes = likes + (?1 > 0) - (?2 > 0), dislikes = dislikes + (?1 < 0) - (?2 < 0) WHERE id = ?3`,
		value, had, question)
	return err
}
