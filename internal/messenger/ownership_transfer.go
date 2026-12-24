package messenger

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's primary owner handing it on to another of its full members,
// proven again to be them. A workspace has one at a time: whoever held it is
// one of its owners from then on, and only the new one can give it back.

// transferAction is what a proof for handing a workspace on names.
func transferAction(workspace string) string { return "messenger.workspace.transfer:" + workspace }

// workspaceOwnership says whether the caller may hand the workspace on.
func (w *web) workspaceOwnership(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.primaryOwner(ctx, call)
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) && refusal.Code == "not_primary_owner" {
		return slackapi.Result{"can_transfer": false}, nil
	} else if err != nil {
		return nil, err
	}
	return slackapi.Result{"can_transfer": true, "action": transferAction(me.workspace.ID)}, nil
}

// fullMember says whether someone is a full member of the workspace they were
// read of, with an account here: not a guest, nor someone invited who hasn't
// come. Its primary owner is one of them; whether their account may act is the
// server's to say (acting).
func fullMember(person store.Person) bool {
	return (person.Role == "member" || isAdmin(person.Role)) && person.Kind == "person" && !person.Deactivated && !person.Invited
}

// heir is whom a call hands the workspace on to (user_id): a full member
// whose account may act.
func (w *web) heir(ctx context.Context, me caller, call *slackapi.Call) (store.Person, error) {
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	switch {
	case err != nil:
		return person, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	case person.PK == me.user.PK:
		return person, slackapi.Refuse("cannot_be_self")
	case !fullMember(person):
		return person, slackapi.Refuse("not_a_full_member")
	}
	if acts, err := w.acting(ctx, []store.Person{person}, 1); err != nil {
		return person, err
	} else if len(acts) == 0 {
		return person, slackapi.Refuse("not_a_full_member")
	}
	return person, nil
}

func (w *web) workspaceTransfer(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.primaryOwner(ctx, call)
	if err != nil {
		return nil, err
	}
	to, err := w.heir(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if call.Token != nil || w.checks.TakeReauth == nil || call.Request == nil {
		return nil, slackapi.Refuse(account.ReauthRequired)
	}
	if err := w.checks.TakeReauth(call.Request, transferAction(me.workspace.ID)); errors.Is(err, account.ErrReauthRequired) {
		return nil, slackapi.Refuse(account.ReauthRequired)
	} else if err != nil {
		return nil, err
	}
	from, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.HandWorkspaceOn(me.workspace, from.PK, to.PK); err != nil {
			return err
		}
		return w.audit(writer, me, "owner_transferred", userEntity(to), map[string]any{"previous_role": to.Role})
	}); err != nil {
		return nil, err
	}
	err = errors.Join(w.placeChanged(ctx, me, to), w.placeChanged(ctx, me, from))
	for _, told := range []struct {
		who, by store.Person
		line    string
	}{{to, from, "to"}, {from, to, "from"}} {
		words := ownershipWords[w.writtenFor(ctx, told.who.AccountID)]
		theirs := caller{data: me.data, user: store.User{PK: told.who.PK, ID: told.who.ID}, workspace: me.workspace}
		w.tellOwn(ctx, theirs, fmt.Sprintf(words[told.line], told.by.Name(), me.workspace.Name), w.origin()+adminAddress(me.workspace.ID, "members"), words["open"])
	}
	return slackapi.Result{}, err
}

// adminAddress is the path one of a workspace's admin pages opens at.
func adminAddress(workspace, page string) string {
	return "/messenger/client/" + url.PathEscape(workspace) + "/admin/" + page
}

// ownershipWords are the lines both hear, in their own direct messages: who
// it is by (%[1]s) and of which workspace (%[2]s).
var ownershipWords = map[string]map[string]string{
	delivery.Korean: {"to": "%[1]s님이 %[2]s 워크스페이스의 소유권을 넘겨 이제 주 소유자입니다.", "from": "%[2]s 워크스페이스의 소유권을 %[1]s님에게 넘겼습니다. 이제 소유자입니다.",
		"open": "멤버 관리"},
	delivery.English: {"to": "%[1]s transferred the workspace %[2]s to you: you are its primary owner now.", "from": "You transferred the workspace %[2]s to %[1]s. You are one of its owners now.",
		"open": "Manage members"},
}

func (asked *question) ownership() error {
	// Its primary owner's alone: nobody else is asked for a yes it refuses.
	me, err := asked.web.primaryOwner(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	to, err := asked.web.heir(asked.ctx, me, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(to.Name())
	asked.add("워크스페이스의 주 소유자가 되고, 지금 주 소유자는 소유자가 됩니다. 새 주 소유자만 되돌릴 수 있습니다.",
		"They become the workspace’s primary owner, and the one there is now an owner. Only the new one can transfer it again.")
	return nil
}
