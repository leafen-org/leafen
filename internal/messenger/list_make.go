package messenger

import (
	"context"
	"strconv"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// madeList is a list as a call that makes one says it: its columns, what it is
// for and its first items, or another list's (copy_from_list_id).
type madeList struct {
	title string
	list  store.List
	items []store.ListItem
}

// listAsked reads the list a call makes.
func (w *web) listAsked(ctx context.Context, me caller, call *slackapi.Call) (madeList, error) {
	made := madeList{}
	var err error
	if made.title, err = listTitle(call); err != nil {
		return made, err
	}
	columns, withSchema, err := schemaArg(call)
	if err != nil {
		return made, slackapi.Refuse("invalid_schema")
	}
	description, _, err := listDescription(call)
	if err != nil {
		return made, err
	}
	copied := arg(call, "copy_from_list_id")
	if copied == "" && made.title == "" {
		return made, slackapi.Refuse("invalid_arguments")
	}
	made.list = store.List{Description: description, Tasks: flag(call, "todo_mode"), Template: flag(call, "template")}
	if copied != "" {
		if withSchema {
			return made, slackapi.Refuse("invalid_copy_and_schema_args")
		}
		from, err := w.listByID(ctx, me, copied)
		if err != nil {
			return made, err
		}
		if flag(call, "include_copied_list_records") {
			if made.items, err = me.data.ListItems(ctx, from.file.PK, false, 0, 0); err != nil {
				return made, err
			}
		}
		made.list.Columns, made.list.Views, made.list.CopiedFrom = from.list.Columns, from.list.Views, from.file.ID
		made.list.Tasks = made.list.Tasks || from.list.Tasks
		if description == "" {
			made.list.Description = from.list.Description
		}
		if made.title == "" {
			made.title = from.file.Title
		}
		return made, nil
	}
	if !withSchema {
		columns = listdoc.Default()
	}
	if made.list.Tasks {
		columns = listdoc.WithTasks(columns)
	}
	if made.list.Columns, err = listdoc.Columns(columns); err != nil {
		return made, badList(err)
	}
	// A list made on the screen begins with a few items to write in.
	if count, _ := strconv.Atoi(arg(call, "empty_items")); count > 0 {
		made.items = make([]store.ListItem, min(count, 10))
	}
	return made, nil
}

func (w *web) listsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.listsAllowed(ctx, me); err != nil {
		return nil, err
	}
	made, err := w.listAsked(ctx, me, call)
	if err != nil {
		return nil, err
	}
	file, err := w.keepList(ctx, me, made.title, made.list, made.items)
	if err != nil {
		return nil, err
	}
	schema := filled(made.list.Columns)
	return slackapi.Answer(listsCreateAnswer{ListID: file.ID, ListMetadata: listMadeMetadataWire{Schema: schema, SubtaskSchema: schema}}), nil
}

// listsFill, the messenger's own slackLists.fill, makes a list nothing is
// written in yet the one a call says, as slackLists.create takes it: a template
// chosen in a list just made, which keeps its address and whom it is shared
// with. One with anything in its items is refused, so none of it is lost.
func (w *web) listsFill(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	made, err := w.listAsked(ctx, open.me, call)
	if err != nil {
		return nil, err
	}
	if len(made.list.Views) == 0 {
		all, err := listdoc.AllItems(open.me.user.ID, w.now().Unix())
		if err != nil {
			return nil, err
		}
		made.list.Views = []listdoc.View{all}
	}
	if err := w.changeList(ctx, open, func(list *store.List, title *string) error {
		list.Columns, list.Views, list.Description, list.Tasks, *title = made.list.Columns, made.list.Views, made.list.Description, made.list.Tasks, made.title
		return nil
	}, func(writer *store.Writer, list store.List) error {
		empty, err := writer.EmptyList(open.file.PK)
		if err != nil {
			return err
		}
		if !empty {
			return slackapi.Refuse("list_not_empty")
		}
		return w.putItems(writer, open.me, open.file, list, made.items)
	}); err != nil {
		return nil, err
	}
	w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID, Whole: true}))
	return slackapi.Result{}, nil
}

// accessLacking, the messenger's own slackLists.access.lacking, says which of
// some people can't open a list: a window choosing whom to give an item says
// so by their names, before one is chosen.
func (w *web) accessLacking(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	asked, err := names(call, "user_ids")
	if err != nil || len(asked) > 200 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	lacking, err := w.cannotOpen(ctx, open, asked)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(listAccessLackingAnswer{WithoutAccess: lacking}), nil
}
