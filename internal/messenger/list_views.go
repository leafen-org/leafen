package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// listsViewsEdit changes one of a list's views, which everyone who opens it
// sees: operation "add", "update" (the view as it is to be), "move" (after
// another, or first), "default" (the one it opens on for those who chose
// none of their own) or "delete" (never the one of all its items).
func (w *web) listsViewsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "write")
	if err != nil {
		return nil, err
	}
	asked, operation, after := listdoc.View{}, arg(call, "operation"), arg(call, "after")
	if given, err := structured(call, "view", &asked); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	err = w.changeList(ctx, open, func(list *store.List, _ *string) error {
		views := slices.Clone(list.Views)
		at := slices.IndexFunc(views, func(view listdoc.View) bool { return view.ID == asked.ID })
		if operation != "add" && at < 0 {
			return slackapi.Refuse("view_not_found")
		}
		switch operation {
		case "add":
			if len(views) >= listdoc.MostViews {
				return slackapi.Refuse("over_view_maximum")
			}
			if asked.ID, err = ids.Named("View", 10); err != nil {
				return err
			}
			asked.AllItems, asked.Default, asked.CreatedBy, asked.CreatedAt = false, false, open.me.user.ID, w.now().Unix()
			if asked, err = asked.Check(list.Columns); err != nil {
				return err
			}
			views = append(views, asked)
		case "update":
			asked.AllItems, asked.Default, asked.CreatedBy, asked.CreatedAt = views[at].AllItems, views[at].Default, views[at].CreatedBy, views[at].CreatedAt
			if asked, err = asked.Check(list.Columns); err != nil {
				return err
			}
			views[at] = asked
		case "move":
			asked = views[at]
			views = putAfter(slices.Delete(views, at, at+1), asked, func(view listdoc.View) bool { return view.ID == after }, false)
		case "default":
			for one := range views {
				views[one].Default = one == at
			}
			asked = views[at]
		case "delete":
			if views[at].AllItems {
				return slackapi.Refuse("invalid_arguments")
			}
			views = slices.Delete(views, at, at+1)
		default:
			return slackapi.Refuse("invalid_arguments")
		}
		list.Views = views
		return nil
	}, nil)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(listViewAnswer{View: asked}), nil
}
