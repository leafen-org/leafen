package messenger

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A tab made of a file (setView's file_id): the agent's own page of HTML, put
// up by it and by nobody else, which the tab shares with the channel — on the
// line that says it was added, so it is found, searched and kept there as any
// file said there is. What someone else put up is theirs to share.

// ownPage is the file an agent makes a tab of. One of another's answers as
// one that isn't there, though the agent reads it where it was shared.
func (w *web) ownPage(ctx context.Context, me caller, channel store.Channel, id string) (store.File, error) {
	file, err := fileFor(ctx, me, me.user.PK, id)
	switch {
	case err != nil:
		return file, err
	case file.User != me.user.PK || file.StoredKey == "":
		return file, slackapi.Refuse("file_not_found")
	case file.Mimetype != "text/html":
		return file, slackapi.Refuse("invalid_file_type")
	case file.Size == 0:
		return file, slackapi.Refuse("file_empty")
	case file.Size > mostViewContent:
		return file, slackapi.Refuse("content_too_large")
	}
	words, err := w.pageWords(ctx, file)
	if err != nil {
		return file, slackapi.Refuse("file_content_fetch_failed")
	}
	if !utf8.ValidString(words) {
		return file, slackapi.Refuse("invalid_file_encoding")
	}
	if err := w.mayCarry(ctx, me, channel); err != nil {
		if isRefusal(err) {
			err = slackapi.Refuse("file_sharing_blocked")
		}
		return file, err
	}
	return file, nil
}

func (w *web) pageWords(ctx context.Context, file store.File) (string, error) {
	content, err := w.service.files.Open(ctx, file.StoredKey)
	if err != nil {
		return "", err
	}
	defer content.Close()
	read, err := io.ReadAll(io.LimitReader(content, mostViewContent))
	return string(read), err
}

// attached refuses a page that a tab of the channel already is: another of
// its agents', or one at its top.
func attached(ctx context.Context, me caller, channel store.Channel, views []store.AgentView, but, file string) error {
	for _, one := range views {
		if one.ID != but && keptBody(one).File == file {
			return slackapi.Refuse("file_already_attached")
		}
	}
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err == nil && slices.ContainsFunc(tabs, func(one store.Tab) bool { return one.Target == file }) {
		err = slackapi.Refuse("file_already_attached")
	}
	return err
}

func keptBody(view store.AgentView) viewBody {
	body := viewBody{}
	_ = json.Unmarshal([]byte(view.Body), &body)
	return body
}

// pageShown is the file a tab is, for whoever looks at it: as the agent that
// set the tab may read it now — and one somebody else put up, which a tab
// could be before they had to be the agent's own, only to those who read it
// themselves.
func pageShown(ctx context.Context, me caller, view store.AgentView, id string) (store.File, error) {
	file, err := fileFor(ctx, me, view.OwnerBot, id)
	if err == nil && file.User != view.OwnerBot {
		_, err = fileFor(ctx, me, me.user.PK, id)
	}
	if err == nil && file.StoredKey == "" {
		err = slackapi.Refuse("file_not_found")
	} else if err == nil && file.Size > mostViewContent {
		err = slackapi.Refuse("content_too_large")
	}
	return file, err
}

// tabNamed are a tab's name and key as they are said to someone; a list's or a
// canvas's is its title where its agent gave the tab none. A tab of somebody
// else's file, or of a list, that they may not open themselves has neither to
// them: the name an agent gives is as a rule the file's own. So has one of
// which that can't be told.
func (w *web) tabNamed(ctx context.Context, me caller, view store.AgentView, body viewBody) (name, key string) {
	id := cmpOr(body.File, cmpOr(body.List, body.Canvas))
	if id == "" {
		return view.Name, view.Key
	}
	file, err := me.data.FileByID(ctx, id)
	if err == nil && !file.Deleted && file.Given() && view.Name == "" {
		if may, err := me.data.MayReadFile(ctx, me.user.PK, file); err == nil && may {
			return file.Title, view.Key
		}
	}
	// What an agent made itself is called what it says, and it goes on knowing
	// what it set.
	if err == nil && file.User == view.OwnerBot || me.user.PK == view.OwnerBot {
		return view.Name, view.Key
	}
	if err == nil && !file.Deleted {
		if may, err := me.data.MayReadFile(ctx, me.user.PK, file); err == nil && may {
			return view.Name, view.Key
		}
	}
	return "", ""
}

// listThere says whether a list is one an agent may make a tab of: one it
// made, or one the channel was given.
func listThere(ctx context.Context, me caller, channel store.Channel, list store.File) (bool, error) {
	if list.User == me.user.PK || list.Home == channel.PK {
		return true, nil
	}
	grants, err := me.data.FileGrants(ctx, list.PK)
	return slices.ContainsFunc(grants, func(one store.FileGrant) bool { return one.Conversation == channel.PK }), err
}
