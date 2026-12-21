package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Whom a comment concerns, as Google's comments tell people: those its words
// name by @ and an address, the one it is given to as a task, the others in
// its thread, and whoever asked to be told of every comment on the file —
// its owner, unless they chose otherwise. Each person chooses for a file:
// all comments, those that concern them, or none.

// mention is an address a comment's words name, after @ (or + , as Google
// also reads one).
var mention = regexp.MustCompile(`(?:^|[\s(,;])[@+]([^\s@<>(),;]+@[^\s@<>(),;]+\.[^\s@<>(),;.!?:]+)`)

// mentioned are the people a comment's words name, by their addresses.
func mentioned(text string) []string {
	var addresses []string
	seen := map[string]bool{}
	for _, found := range mention.FindAllStringSubmatch(text, 50) {
		if address := found[1]; !seen[strings.ToLower(address)] {
			seen[strings.ToLower(address)] = true
			addresses = append(addresses, address)
		}
	}
	return addresses
}

// assigned is the account a task is given to by its address: someone who
// may open the file.
func (api *API) assigned(ctx context.Context, q querier, person member, item *file, address *string) (string, error) {
	if address == nil || strings.TrimSpace(*address) == "" {
		return "", nil
	}
	id, err := api.seenAs(ctx, person, strings.TrimSpace(*address))
	if err != nil {
		return "", err
	}
	if id == "" || !api.opens(ctx, q, item, id) {
		return "", invalid("The person a comment is assigned to must have access to the file.")
	}
	return id, nil
}

// opens says whether a person may open an item.
func (api *API) opens(ctx context.Context, q querier, item *file, userID string) bool {
	person := member{}
	person.UserID = userID
	if err := q.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, userID).Scan(
		&person.organizationID, &person.rootFolderID); err != nil {
		return false
	}
	role, err := api.role(ctx, q, person, item)
	return err == nil && role != ""
}

// noticeLine is how much of a comment its notice carries.
const noticeLine = 300

// tellComment tells the people a comment, or a reply in its thread,
// concerns. named are the accounts its words name (found before the
// transaction), assignee the one it is given to.
func (api *API) tellComment(ctx context.Context, q querier, person member, item *file, commentID, text, assignee string, named []string) error {
	// Why each is told, what concerns them most first.
	why := map[string]string{}
	var order []string
	add := func(userID, reason string) {
		if userID != "" && userID != person.UserID && why[userID] == "" {
			why[userID] = reason
			order = append(order, userID)
		}
	}
	add(assignee, "assigned")
	for _, id := range named {
		add(id, "mentioned")
	}
	collect := func(reason, query string, args ...any) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			add(id, reason)
		}
		return rows.Err()
	}
	if err := collect("replied", `SELECT author_id FROM comments WHERE id = ? UNION SELECT author_id FROM comment_replies WHERE comment_id = ? AND deleted = 0
		UNION SELECT assignee_id FROM comments WHERE id = ? AND assignee_id IS NOT NULL`, commentID, commentID, commentID); err != nil {
		return err
	}
	if err := collect("commented", `SELECT user_id FROM comment_levels WHERE file_id = ? AND level = 'all'
		UNION SELECT ? WHERE ? <> ''`, item.ID, item.Owner.String, item.Owner.String); err != nil {
		return err
	}
	if utf8.RuneCountInString(text) > noticeLine {
		text = string([]rune(text)[:noticeLine]) + "…"
	}
	for _, userID := range order {
		level, err := commentLevel(ctx, q, item, userID)
		if err != nil {
			return err
		}
		if level == "none" || level == "mine" && why[userID] == "commented" || !api.opens(ctx, q, item, userID) {
			continue
		}
		if err := tell(ctx, q, notice{user: userID, kind: "comment", file: item.ID, actor: person.UserID, role: why[userID], message: text, ref: commentID}); err != nil {
			return err
		}
	}
	return nil
}

// namedIn are the accounts a comment's words name.
func (api *API) namedIn(ctx context.Context, person member, text string) ([]string, error) {
	var ids []string
	for _, address := range mentioned(text) {
		id, err := api.seenAs(ctx, person, address)
		if err != nil {
			return nil, err
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// commentLevel is which comments on an item a person is told of.
func commentLevel(ctx context.Context, q querier, item *file, userID string) (string, error) {
	var level string
	err := q.QueryRowContext(ctx, `SELECT level FROM comment_levels WHERE file_id = ? AND user_id = ?`, item.ID, userID).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) {
		if item.Owner.Valid && item.Owner.String == userID {
			return "all", nil
		}
		return "mine", nil
	}
	return level, err
}

// commentLevelOf answers GET and PATCH files/{fileId}/commentNotifications
// (Leafen's: Google keeps it outside its API): which comments on the file
// the person is told of.
func (api *API) commentLevelOf(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	if request.Method == http.MethodPatch {
		var wanted commentNotificationsChangeWire
		if err := readJSON(request.Body, &wanted); err != nil {
			writeUnreadJSON(response, err)
			return
		}
		if wanted.Level != "all" && wanted.Level != "mine" && wanted.Level != "none" {
			writeInvalid(response, "The level must be all, mine or none.")
			return
		}
		if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO comment_levels (file_id, user_id, level) VALUES (?, ?, ?)
			ON CONFLICT (file_id, user_id) DO UPDATE SET level = excluded.level`, item.ID, person.UserID, wanted.Level); err != nil {
			writeBackendError(response)
			return
		}
	}
	level, err := commentLevel(ctx, api.store.DB(), item, person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, written(commentNotificationsWire{Kind: "drive#commentNotifications", Level: level}))
}

// commentMade records a comment's making on its file, as Google's does: the
// file was changed now, by its author.
func (api *API) commentMade(ctx context.Context, q querier, person member, item *file, now string) error {
	if _, err := q.ExecContext(ctx, `UPDATE files SET modified_time = ?, last_modifying_user_id = ? WHERE id = ?`, now, person.UserID, item.ID); err != nil {
		return err
	}
	if err := keepState(ctx, q, item.ID, person.UserID, "modified_by_me_time", now); err != nil {
		return err
	}
	return noteChange(ctx, q, item.ID)
}
