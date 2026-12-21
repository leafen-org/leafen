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
// messages), ims —, its permalink, and Slack's other fields of a file.
func (w *web) wholeFile(ctx context.Context, me caller, file store.File, people map[int64]store.Person) (map[string]any, error) {
	object := w.fileObject(ctx, file, people)
	if file.Deleted {
		return object, nil
	}
	where, err := w.fileShares(ctx, me, file, object)
	if err != nil {
		return nil, err
	}
	object["channels"], object["groups"], object["ims"] = where.channels, where.groups, where.ims
	object["is_public"] = len(where.channels) > 0
	object["user_team"] = me.workspace.ID
	object["editable"] = editableMode(file)
	object["display_as_bot"] = false
	object["username"] = ""
	object["file_access"] = "visible"
	if _, said := object["has_rich_preview"]; !said {
		object["has_rich_preview"] = false
	}
	if _, said := object["public_url_shared"]; !said {
		object["public_url_shared"] = false
	}
	object["permalink"] = w.filePermalink(file, me.workspace.ID, where.first, object)
	return object, nil
}

// filePermalink is where a file opens in the messenger: a canvas's or a
// list's own page, else the first message it is on that the person may
// read, else its own address.
func (w *web) filePermalink(file store.File, team, first string, object map[string]any) string {
	switch {
	case file.Given() && file.Filetype == store.ListFiletype:
		return Prefix + "lists/" + team + "/" + file.ID
	case file.Given():
		return Prefix + "docs/" + team + "/" + file.ID
	case first != "":
		return first
	}
	link, _ := object["url_private"].(string)
	return link
}

// messageLink is a message's own address in the messenger.
func messageLink(channel string, ts int64) string {
	return Prefix + "archives/" + channel + "/p" + strings.ReplaceAll(store.TS(ts), ".", "")
}
