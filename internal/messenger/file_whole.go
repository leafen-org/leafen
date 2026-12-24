package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// wholeFile is a file as Slack's files.info, search.files and
// files.sharedPublicURL answer it to one person: what every answer says of
// it (fileObject), where it shows that they may read — shares, and the
// conversations by kind: channels, groups (private channels and group
// messages), ims —, its permalink, and the Web API's other fields of a file.
func (w *web) wholeFile(ctx context.Context, me caller, file store.File, people map[int64]store.Person) (fileWire, error) {
	object := w.fileRecord(ctx, file, people)
	if file.Deleted {
		return object, nil
	}
	where, err := w.fileShares(ctx, me, file)
	if err != nil {
		return object, err
	}
	object.Shares, object.Channels, object.Groups, object.IMs = where.shares, where.channels, where.groups, where.ims
	public, editable, no, none := len(where.channels) > 0, editableMode(file), false, ""
	object.IsPublic, object.Editable, object.DisplayAsBot, object.Username = &public, &editable, &no, &none
	object.UserTeam, object.FileAccess = me.workspace.ID, "visible"
	if object.HasRichPreview == nil {
		object.HasRichPreview = &no
	}
	if object.PublicURLShared == nil {
		object.PublicURLShared = &no
	}
	address := ""
	if object.URLPrivate != nil {
		address = *object.URLPrivate
	}
	link := w.filePermalink(file, me.workspace.ID, where.first, address)
	object.Permalink = &link
	return object, nil
}

// filePermalink is where a file opens in the messenger: a canvas's or a
// list's own page, else the first message it is on that the person may
// read, else its own address.
func (w *web) filePermalink(file store.File, team, first, address string) string {
	switch {
	case file.Given() && file.Filetype == store.ListFiletype:
		return Prefix + "lists/" + team + "/" + file.ID
	case file.Given():
		return Prefix + "docs/" + team + "/" + file.ID
	case first != "":
		return first
	}
	return address
}

// messageLink is a message's own address in the messenger.
func messageLink(channel string, ts int64) string {
	return Prefix + "archives/" + channel + "/p" + strings.ReplaceAll(store.TS(ts), ".", "")
}
