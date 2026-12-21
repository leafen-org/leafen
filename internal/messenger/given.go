package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// mostShared is how many people or channels one call gives a canvas or a
// list to, as Slack's.
const mostShared = 20

// givenByID is a canvas or a list as a person may open it, and what they may
// do: "read", "write" or "owner" — ErrNotFound for one that is gone or that
// they may not open.
func (w *web) givenByID(ctx context.Context, me caller, id string) (store.File, string, error) {
	file, err := me.data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.Org != me.workspace.Org || !file.Given()) {
		err = store.ErrNotFound
	}
	if err != nil {
		return file, "", err
	}
	access, err := me.data.FileAccess(ctx, me.user.PK, file.PK)
	if err == nil && access == "" {
		err = store.ErrNotFound
	}
	return file, access, err
}

// shared reads whom a call names: people (user_ids) or channels
// (channel_ids), never both. A direct message takes a canvas or a list by its people.
func (w *web) shared(ctx context.Context, me caller, call *slackapi.Call) ([]store.FileGrant, error) {
	users, err := names(call, "user_ids")
	if err != nil {
		return nil, err
	}
	channels, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	if (len(users) == 0) == (len(channels) == 0) || len(users)+len(channels) > mostShared {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	grants := []store.FileGrant{}
	for _, id := range users {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil, slackapi.Refuse("user_not_found")
		} else if err != nil {
			return nil, err
		}
		grants = append(grants, store.FileGrant{User: person.PK})
	}
	for _, id := range channels {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && channel.Kind != "public" && channel.Kind != "private") {
			return nil, slackapi.Refuse("channel_not_found")
		} else if err != nil {
			return nil, err
		}
		grants = append(grants, store.FileGrant{Conversation: channel.PK})
	}
	return grants, nil
}

// accessSet lets people or channels open a canvas or a list (read), comment
// on a canvas too (comment), edit it (write), or makes one person its owner — as its owner alone may. With
// everyone, it is what anybody of the organization with its link may do.
func (w *web) accessSet(ctx context.Context, me caller, file store.File, access string, call *slackapi.Call) (slackapi.Result, error) {
	if err := w.shareAllowed(ctx, me, file); err != nil {
		return nil, err
	}
	level, comments := arg(call, "access_level"), false
	if level == store.AccessComment && file.Filetype == store.CanvasFiletype {
		level, comments = "read", true
	}
	if level != "read" && level != "write" && level != "owner" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if flag(call, "everyone") {
		if level == "owner" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		return w.givenAccess(ctx, me, file, func(writer *store.Writer) error { return writer.SetFileEveryone(file.PK, level, comments) })
	}
	if file.Home != 0 && level != "owner" && me.app != "" {
		// To an app a channel's own canvas is its members' alone, as Slack
		// answers; a person gives it to others from its window, as there.
		return nil, slackapi.Refuse("canvas_not_found")
	}
	grants, err := w.shared(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if level == "owner" {
		if len(grants) != 1 || grants[0].User == 0 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		if access != "owner" {
			return nil, slackapi.Refuse("restricted_action")
		}
		return w.givenAccess(ctx, me, file, func(writer *store.Writer) error { return writer.SetFileOwner(file.PK, grants[0].User) })
	}
	return w.givenAccess(ctx, me, file, func(writer *store.Writer) error {
		for _, grant := range grants {
			if grant.User == file.User && grant.User != 0 {
				continue
			}
			grant.Access, grant.Comments = level, comments
			if err := writer.GrantFile(file.PK, grant); err != nil {
				return err
			}
		}
		return nil
	})
}

// accessDelete takes back what people or channels were given of a canvas or
// a list, or, with everyone, what its link gave.
func (w *web) accessDelete(ctx context.Context, me caller, file store.File, call *slackapi.Call) (slackapi.Result, error) {
	if err := w.shareAllowed(ctx, me, file); err != nil {
		return nil, err
	}
	if flag(call, "everyone") {
		return w.givenAccess(ctx, me, file, func(writer *store.Writer) error { return writer.SetFileEveryone(file.PK, "", false) })
	}
	grants, err := w.shared(ctx, me, call)
	if err != nil {
		return nil, err
	}
	return w.givenAccess(ctx, me, file, func(writer *store.Writer) error {
		for _, grant := range grants {
			if err := writer.GrantFile(file.PK, grant); err != nil {
				return err
			}
		}
		return nil
	})
}

// givenAccess changes who may open a canvas or a list: those who had it open
// find out at once, and everyone it reaches or reached hears it changed.
func (w *web) givenAccess(ctx context.Context, me caller, file store.File, change func(*store.Writer) error) (slackapi.Result, error) {
	w.announceGiven(ctx, me, file)
	if err := me.data.Write(ctx, change); err != nil {
		return nil, err
	}
	w.canvases.recheck(file.ID)
	w.live.SendWatching(file.ID, w.live.Watchers(file.ID), realtime.Event{"type": "file_access_changed", "file_id": file.ID})
	w.announceGiven(ctx, me, file)
	return slackapi.Result{}, nil
}

// limitSharing keeps sharing a canvas or a list to its owner, or lets those
// who edit it share it too ("소유자만 공유할 수 있음"), as its owner says.
func (w *web) limitSharing(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.commented(ctx, call)
	if err != nil {
		return nil, err
	}
	if file.User != me.user.PK {
		return nil, slackapi.Refuse("restricted_action")
	}
	return w.givenAccess(ctx, me, file, func(writer *store.Writer) error {
		return writer.SetOwnerShares(file.PK, flag(call, "owner_only"))
	})
}

// limited names a canvas or a list, and who may share it from then on.
func (asked *question) limited() error {
	file, _, err := asked.web.givenByID(asked.ctx, asked.me, arg(asked.call, "file"))
	if err != nil {
		return err
	}
	asked.to = quoted(file.Title)
	if flag(asked.call, "owner_only") {
		asked.add("공유할 수 있는 사람: 소유자만", "Who can share it: only its owner")
	} else {
		asked.add("공유할 수 있는 사람: 편집할 수 있는 모두", "Who can share it: everyone who can edit it")
	}
	return nil
}

// sharing is whom a canvas or a list is given to, as its windows show it.
func (w *web) sharing(ctx context.Context, me caller, grants []store.FileGrant, people map[int64]store.Person) (users, channels []map[string]any) {
	users, channels = []map[string]any{}, []map[string]any{}
	for _, grant := range grants {
		if person, ok := people[grant.User]; ok {
			users = append(users, map[string]any{"id": person.ID, "access": grant.Level()})
		}
		if grant.Conversation == 0 {
			continue
		}
		// A channel the caller doesn't read is only counted.
		shown := map[string]any{"access": grant.Level()}
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, grant.Conversation); err == nil && (channel.IsMember || channel.Kind == "public") {
			shown["id"] = channel.ID
		}
		channels = append(channels, shown)
	}
	return users, channels
}

// announceGiven tells everyone a canvas or a list reaches that something
// about it changed besides what is in it; their screens read it again.
func (w *web) announceGiven(ctx context.Context, me caller, file store.File) {
	if accounts, err := me.data.FileAccounts(ctx, file.PK); err == nil {
		changed := realtime.Event{"type": "file_change", "file_id": file.ID, "file": map[string]any{"id": file.ID}, "event_ts": store.TS(w.now().UnixMicro())}
		w.placeFileEvent(ctx, me.data, file, me.workspace.ID, nil, changed)
		w.live.Send(accounts, changed)
		w.tellServers(ctx, me.data, file.ID, changed)
	}
}

// mayDelete refuses deleting a canvas or a list to anyone but its owner and
// a workspace's admins.
func (w *web) mayDelete(ctx context.Context, me caller, access string) error {
	if access == "owner" {
		return nil
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err == nil && self.Role != "primary_owner" && self.Role != "owner" && self.Role != "admin" {
		err = slackapi.Refuse("restricted_action")
	}
	return err
}
