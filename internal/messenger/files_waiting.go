package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The files a draft or a scheduled message waits with. A draft's are its
// box's: uploads yet to be made files, and files there are already. A
// scheduled message's are files from the moment it is scheduled, its writer's
// own and in no conversation, so they wait as long as it does. Neither gives
// anyone anything: each is looked at again, as its writer, when it goes — one
// deleted since, or no longer theirs to read, stays behind.

// waitingFile is one of them, by what its card says. A clip carries what it is
// too.
type waitingFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Title and Alt are its details, as they are edited in the box.
	Title string     `json:"title,omitempty"`
	Alt   string     `json:"alt_txt,omitempty"`
	Media *clipMedia `json:"media,omitempty"`
	Thumb string     `json:"thumb,omitempty"`
	// Given is what a canvas or a list is, which goes as its link.
	Given string `json:"given,omitempty"`
	// Picked is one there was already, another's perhaps.
	Picked bool `json:"picked,omitempty"`
	// Mimetype and URL are what kind it is and where its bytes are, for its
	// writer to see; they are answered, and never kept.
	Mimetype string `json:"mimetype,omitempty"`
	URL      string `json:"url,omitempty"`
}

// mostFiles is how many files a message takes.
const mostFiles = 10

// filesScope is what an app needs to put files in what it writes.
const filesScope = "files:write"

// mayPutFiles refuses files in what an app writes where it may write words
// alone.
func mayPutFiles(call *slackapi.Call) error {
	if call.Token != nil && !call.Token.Scopes[filesScope] {
		return &slackapi.Error{Code: "missing_scope", Needed: filesScope}
	}
	return nil
}

// draftFiles reads the files waiting in a draft's box (files): "" when the
// call doesn't say, which leaves the draft's as they are.
func draftFiles(call *slackapi.Call) (string, error) {
	waiting := []waitingFile{}
	if given, err := structured(call, "files", &waiting); err != nil || !given {
		return "", err
	}
	if len(waiting) > mostFiles {
		return "", slackapi.Refuse("too_many_files")
	}
	if len(waiting) > 0 {
		if err := mayPutFiles(call); err != nil {
			return "", err
		}
	}
	return keptWaiting(waiting)
}

// keptWaiting are waiting files as a draft keeps them.
func keptWaiting(files []waitingFile) (string, error) {
	kept := make([]waitingFile, len(files))
	for at, one := range files {
		one.Mimetype, one.URL = "", ""
		kept[at] = one
	}
	raw, err := json.Marshal(kept)
	return string(raw), err
}

// waitingOf is a file there is, as one of someone's (user) waiting. shown gives
// its address too.
func (w *web) waitingOf(ctx context.Context, user int64, file store.File, shown bool) waitingFile {
	one := waitingFile{Picked: file.User != user, ID: file.ID, Name: file.Name, Size: file.Size, Title: file.Title, Alt: file.Alt, Media: mediaOf(file), Given: givenKind(file), Mimetype: file.Mimetype}
	if shown && one.Given == "" {
		if object := w.fileRecord(ctx, file, nil); object.URLPrivate != nil {
			one.URL = *object.URLPrivate
		}
	}
	return one
}

// givenKind is what a file that is a canvas or a list is, "" for any other.
func givenKind(file store.File) string {
	switch {
	case !file.Given():
		return ""
	case file.Filetype == store.ListFiletype:
		return "list"
	}
	return "canvas"
}

// showsFiles says whether who calls is shown the files' own bytes: anyone but
// an app that may read none.
func showsFiles(call *slackapi.Call) bool {
	return call.Token == nil || call.Token.Scopes["files:read"]
}

// draftWaiting are the files a draft waits with as they are now, nil for none:
// one deleted since, or no longer its writer's to read, is gone from it.
func (w *web) draftWaiting(ctx context.Context, me caller, kept string, shown bool) (json.RawMessage, error) {
	files := []waitingFile{}
	if kept == "" || kept == "[]" || json.Unmarshal([]byte(kept), &files) != nil {
		return nil, nil
	}
	now := []waitingFile{}
	for _, one := range files {
		if upload, err := me.data.Upload(ctx, one.ID); err == nil {
			if upload.User != me.user.PK {
				continue
			}
			one.Name, one.Size = cmpOr(one.Name, upload.Filename), upload.Length
			// Its picture is its writer's to see before it is anyone else's.
			if one.Mimetype, _ = fileKind(upload.Filename); shown && upload.StoredKey != "" && strings.HasPrefix(one.Mimetype, "image/") {
				one.URL = w.fileLink(ctx, store.File{ID: upload.ID, Name: upload.Filename}, false)
			}
			now = append(now, one)
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		file, err := fileFor(ctx, me, me.user.PK, one.ID)
		switch {
		case err == nil && !file.Hidden:
			now = append(now, w.waitingOf(ctx, me.user.PK, file, shown))
		case err != nil && !isRefusal(err):
			return nil, err
		case err != nil && !file.Deleted && file.PK != 0:
			// Another server's, met in what it keeps, is that server's to open.
			if met, err := me.data.MetElsewhere(ctx, file.PK); err != nil {
				return nil, err
			} else if len(met) > 0 {
				now = append(now, one)
			}
		}
	}
	if len(now) == 0 {
		return nil, nil
	}
	return json.Marshal(now)
}

// scheduledTakes are the files a message is scheduled with (files), refused as
// those of one said now would be: uploads of its writer's, made files as it is
// kept, and files there are, canvases and lists among them.
func (w *web) scheduledTakes(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) ([]uploadWanted, map[string]store.File, error) {
	wanted, err := uploadsWanted(call)
	if err != nil || len(wanted) == 0 {
		return nil, nil, err
	}
	if err := mayPutFiles(call); err != nil {
		return nil, nil, err
	}
	given, others := map[string]store.File{}, []uploadWanted{}
	for _, one := range wanted {
		if file, err := fileFor(ctx, me, me.user.PK, one.ID); err == nil && file.Given() {
			given[one.ID] = file
		} else if err != nil && !isRefusal(err) {
			return nil, nil, err
		} else {
			others = append(others, one)
		}
	}
	if len(others) > 0 {
		if err := w.mayCarry(ctx, me, channel); err != nil {
			return nil, nil, err
		}
	}
	picked, err := w.pickedFiles(ctx, me, others)
	if err != nil {
		return nil, nil, err
	}
	for id, file := range given {
		picked[id] = file
	}
	return wanted, picked, nil
}

// scheduledWaiting are the files a scheduled message waits with as they are now,
// nil for none.
func (w *web) scheduledWaiting(ctx context.Context, me caller, item store.Scheduled, shown bool) (json.RawMessage, error) {
	files := []waitingFile{}
	for _, held := range item.Files {
		if file, err := fileFor(ctx, me, me.user.PK, held.ID); err == nil && !file.Hidden {
			files = append(files, w.waitingOf(ctx, me.user.PK, file, shown))
		} else if err != nil && !isRefusal(err) {
			return nil, err
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	return json.Marshal(files)
}

// saysNothing says a scheduled message is its files alone.
func saysNothing(item store.Scheduled) bool {
	return strings.TrimSpace(item.Text) == "" && item.Attachments == ""
}

// mayCarry refuses files where a channel shared with other organizations takes
// none from the caller's workspace.
func (w *web) mayCarry(ctx context.Context, me caller, channel store.Channel) error {
	if !channel.ExtShared {
		return nil
	}
	return w.refuseAcross(ctx, me, me.workspace.ID, "files")
}

// scheduledGoes are the files a scheduled message goes with now, as whoever
// scheduled it, and its words and blocks with the links of the canvases and
// lists among them, each on a line of its own after what it says.
func (w *web) scheduledGoes(ctx context.Context, me caller, item store.Scheduled) (files []store.File, text, blocks string, err error) {
	text, blocks = item.Text, item.Blocks
	for _, held := range item.Files {
		file, err := fileFor(ctx, me, me.user.PK, held.ID)
		if err != nil && !isRefusal(err) {
			return nil, "", "", err
		}
		if err != nil || file.Hidden {
			continue
		}
		if !file.Given() {
			files = append(files, file)
			continue
		}
		text, blocks = withLink(text, blocks, w.origin()+w.filePermalink(file, me.workspace.ID, "", ""))
	}
	return files, text, blocks, nil
}

// withLink is what a message says with a link on a line of its own after it.
func withLink(text, blocks, address string) (string, string) {
	link := []any{map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "link", "url": address}}}}
	if text == "" {
		return "<" + address + ">", richtext.Joined(nil, link)
	}
	return text + "\n<" + address + ">", richtext.Joined(richtext.Elements(text, blocks), link)
}
