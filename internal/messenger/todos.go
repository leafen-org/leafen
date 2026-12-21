package messenger

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// maxTodoTitle is how long a to-do's words of its own may be, as Slack's.
const maxTodoTitle = 500

// To-dos, as Slack's published to-dos API: todos.create makes one of a
// message (channel_id and message_ts — titled by the message's words) or of
// words of one's own (title), with a due time or none; todos.list reads them
// by status, sorted and a page at a time; todos.update marks one pending,
// completed or snoozed (put off until a time), moves its due time or changes
// its own words. todos.remove is the messenger's own, as Slack's client
// clears to-dos away ("정리") by its own: Slack's API keeps them, done. The
// person's other devices hear of each change on the live line.
func (w *web) registerTodos(api *slackapi.API) {
	api.Handle("todos.create", changing(w.todosCreate))
	api.Handle("todos.list", reading(w.todosList))
	api.Handle("todos.update", changing(w.todosUpdate))
	api.Handle("todos.remove", changing(w.todosRemove))
}

// todoID is a to-do's ID: Td and thirteen letters and digits.
func todoID() (string, error) { return ids.Named("Td", 13) }

// todoStatus is a to-do's status as Slack's: completed, snoozed while put
// off, pending.
func todoStatus(todo store.Todo, now time.Time) string {
	switch {
	case todo.Done:
		return "completed"
	case todo.SnoozedUntil > now.Unix():
		return "snoozed"
	}
	return "pending"
}

// todoObject is a to-do as Slack's answers have it — fields that don't apply
// left out, the permalink where the server's address is known —, and the
// message's words for its row and whether the message was deleted since
// (the messenger's own).
func todoObject(todo store.Todo, origin string, now time.Time) map[string]any {
	object := map[string]any{"id": todo.ID, "title": todo.Title, "status": todoStatus(todo, now), "date_created": todo.CreatedAt, "source_type": "manual"}
	if todo.DueAt != 0 {
		object["date_due"] = todo.DueAt
	}
	if todo.CompletedAt != 0 {
		object["date_completed"] = todo.CompletedAt
	}
	if object["status"] == "snoozed" {
		object["date_snoozed_until"] = todo.SnoozedUntil
	}
	if todo.File != "" {
		object["source_type"], object["file_id"], object["file_type"] = "file", todo.File, todo.FileType
	}
	// A list's item's (its right-click "이에 대한 리마인더 받기"), the messenger's own.
	if todo.Record != "" {
		object["source_type"], object["record_id"], object["file_title"] = "list_record", todo.Record, todo.FileTitle
	}
	if todo.ChannelID != "" {
		ts := store.TS(todo.TS)
		object["source_type"], object["channel_id"], object["message_ts"] = "message", todo.ChannelID, ts
		if origin != "" {
			object["permalink"] = origin + Prefix + "archives/" + todo.ChannelID + "/p" + strings.ReplaceAll(ts, ".", "")
		}
		object["text"] = todo.Text
		if todo.MessageGone {
			object["message_deleted"] = true
		}
		// Who wrote it (the messenger's own): one the reader hid has their
		// words covered in the to-do's row, as everywhere.
		if todo.Writer != "" {
			object["message_user"] = todo.Writer
		}
	}
	return object
}

// dueOf reads a due time in Unix seconds as Slack's checks it; "0" or none is
// no due time when clearing is allowed.
func dueOf(call *slackapi.Call, name string) (time.Time, bool, error) {
	raw := arg(call, name)
	if raw == "" {
		return time.Time{}, false, nil
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds < 0 || seconds > 4294967295 || seconds == 1 {
		return time.Time{}, true, slackapi.Refuse("invalid_arguments")
	}
	if seconds == 0 {
		return time.Time{}, true, nil
	}
	return time.Unix(seconds, 0), true, nil
}

// todosCreate is Slack's todos.create.
func (w *web) todosCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	due, given, err := dueOf(call, "date_due")
	if err != nil || given && due.IsZero() {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	title := arg(call, "title")
	channelID, ts := arg(call, "channel_id"), arg(call, "message_ts")
	if (channelID == "") != (ts == "") {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// A file's to-do (file_id, the messenger's own — a canvas's or a list's ⋮), titled by its name.
	if id := arg(call, "file_id"); id != "" {
		if channelID != "" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		// A list's item's (record_id), due when given.
		if record := arg(call, "record_id"); record != "" {
			return w.itemTodo(ctx, call, id, record, due)
		}
		return w.fileTodo(ctx, me, call, id)
	}
	var conversation, at int64
	if channelID != "" {
		call.Args["channel"], call.Args["ts"] = channelID, ts
		channel, message, err := w.message(ctx, me, call, "ts")
		if err != nil {
			return nil, err
		}
		conversation, at = channel.PK, message.TS
		if saved, err := me.data.TodoOn(ctx, me.user.PK, conversation, at); err != nil {
			return nil, err
		} else if saved != "" {
			return nil, slackapi.Refuse("already_saved")
		}
		// A message's to-do is titled by its words, whatever is given.
		title = strings.SplitN(message.Text, "\n", 2)[0]
		if runes := []rune(title); len(runes) > maxTodoTitle {
			title = string(runes[:maxTodoTitle])
		}
	} else {
		if title == "" {
			return nil, slackapi.Refuse("title_required")
		}
		if strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > maxTodoTitle {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	id, err := todoID()
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		id, err = writer.AddTodo(id, me.user.PK, title, due, conversation, at, w.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return w.answerTodo(ctx, me, call, id)
}

// todosList is Slack's todos.list: status pending (the default), completed,
// snoozed or all; sorted by date_due (the default) or date_created,
// ascending unless sort_direction is desc; limit 1 to 50 (20), a page after
// the cursor.
func (w *web) todosList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	status := cmp.Or(arg(call, "status"), "pending")
	if !slices.Contains([]string{"pending", "completed", "snoozed", "all"}, status) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	by, direction := cmp.Or(arg(call, "sort_by"), "date_due"), cmp.Or(arg(call, "sort_direction"), "asc")
	if by != "date_due" && by != "date_created" || direction != "asc" && direction != "desc" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	limit := 20
	if raw := arg(call, "limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 || limit > 50 {
			return nil, slackapi.Refuse("invalid_limit")
		}
	}
	now := w.now()
	todos, err := me.data.TodosIn(ctx, me.user.PK, status, now.Unix())
	if err != nil {
		return nil, err
	}
	key := func(todo store.Todo) int64 {
		if by == "date_created" {
			return todo.CreatedAt
		}
		// Those due at no time come last either way, as Slack's list.
		if todo.DueAt == 0 {
			if direction == "desc" {
				return -1 << 62
			}
			return 1 << 62
		}
		return todo.DueAt
	}
	slices.SortStableFunc(todos, func(a, b store.Todo) int {
		order := cmp.Compare(key(a), key(b))
		if direction == "desc" {
			order = -order
		}
		return cmp.Or(order, cmp.Compare(a.ID, b.ID))
	})
	// The cursor is where the last page ended — its key and its to-do's ID —,
	// so a page goes on from there though that to-do was finished meanwhile.
	from := 0
	if cursor := arg(call, "cursor"); cursor != "" {
		raw, id, ok := strings.Cut(cursor, "_")
		after, err := strconv.ParseInt(raw, 10, 64)
		if !ok || err != nil || id == "" {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		from = sort.Search(len(todos), func(at int) bool {
			order := cmp.Compare(key(todos[at]), after)
			if direction == "desc" {
				order = -order
			}
			return cmp.Or(order, cmp.Compare(todos[at].ID, id)) > 0
		})
	}
	origin, err := w.api.Origin(call)
	if err != nil {
		return nil, err
	}
	list, next := []map[string]any{}, ""
	for at := from; at < len(todos); at++ {
		if len(list) == limit {
			next = strconv.FormatInt(key(todos[at-1]), 10) + "_" + todos[at-1].ID
			break
		}
		list = append(list, todoObject(todos[at], origin, now))
	}
	return slackapi.Result{"todos": list, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// todosUpdate is Slack's todos.update: status pending, completed or snoozed
// (until date_snoozed_until), title (of one's own words alone), date_due ("0"
// takes it away).
func (w *web) todosUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "todo_id")
	todo, err := me.data.TodoOf(ctx, me.user.PK, id)
	if err != nil {
		return nil, found(err, "todo_not_found")
	}
	status := arg(call, "status")
	if status != "" && status != "pending" && status != "completed" && status != "snoozed" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	snoozed, snoozeGiven, err := dueOf(call, "date_snoozed_until")
	if err != nil {
		return nil, err
	}
	if status == "snoozed" && snoozed.IsZero() {
		return nil, slackapi.Refuse("date_snoozed_until_required")
	}
	due, dueGiven, err := dueOf(call, "date_due")
	if err != nil {
		return nil, err
	}
	var title *string
	if raw, given := call.Args["title"]; given && raw != nil {
		if todo.ChannelID != "" {
			return nil, slackapi.Refuse("title_not_editable")
		}
		words := arg(call, "title")
		if strings.TrimSpace(words) == "" || utf8.RuneCountInString(words) > maxTodoTitle {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		title = &words
	}
	if status == "" && !dueGiven && title == nil && !snoozeGiven {
		return nil, slackapi.Refuse("no_fields_to_update")
	}
	now := w.now()
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		switch status {
		case "pending", "completed":
			if err := writer.CompleteTodo(id, me.user.PK, status == "completed", now); err != nil {
				return err
			}
		case "snoozed":
			if err := writer.SnoozeTodo(id, me.user.PK, snoozed, now); err != nil {
				return err
			}
		}
		if !dueGiven && title == nil {
			return nil
		}
		var at *time.Time
		if dueGiven {
			at = &due
		}
		return writer.UpdateTodo(id, me.user.PK, at, title, now)
	})
	if err != nil {
		return nil, found(err, "todo_not_found")
	}
	return w.answerTodo(ctx, me, call, id)
}

func (w *web) todosRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "todo_id")
	err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.RemoveTodo(id, me.user.PK) })
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("todo_not_found")
	} else if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "todo_removed", "todo_id": id})
	return slackapi.Result{}, nil
}

// answerTodo answers a changed to-do and tells the person's devices.
func (w *web) answerTodo(ctx context.Context, me caller, call *slackapi.Call, id string) (slackapi.Result, error) {
	todo, err := me.data.TodoOf(ctx, me.user.PK, id)
	if err != nil {
		return nil, found(err, "todo_not_found")
	}
	origin, err := w.api.Origin(call)
	if err != nil {
		return nil, err
	}
	object := todoObject(todo, origin, w.now())
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "todo_changed", "todo": object})
	return slackapi.Result{"todo": object}, nil
}

// fileTodo makes the caller's to-do of a file they may read, titled by its
// name; one they have on it already is answered, open again.
func (w *web) fileTodo(ctx context.Context, me caller, call *slackapi.Call, id string) (slackapi.Result, error) {
	file, err := fileFor(ctx, me, me.user.PK, id)
	if err != nil {
		return nil, err
	}
	title := cmp.Or(file.Title, file.Name)
	if runes := []rune(title); len(runes) > maxTodoTitle {
		title = string(runes[:maxTodoTitle])
	}
	made, err := todoID()
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.AddFileTodo(made, me.user.PK, title, file.ID, w.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return w.answerTodo(ctx, me, call, made)
}
