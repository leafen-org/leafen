package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// listsUpdate is Slack's slackLists.update: a list's name, description and
// whether it keeps tasks — and ours, whether it is a template.
func (w *web) listsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "id", "write")
	if err != nil {
		return nil, err
	}
	// Nothing to change is missing_arguments, as Slack's.
	if !slices.ContainsFunc([]string{"name", "description_blocks", "todo_mode", "template"}, func(name string) bool { return call.Args[name] != nil }) {
		return nil, slackapi.Refuse("missing_arguments")
	}
	title, err := listTitle(call)
	if err != nil {
		return nil, err
	}
	description, described, err := listDescription(call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.changeList(ctx, open, func(list *store.List, name *string) error {
		if title != "" {
			*name = title
		}
		if described {
			list.Description = description
		}
		if _, given := call.Args["template"]; given {
			list.Template = flag(call, "template")
		}
		if _, given := call.Args["todo_mode"]; given {
			if list.Tasks = flag(call, "todo_mode"); list.Tasks {
				columns, err := listdoc.Columns(listdoc.WithTasks(list.Columns))
				if err != nil {
					return err
				}
				list.Columns = columns
			}
		}
		return nil
	}, nil)
}
