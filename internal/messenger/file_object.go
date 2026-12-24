package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// fileObject is a file as messages, events and other answers carry it: its
// record (fileRecord) as the fields of a JSON object.
func (w *web) fileObject(ctx context.Context, file store.File, people map[int64]store.Person) map[string]any {
	return slackapi.Fields(w.fileRecord(ctx, file, people))
}

// fileRecord writes a file as Slack's Web API does, in its contract's shape
// (contracts/messenger-files-wire.json).
func (w *web) fileRecord(ctx context.Context, file store.File, people map[int64]store.Person) fileWire {
	object := fileWire{ID: file.ID, Created: file.CreatedAt, Timestamp: file.CreatedAt}
	if file.Deleted {
		object.Mode = "tombstone"
		return object
	}
	if file.Hidden {
		// Hidden by a rule of the administrators', as everyone is shown it.
		object.Mode, object.HiddenBy = "tombstone", "dlp"
		return object
	}
	outside, pretty := false, strings.ToUpper(file.Filetype)
	address, download := w.fileLink(ctx, file, false), w.fileLink(ctx, file, true)
	object.Name, object.Title, object.AltTxt, object.Size = &file.Name, &file.Title, file.Alt, &file.Size
	object.Mimetype, object.Filetype, object.PrettyType = &file.Mimetype, &file.Filetype, &pretty
	object.Mode, object.IsExternal = "hosted", &outside
	object.URLPrivate, object.URLPrivateDownload = &address, &download
	if strings.HasPrefix(file.Mimetype, "image/") {
		object.Thumb360 = &address
	}
	w.clipObject(ctx, file, &object)
	w.remoteObject(ctx, file, &object)
	w.publicObject(ctx, file, &object)
	if stillOnSlack(file) {
		// Its bytes are still to come from Slack (a bridged channel's, an
		// import's): it has no address of its own until they come, and
		// shows by its name meanwhile — what can't come stays a name.
		object.URLPrivate, object.URLPrivateDownload, object.Thumb360 = nil, nil, nil
	}
	if file.Given() {
		// A canvas is opened in its room and a list by its methods: neither
		// has bytes to read.
		object.Mode, pretty = "quip", "Canvas"
		if file.Filetype == store.ListFiletype {
			object.Mode, pretty = "list", "List"
		}
		object.URLPrivate, object.URLPrivateDownload = nil, nil
	}
	editable := editableMode(file)
	object.Editable = &editable
	if person, ok := people[file.User]; ok {
		object.User = person.ID
	}
	return object
}

// fileSaid is the live line's word of a file, as the Events API's events of
// files name it, with when.
func (w *web) fileSaid(kind, id string) fileEventWire {
	return fileEventWire{Type: kind, FileID: id, File: &fileNamedWire{ID: id}, EventTS: store.TS(w.now().UnixMicro())}
}

// fileEvent is it as it is told.
func fileEvent(record fileEventWire) realtime.Event {
	return realtime.Event(slackapi.Fields(record))
}
