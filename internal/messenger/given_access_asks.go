package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Asking for a canvas or a list: whoever may not open it and has its link — a
// tab of a conversation they are in, a message — asks to view it; whoever may
// only view it asks to edit it, or, a canvas, to comment on it, and asking
// again reminds. Its owner hears of it from the messenger's bot, with a button
// that gives what was asked and one that lets it be, as a request for another
// service's thing is answered (links.requests.decide). Who presses gives as
// they may give from its share window: where its sharing is kept to its owner,
// only the owner; the asker then hears from the bot that it was.

// givenService names the messenger's own requests among the buttons'
// values (access|messenger|<file>:<asker>[:<level>]|yes — one without a
// level is to view).
const givenService = "messenger"

// givenRank orders what may be asked of a canvas or a list, and had of one.
var givenRank = map[string]int{"read": 1, store.AccessComment: 2, "write": 3, "owner": 4}

// filesAccessRequest is the messenger's own files.access.request: someone
// asks a canvas's or a list's owner for access to it — to view it
// (access_level read, as one who may not open it does), to comment on it (a
// canvas's comment) or to edit it (write). Asked for what they have
// already, it is answered already_has_access; one not there, as for anyone,
// file_not_found.
func (w *web) filesAccessRequest(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if me.app != "" || me.bot != "" || me.remote != "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	file, err := me.data.FileByID(ctx, arg(call, "file"))
	if err != nil || file.Deleted || file.Org != me.workspace.Org || !file.Given() {
		return nil, errors.Join(found(err, "file_not_found"), slackapi.Refuse("file_not_found"))
	}
	level := arg(call, "access_level")
	if level == "" {
		level = "read"
	}
	if givenRank[level] == 0 || level == "owner" || level == store.AccessComment && file.Filetype != store.CanvasFiletype {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if had, err := w.givenLevel(ctx, me.data, me.user.PK, file); err != nil {
		return nil, err
	} else if givenRank[had] >= givenRank[level] {
		return nil, slackapi.Refuse("already_has_access")
	}
	owner, err := w.callerOf(ctx, me.data, me.workspace.ID, file.User)
	if err != nil {
		return nil, slackapi.Refuse("file_not_found")
	}
	language := w.writtenFor(ctx, owner.account.UserID)
	text, blocks := givenAskLines(language, file, me.user.ID, level, w.origin()+w.filePermalink(file, me.workspace.ID, "", ""))
	if _, told := w.tellSlackbot(context.WithoutCancel(ctx), owner, text, blocks); !told {
		return nil, errors.New("messenger: an access request wasn't told its owner")
	}
	return slackapi.Result{}, nil
}

// givenLevel is what a person may do with a canvas or a list: "" nothing,
// read, comment (a canvas they read and may comment on), write or owner.
func (w *web) givenLevel(ctx context.Context, data *store.Store, user int64, file store.File) (string, error) {
	access, err := data.FileAccess(ctx, user, file.PK)
	if err != nil || access != "read" || file.Filetype != store.CanvasFiletype {
		return access, err
	}
	if may, err := data.MayComment(ctx, user, file); err != nil || !may {
		return access, err
	}
	return store.AccessComment, nil
}

// givenAsks are the lines of a request by the level asked: what it asks, its
// owner's button that gives it, and what the asker hears once given.
var givenAsks = map[string]struct {
	asks, given func(title, who meant.Value) meant.Line
	grants      meant.Line
}{
	"read":              {meant.CardAsksAccess, meant.CardGivenAccess, meant.CardGrantsView},
	store.AccessComment: {meant.CardAsksComment, meant.CardGivenComment, meant.CardGrantsComment},
	"write":             {meant.CardAsksEdit, meant.CardGivenEdit, meant.CardGrantsEdit},
}

// givenAskLines are the owner's message of a request: who asks for what,
// and its buttons.
func givenAskLines(language string, file store.File, asker, level, address string) (string, []any) {
	title := cardTitle(file.Title)
	value := accessValuePrefix + givenService + "|" + file.ID + ":" + asker
	if level != "read" {
		value += ":" + level
	}
	value += "|"
	blocks := []any{
		map[string]any{"type": "rich_text", "elements": []any{askedSection(givenAsks[level].asks(title, meant.User(asker)), language, "title")}},
		map[string]any{"type": "actions", "elements": []any{
			askedButton(givenAsks[level].grants, language, "primary", value+"yes", ""),
			askedButton(meant.CardIgnores, language, "", value+"no", ""),
			askedButton(meant.CardOpens, language, "", "", address),
		}},
	}
	return accessRequested(language) + title.In(language), blocks
}

// accessRequested begins a request's words where a card isn't drawn.
func accessRequested(language string) string {
	if language == delivery.Korean {
		return "액세스 요청: "
	}
	return "Access request: "
}

// givenDecide answers a request for a canvas or a list as its owner (or
// whoever its share window lets give it) pressed: Grant gives the asker
// what they asked, as its share window would — never less than they have
// by then — and tells them; Ignore lets it be.
func (w *web) givenDecide(ctx context.Context, me caller, call *slackapi.Call, channel store.Channel, message store.Stored, asked, answer string) (slackapi.Result, error) {
	if !strings.Contains(message.Metadata, `"slackbot"`) || message.User != 0 {
		return nil, slackapi.Refuse("message_not_found")
	}
	fileID, rest, ok := strings.Cut(asked, ":")
	asker, level, _ := strings.Cut(rest, ":")
	if level == "" {
		level = "read"
	}
	if !ok || fileID == "" || asker == "" || givenRank[level] == 0 || level == "owner" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if answer == "yes" {
		file, access, err := w.givenByID(ctx, me, fileID)
		if err != nil {
			return nil, found(err, "file_not_found")
		}
		if access == "read" {
			return nil, slackapi.Refuse("restricted_action")
		}
		pk, _, err := me.data.UserPK(ctx, asker)
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		had, err := w.givenLevel(ctx, me.data, pk, file)
		if err != nil {
			return nil, err
		}
		if givenRank[had] < givenRank[level] {
			if _, err := w.accessSet(ctx, me, file, access, with(call, map[string]any{"user_ids": asker, "access_level": level})); err != nil {
				return nil, err
			}
			w.tellGiven(ctx, me, file, pk, level)
		}
	}
	return slackapi.Answer(linksRequestsDecideAnswer{Channel: channel.ID}), w.pressed(ctx, me, channel, message, answer)
}

// tellGiven has the messenger's bot tell someone that what they asked of a
// canvas or a list was given them, with it to open.
func (w *web) tellGiven(ctx context.Context, me caller, file store.File, user int64, level string) {
	asker, err := w.callerOf(ctx, me.data, me.workspace.ID, user)
	if err != nil {
		return
	}
	language, title := w.writtenFor(ctx, asker.account.UserID), cardTitle(file.Title)
	blocks := []any{
		map[string]any{"type": "rich_text", "elements": []any{askedSection(givenAsks[level].given(title, meant.User(me.user.ID)), language, "title")}},
		map[string]any{"type": "actions", "elements": []any{
			askedButton(meant.CardOpens, language, "", "", w.origin()+w.filePermalink(file, me.workspace.ID, "", "")),
		}},
	}
	w.tellSlackbot(context.WithoutCancel(ctx), asker, requestApproved(language)+title.In(language), blocks)
}
