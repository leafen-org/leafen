//go:build wasip1

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// The requests and their history, in the app's own data (data/*.sql), whose
// triggers hold every change to the rules. People change them only through
// the functions of main.go, and who a person is comes from the server.

// request is a request as the screen reads it.
type request struct {
	ID            string  `json:"id"`
	Workspace     string  `json:"workspace"`
	WorkspaceName string  `json:"workspaceName"`
	Status        string  `json:"status"`
	Title         string  `json:"title"`
	Requester     string  `json:"requester"`
	RequesterName string  `json:"requesterName"`
	Approver      string  `json:"approver"`
	ApproverName  string  `json:"approverName"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	Reason        string  `json:"reason"`
	Page          string  `json:"page"`
	Note          string  `json:"note"`
	Round         int     `json:"round"`
	ActedAt       string  `json:"actedAt"`
	CreatedAt     string  `json:"createdAt"`
	SentAt        string  `json:"sentAt"`
	// Stuck says its approver can't decide it now: their account is off, or
	// the app isn't open to them.
	Stuck bool `json:"stuck,omitempty"`
}

const requestColumns = `id, workspace, workspace_name, status, title, requester, requester_name, approver, approver_name, amount, currency, ` +
	`reason, page, note, round, acted_at, created_at, sent_at`

// into reads a row's values in order.
func into(row []json.RawMessage, places ...any) error {
	if len(row) != len(places) {
		return errors.New("the data reads otherwise than it was asked")
	}
	for index, place := range places {
		if err := json.Unmarshal(row[index], place); err != nil {
			return err
		}
	}
	return nil
}

// requestsWhere reads the requests a condition holds for, with what follows
// it (an order, a limit).
func requestsWhere(rest string, args ...any) ([]request, error) {
	read, err := rows(`SELECT `+requestColumns+` FROM requests WHERE `+rest, args...)
	if err != nil {
		return nil, err
	}
	found := make([]request, 0, len(read))
	for _, row := range read {
		each := request{}
		if err := into(row, &each.ID, &each.Workspace, &each.WorkspaceName, &each.Status, &each.Title, &each.Requester, &each.RequesterName,
			&each.Approver, &each.ApproverName, &each.Amount, &each.Currency, &each.Reason, &each.Page, &each.Note, &each.Round,
			&each.ActedAt, &each.CreatedAt, &each.SentAt); err != nil {
			return nil, err
		}
		found = append(found, each)
	}
	return found, nil
}

// requestWindow reads a window of the requests a condition holds for, in an
// order, and says whether more follow: as many as limit, fewer where their
// reasons — as long as a person writes them — would fill one answer of the
// app's data, the next window going on from the last one read.
func requestWindow(condition, order string, limit int, args ...any) ([]request, bool, error) {
	for {
		found, err := requestsWhere(condition+` ORDER BY `+order+` LIMIT ?`, append(append([]any{}, args...), limit+1)...)
		if err != nil && limit > 1 {
			limit = max(limit/4, 1)
			continue
		}
		if err != nil {
			return nil, false, err
		}
		return found[:min(len(found), limit)], len(found) > limit, nil
	}
}

// wordsFew is the search of the request words index (data/5-found.sql) for
// text, where the index can find it — three letters or more — and finds few
// enough requests that reading them is less than walking a person's requests
// in order until a window of them hold the text; "" where it is not.
func wordsFew(text string, window int) (string, error) {
	if utf8.RuneCountInString(text) < 3 {
		return "", nil
	}
	words := `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
	found, err := rows(`SELECT (SELECT count(*) FROM (SELECT rowid FROM request_words WHERE request_words MATCH ? LIMIT ?)),
		(SELECT coalesce(SUM(n), 0) FROM request_counts)`, words, wordsRead+1)
	count, all := 0, 0
	if err != nil || len(found) != 1 || into(found[0], &count, &all) != nil {
		return "", err
	}
	// Walking, a window of what count of all hold takes some window × all
	// ÷ count requests read; by the index, count.
	if count > wordsRead || count*count > window*all {
		return "", nil
	}
	return words, nil
}

// wordsRead is the most requests a search reads by the index.
const wordsRead = 20000

func findRequest(id string) (request, bool, error) {
	found, err := requestsWhere(`id = ?`, id)
	if err != nil || len(found) != 1 {
		return request{}, false, err
	}
	return found[0], true, nil
}

// event is a line of a request's history.
type event struct {
	Round        int     `json:"round"`
	What         string  `json:"what"`
	By           string  `json:"by"`
	ByName       string  `json:"byName"`
	At           string  `json:"at"`
	Title        string  `json:"title"`
	ApproverName string  `json:"approverName"`
	Amount       float64 `json:"amount"`
	Currency     string  `json:"currency"`
	Note         string  `json:"note"`
}

func historyOf(id string) ([]event, error) {
	read, err := rows(`SELECT round, what, by, by_name, at, title, approver_name, amount, currency, note FROM events WHERE request = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	events := make([]event, 0, len(read))
	for _, row := range read {
		each := event{}
		if err := into(row, &each.Round, &each.What, &each.By, &each.ByName, &each.At, &each.Title, &each.ApproverName, &each.Amount,
			&each.Currency, &each.Note); err != nil {
			return nil, err
		}
		events = append(events, each)
	}
	return events, nil
}

// refusedFor is the rule's own sentence where the data refused a change for
// one, "" where it failed otherwise.
func refusedFor(err error) string {
	for _, rule := range []string{"it was already decided", "it was already sent", "only your own draft can be sent", "only its approver decides it",
		"only its requester withdraws it", "a request stays as it was sent", "only your own draft can be deleted"} {
		if err != nil && strings.Contains(err.Error(), rule) {
			return rule
		}
	}
	return ""
}

func newID() string { return strings.ToLower(rand.Text()) }
