package store

import (
	"context"
	"encoding/json"
	"time"
)

// stepAnswersNamed keeps what each question an answer answers was called
// then, so the answers of a question taken out later still have a name.
const stepAnswersNamed = `
ALTER TABLE workflow_answers ADD COLUMN labels TEXT NOT NULL DEFAULT '{}';
`

// Answered keeps what someone answered in a form, with what its questions
// were called.
func (w *Writer) Answered(run Run, step string, user int64, answers any, labels map[string]string, at time.Time) error {
	kept, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	named, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO workflow_answers (run, workflow, step, user, answers, labels, answered_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.Workflow, step, user, string(kept), string(named), at.Unix())
	return err
}

// FormAnswer is what someone answered in a workflow's form.
type FormAnswer struct {
	// Row is its place among them, for reading on after it.
	Row     int64
	Step    string
	User    int64
	Answers string
	// Labels are what its questions were called then, by their IDs.
	Labels string
	At     int64
}

// FormAnswerCount is how many answers a workflow's forms have, and the
// steps they answered, in order.
func (store *Store) FormAnswerCount(ctx context.Context, workflow string) (int, []string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT step, count(*) FROM workflow_answers WHERE workflow = ? GROUP BY step ORDER BY step`, workflow)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	total, steps := 0, []string{}
	for rows.Next() {
		var step string
		var count int
		if err := rows.Scan(&step, &count); err != nil {
			return 0, nil, err
		}
		total, steps = total+count, append(steps, step)
	}
	return total, steps, rows.Err()
}

// FormAnswersOf are a page of a step's answers, the oldest first, after one
// (its time and row, 0s for the first).
func (store *Store) FormAnswersOf(ctx context.Context, workflow, step string, afterAt, afterRow int64, limit int) ([]FormAnswer, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT rowid, step, user, answers, labels, answered_at FROM workflow_answers
		WHERE workflow = ? AND step = ? AND (answered_at, rowid) > (?, ?) ORDER BY answered_at, rowid LIMIT ?`, workflow, step, afterAt, afterRow, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := []FormAnswer{}
	for rows.Next() {
		one := FormAnswer{}
		if err := rows.Scan(&one.Row, &one.Step, &one.User, &one.Answers, &one.Labels, &one.At); err != nil {
			return nil, err
		}
		page = append(page, one)
	}
	return page, rows.Err()
}
