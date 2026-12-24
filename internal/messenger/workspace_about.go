package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What every member of a workspace may know of it: since when it is there,
// who looks after it, and how long what is said in it is kept.

// keptSpan is for how many days something is kept (0 for good), and whether
// what was changed or deleted meanwhile is too.
type keptSpan struct {
	Days int  `json:"days"`
	Gone bool `json:"gone"`
}

func (w *web) workspaceAbout(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	created, err := me.data.WorkspaceCreated(ctx, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	rules, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	admins := []map[string]any{}
	for _, one := range members {
		if !isAdmin(one.Role) || one.Deactivated || one.LeftAt != 0 {
			continue
		}
		email := one.Profile.Email
		if set.Emails == "none" {
			email = ""
		}
		admins = append(admins, map[string]any{"id": one.ID, "name": one.Name(), "email": email, "role": one.Role})
	}
	kept := map[string]keptSpan{"files": {rules.KeepFiles, set.FilesKeepDeleted}, "canvases": {set.CanvasDays, set.CanvasKeepDeleted}}
	each := keeps{rules: rules, settings: set}
	for name, kind := range map[string]string{"public": "public", "private": "private", "dms": "im"} {
		kept[name] = keptSpan{each.messageDays(kind), set.Retention[name].Edits}
	}
	return slackapi.Result{"name": me.workspace.Name, "url": w.workspaceURL(me.workspace.Domain), "created": created,
		"admins": admins, "kept": kept, "override": set.RetentionOverride}, nil
}
