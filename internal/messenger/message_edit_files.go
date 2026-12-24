package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A change of a message's files: those it is to have, put in its edit box or
// left there. One taken out leaves the message alone and stays its owner's
// file; none is deleted.

// fileArg reads the files a call has a message have (files, as an upload is
// completed, or file_ids alone), and whether it says any: an empty list takes
// them all off.
func fileArg(call *slackapi.Call) ([]uploadWanted, bool, error) {
	if _, given := call.Args["files"]; given {
		wanted, err := uploadsWanted(call)
		return wanted, true, err
	}
	given, ok := call.Args["file_ids"]
	if !ok {
		return nil, false, nil
	}
	ids := []string{}
	if text, plain := given.(string); !plain {
		raw, _ := json.Marshal(given)
		if json.Unmarshal(raw, &ids) != nil {
			return nil, true, slackapi.Refuse("invalid_arguments")
		}
	} else if text = strings.TrimSpace(text); strings.HasPrefix(text, "[") {
		if json.Unmarshal([]byte(text), &ids) != nil {
			return nil, true, slackapi.Refuse("invalid_arguments")
		}
	} else {
		ids = strings.FieldsFunc(text, func(one rune) bool { return one == ',' || one == ' ' })
	}
	if len(ids) > mostFiles {
		return nil, true, slackapi.Refuse("too_many_files")
	}
	wanted := make([]uploadWanted, 0, len(ids))
	for _, id := range ids {
		wanted = append(wanted, uploadWanted{ID: id})
	}
	return wanted, true, nil
}

// fileChange is what a change does to a message's files: those that come to
// it, those of them there are already (picked), and those that go.
type fileChange struct {
	come   []uploadWanted
	picked map[string]store.File
	gone   []store.File
	// came are those put on it, once it is changed.
	came []store.File
}

// changes says whether it changes any.
func (change *fileChange) changes() bool {
	return change != nil && len(change.come)+len(change.gone) > 0
}

// filesBetween are the files a message has beside those it is to have.
func filesBetween(has []store.File, wanted []uploadWanted) *fileChange {
	change := &fileChange{}
	for _, one := range wanted {
		if !slices.ContainsFunc(has, func(file store.File) bool { return file.ID == one.ID }) &&
			!slices.ContainsFunc(change.come, func(other uploadWanted) bool { return other.ID == one.ID }) {
			change.come = append(change.come, one)
		}
	}
	for _, file := range has {
		if !slices.ContainsFunc(wanted, func(one uploadWanted) bool { return one.ID == file.ID }) {
			change.gone = append(change.gone, file)
		}
	}
	return change
}

// mayTake looks at the files that come to a message as at those sent there.
func (w *web) mayTake(ctx context.Context, me caller, channel store.Channel, change *fileChange) (err error) {
	if change == nil || len(change.come) == 0 {
		return nil
	}
	if me.remote == "" {
		if err := w.mayCarry(ctx, me, channel); err != nil {
			return err
		}
	}
	change.picked, err = w.pickedFiles(ctx, me, change.come)
	return err
}

// put puts a change of files in a message.
func (change *fileChange) put(ctx context.Context, writer *store.Writer, me caller, channel, ts int64, now time.Time) (err error) {
	if !change.changes() {
		return nil
	}
	if change.came, err = completeUploads(ctx, writer, me, change.come, change.picked, now); err != nil {
		return err
	}
	for _, file := range change.came {
		if err := writer.ShareFile(file.PK, channel, ts, me.user.PK, now); err != nil {
			return err
		}
	}
	for _, file := range change.gone {
		if err := writer.TakeFileOff(file.PK, channel, ts); err != nil {
			return err
		}
	}
	return nil
}

// filesChanged gives a message that changed (now) its files where they
// aren't those it had (was), an empty list where it has none any more.
func (w *web) filesChanged(ctx context.Context, now, was store.Stored, record, before *messageWire, people map[int64]store.Person) {
	if slices.EqualFunc(now.Files, was.Files, func(one, other store.File) bool { return one.PK == other.PK }) {
		return
	}
	w.filesOn(ctx, now, record, people)
	w.filesOn(ctx, was, before, people)
	if record.Files == nil {
		record.Files = []map[string]any{}
	}
}

// tellFiles tells of the files a change put on a message, and of those it
// took off.
func (w *web) tellFiles(ctx context.Context, me caller, channel store.Channel, change *fileChange) {
	if change == nil {
		return
	}
	for _, file := range change.came {
		if me.remote == "" {
			w.tellFileMade(me, file, change.picked)
		}
		w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
	}
	for _, file := range change.gone {
		w.tellFileUnshared(ctx, me, channel, file.ID)
	}
}

// tellFileUnshared says that a file is on no message there any more, as
// Slack's file_unshared, which doesn't say where.
func (w *web) tellFileUnshared(ctx context.Context, me caller, channel store.Channel, file string) {
	unshared := fileEvent(w.fileSaid(fileUnsharedEvent, file))
	unshared[channelKey] = channel.ID
	w.tellChannel(ctx, me, channel, unshared)
}

// fileGoing is a file on its way to a message at the server that keeps its
// channel, by its ID there.
type fileGoing struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

// carryChange takes the files that come to a message to the server that
// keeps its channel, and names those that go by their IDs there. A file put
// on it here before that server told of it goes by none.
func (w *web) carryChange(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, change *fileChange) (come []fileGoing, gone []string, err error) {
	who := speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}
	come, gone = []fileGoing{}, []string{}
	for _, file := range change.gone {
		id, theirs := strings.CutPrefix(file.URL, hostFilePrefix+host.ID+"/")
		if !theirs {
			return nil, nil, slackapi.Refuse("file_not_found")
		}
		gone = append(gone, id)
	}
	// All of them are looked over before any goes.
	going := []putFile{}
	for _, one := range change.come {
		put, err := w.putFile(ctx, me, one)
		if err == nil {
			err = w.mayGo(ctx, me, channel, put)
		}
		if err != nil {
			return nil, nil, err
		}
		going = append(going, put)
	}
	for _, put := range going {
		bytes, err := put.open()
		if err != nil {
			return nil, nil, err
		}
		id, err := w.upload(ctx, me, host, channel, who, put.name, put.size, bytes)
		bytes.Close()
		if err != nil {
			return nil, nil, err
		}
		come = append(come, fileGoing{ID: id, Title: put.title})
	}
	return come, gone, nil
}

// takenChange is a change of files another server's person asks for: those
// they put up here for it, and those of the message's that go.
func takenChange(has []store.File, come []fileGoing, gone []string) (*fileChange, error) {
	if len(has)+len(come)-len(gone) > mostFiles || len(come) > mostFiles {
		return nil, slackapi.Refuse("too_many_files")
	}
	change := &fileChange{}
	for _, one := range come {
		change.come = append(change.come, uploadWanted{ID: one.ID, Title: one.Title})
	}
	for _, file := range has {
		if slices.Contains(gone, file.ID) {
			change.gone = append(change.gone, file)
		}
	}
	return change, nil
}

// takeHostFiles has a copied message have the files its host says it has now
// (now's files, said only as they change): those gone taken off, those new
// put on. A file put on it here, before its host told of it, is the one the
// host names alike.
func (w *web) takeHostFiles(ctx context.Context, me caller, host hostSays, before store.Stored, now map[string]any) {
	come, said := now["files"].([]any)
	if !said {
		return
	}
	prefix := hostFilePrefix + host.server.ID + "/"
	come = slices.Clone(come)
	for _, file := range before.Files {
		id, theirs := strings.CutPrefix(file.URL, prefix)
		at := slices.IndexFunc(come, func(one any) bool {
			other, _ := one.(map[string]any)
			return theirs && mcpArg(other, "id") == id || !theirs && mcpArg(other, "name") == file.Name && mcpArg(other, "size") == strconv.FormatInt(file.Size, 10)
		})
		if at >= 0 {
			come = slices.Delete(come, at, at+1)
			continue
		}
		_ = me.data.Write(ctx, func(writer *store.Writer) error { return writer.TakeFileOff(file.PK, host.channel.PK, before.TS) })
	}
	if len(come) > 0 {
		w.keepHostFiles(ctx, me.data, host.channel.PK, before.TS, before.User, host.channel.Org, host.server.ID, come)
	}
}
