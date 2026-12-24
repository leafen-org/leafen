package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The files in a canvas or a list another server keeps, and in what is said
// of it, stay with that server, as its words do. Those it answers someone here
// are kept here by their IDs, as a shared channel's are (federation_files.go),
// and opened by way of here. Who may open one is the keeper's to say, asked as
// it is opened, so what is no longer shared with someone here closes with it.
// How one gets there is files_brought.go's.

// filesAskedOf says whether a method is asked by another server about the
// files of a canvas or a list kept here, or of a channel shared with it, and
// for no other: refuseFilesAsked says of which.
func filesAskedOf(method string) bool {
	return method == filesGetUploadURLExternalMethod || method == filesCompleteUploadExternalMethod || method == filesInfosMethod
}

// refuseFilesAsked refuses another server's person files of a canvas or a
// list, or an upload for one, that aren't theirs to read or to put there.
func (w *web) refuseFilesAsked(ctx context.Context, me caller, method string, args map[string]any) error {
	holder := mcpArg(args, "file")
	switch method {
	case filesGetUploadURLExternalMethod, filesCompleteUploadExternalMethod:
		if mcpArg(args, "channel_id") != "" {
			// Sharing one in a channel goes its own way (takeFiles).
			return slackapi.Refuse("invalid_arguments")
		}
		if holder == "" {
			// For a canvas they are making in a channel kept here.
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, mcpArg(args, "channel"))
			if err == nil && !channel.IsMember {
				err = store.ErrNotFound
			}
			if err != nil {
				return found(err, "channel_not_found")
			}
			return w.refuseAcross(ctx, me, me.workspace.ID, "files")
		}
		return w.mayUploadFor(ctx, me, holder)
	case filesInfosMethod:
		if holder == "" {
			return slackapi.Refuse("invalid_arguments")
		}
	case filesCommentsListMethod:
		// It is theirs to open while it stands there still.
		if file := mcpArg(args, stillStands); file != "" && keeperOf(ctx, me.data, holder) == "" {
			stands, err := me.data.StandsOn(ctx, file, holder)
			if err == nil && !stands {
				err = slackapi.Refuse("file_not_found")
			}
			return err
		}
	}
	return nil
}

// stillStands names, as another server asks for the comments on a canvas or a
// list kept here, a file it opens for one of its people.
const stillStands = "still_stands"

// mayUploadFor refuses another server's person an upload for a canvas or a
// list they may not comment on, or where files stay inside.
func (w *web) mayUploadFor(ctx context.Context, me caller, id string) error {
	if known, there, err := w.keeperFor(ctx, me, id); err != nil {
		return err
	} else if there {
		// A third server's: that one says.
		_, err = w.askAsThem(ctx, me, known, filesCommentsListMethod, map[string]any{"file": id, "cursor": noComment})
		return err
	}
	_, file, err := w.commentedByID(ctx, me, id)
	if err == nil {
		err = mayComment(ctx, me, file)
	}
	if err != nil {
		return err
	}
	return w.refuseAcross(ctx, me, me.workspace.ID, "files")
}

// noComment is a place in a file's comments no comment is at, so that a page
// after it has none: asking for one says whether they may be read.
const noComment = "none"

// askAsThem runs a method on another server as someone here.
func (w *web) askAsThem(ctx context.Context, me caller, server store.RemoteServer, method string, args map[string]any) (map[string]any, error) {
	answer, err := w.federate(ctx, me.data, server.Address, "api.call", map[string]any{"method": method, "args": args,
		"user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)}})
	if err != nil && !isRefusal(err) {
		return nil, slackapi.Refuse("remote_unreachable")
	}
	return answer, err
}

// isRefusal says whether an error is a method's refusal, not a failure.
func isRefusal(err error) bool {
	var refusal *slackapi.Error
	return errors.As(err, &refusal)
}

// keptComments are the comments a keeper's answer has, the files in each kept
// here as the keeper's and answered as this server does.
func (w *web) keptComments(ctx context.Context, me caller, keeper, holder string, answer map[string]any) {
	comments := objects(answer["comments"])
	if one, ok := answer["comment"].(map[string]any); ok {
		comments = append(comments, one)
	}
	said := []map[string]any{}
	for _, comment := range comments {
		for _, one := range objects(comment["files"]) {
			one["user"] = comment["user"]
			said = append(said, one)
		}
	}
	if len(said) == 0 {
		return
	}
	files, err := w.keepMet(ctx, me, keeper, holder, said)
	if err != nil {
		return
	}
	kept := map[string]store.File{}
	for _, file := range files {
		kept[file.ID] = file
	}
	for _, comment := range comments {
		if comment["files"] == nil {
			continue
		}
		here := []any{}
		for _, one := range objects(comment["files"]) {
			if file, ok := kept[mcpArg(one, "id")]; ok {
				record := slackapi.Fields(w.fileRecord(ctx, file, nil))
				record["user"] = comment["user"]
				here = append(here, record)
			}
		}
		comment["files"] = here
	}
}

// keepMet keeps files another server's answer has here, by their IDs there,
// as met in a canvas or a list it keeps ("" for none yet). Those it can't
// keep, or that are gone there, are left out.
func (w *web) keepMet(ctx context.Context, me caller, keeper, holder string, said []map[string]any) ([]store.File, error) {
	numbers, fresh := []int64{}, []map[string]any{}
	for _, one := range said {
		if mcpArg(one, "mode") == "tombstone" {
			continue
		}
		file, err := w.metAlready(ctx, me, keeper, holder, one)
		if err != nil {
			return nil, err
		}
		if file != 0 {
			numbers = append(numbers, file)
		} else {
			fresh = append(fresh, one)
		}
	}
	if len(fresh) == 0 {
		return filesByPK(ctx, me.data, numbers)
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range fresh {
			size, _ := strconv.ParseInt(mcpArg(one, "size"), 10, 64)
			created, _ := strconv.ParseInt(mcpArg(one, "created"), 10, 64)
			user, _, _ := me.data.UserPK(ctx, mcpArg(one, "user"))
			file := store.File{ID: mcpArg(one, "id"), Mimetype: mcpArg(one, "mimetype")}
			pk, err := writer.KeepMetElsewhere(store.OldFile{ID: file.ID, Org: me.workspace.Org, Name: mcpArg(one, "name"), Title: mcpArg(one, "title"),
				Mimetype: file.Mimetype, Filetype: mcpArg(one, "filetype"), User: user, Size: size, CreatedAt: created,
				URL: hostFilePrefix + keeper + "/" + file.ID}, holder, w.now())
			if errors.Is(err, store.ErrAnothers) || errors.Is(err, store.ErrWords) {
				continue
			} else if err != nil {
				return err
			}
			file.PK = pk
			if err := keepSaidOf(writer, file, one); err != nil {
				return err
			}
			numbers = append(numbers, pk)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return filesByPK(ctx, me.data, numbers)
}

// metAlready is a file kept here already as another server answers it now and
// where it was met, by its number, 0 for one to be kept anew.
func (w *web) metAlready(ctx context.Context, me caller, keeper, holder string, said map[string]any) (int64, error) {
	file, err := me.data.FileByID(ctx, mcpArg(said, "id"))
	if errors.Is(err, store.ErrNotFound) || err == nil && (file.URL != hostFilePrefix+keeper+"/"+file.ID ||
		file.Alt != strings.TrimSpace(mcpArg(said, "alt_txt")) || (file.Media != "") != (mcpArg(said, "duration_ms") != "")) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	if holder != "" {
		if holders, err := me.data.MetElsewhere(ctx, file.PK); err != nil || !slices.Contains(holders, holder) {
			return 0, err
		}
	}
	return file.PK, nil
}

func filesByPK(ctx context.Context, data *store.Store, numbers []int64) ([]store.File, error) {
	files := make([]store.File, 0, len(numbers))
	for _, number := range numbers {
		file, err := data.FileByPK(ctx, number)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// keepSaidOf keeps what a file of another server's says of itself beside its
// name: what a picture shows, and a clip's length and loudness.
func keepSaidOf(writer *store.Writer, file store.File, said map[string]any) error {
	if words, err := altArg(mcpArg(said, "alt_txt")); err == nil && words != "" {
		if err := writer.SetFileAlt(file.PK, words); err != nil {
			return err
		}
	}
	media := clipMedia{}
	if encoded, err := json.Marshal(said); err != nil || json.Unmarshal(encoded, &media) != nil || media.Subtype == "" {
		return nil
	}
	if err := keepClip(writer, &file, media, ""); err != nil && !isRefusal(err) {
		return err
	}
	return nil
}

// filesThere are files that stand in a canvas or a list another server keeps
// (holder), as it answers the caller now, by their IDs: none where this server
// keeps it. A canvas or a list standing there is noted as that server's.
func (w *web) filesThere(ctx context.Context, me caller, holder string, wanted []string) (map[string]fileWire, error) {
	keeper, there, err := w.keeperFor(ctx, me, holder)
	if err != nil || !there || len(wanted) == 0 {
		if isRefusal(err) {
			err = nil
		}
		return nil, err
	}
	list, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	answer, err := w.askAsThem(ctx, me, keeper, filesInfosMethod, map[string]any{"files": string(list), "file": holder})
	var refusal *slackapi.Error
	if errors.As(err, &refusal) && refusal.Code != "remote_unreachable" {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	answered, said := map[string]fileWire{}, []map[string]any{}
	given := []string{}
	for _, one := range objects(answer["files"]) {
		id, kind := mcpArg(one, "id"), mcpArg(one, "filetype")
		if !slices.Contains(wanted, id) || !store.RemoteIDOK(id) {
			continue
		}
		if kind != store.CanvasFiletype && kind != store.ListFiletype {
			said = append(said, one)
			continue
		}
		given = append(given, id)
		file := store.File{ID: id, Name: mcpArg(one, "name"), Title: mcpArg(one, "title"), Mimetype: mcpArg(one, "mimetype"), Filetype: kind}
		if letters := []rune(file.Title); len(letters) > mostTitle {
			file.Title = string(letters[:mostTitle])
		}
		file.Name = file.Title
		answered[id] = w.fileRecord(ctx, file, nil)
	}
	if len(given) > 0 {
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			for _, id := range given {
				if err := writer.KeepRemoteCanvas(id, keeper.ID); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	files, err := w.keepMet(ctx, me, keeper.ID, holder, said)
	if err != nil {
		return nil, err
	}
	users := []int64{}
	for _, file := range files {
		users = append(users, file.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		answered[file.ID] = w.fileRecord(ctx, file, people)
	}
	return answered, nil
}

// fileOpened is a file as its caller may read it now, by its ID (fileFor), or
// — one met in a canvas or a list another server keeps — as that server says
// they may read what it stands in still.
func (w *web) fileOpened(ctx context.Context, me caller, id string) (store.File, error) {
	file, refused := fileFor(ctx, me, me.user.PK, id)
	if refused == nil || !isRefusal(refused) {
		return file, refused
	}
	file, err := me.data.FileByID(ctx, id)
	if err != nil || file.Deleted || file.Hidden || file.Org != me.workspace.Org {
		return file, refused
	}
	holders, err := me.data.MetElsewhere(ctx, file.PK)
	if err != nil {
		return file, err
	}
	if len(holders) == 0 {
		return file, refused
	}
	known, err := me.data.RemoteServerByID(ctx, fileKeeper(file))
	if err != nil || !known.Connected() {
		return file, refused
	}
	for _, holder := range holders {
		if _, err := w.askAsThem(ctx, me, known, filesCommentsListMethod, map[string]any{"file": holder, "cursor": noComment, stillStands: file.ID}); err == nil {
			return file, nil
		}
	}
	return file, refused
}

// readAnew is a comment's event as the screens here are told it: one with files
// is only said to be there, for each to read as the keeper answers them.
func readAnew(event realtime.Event) realtime.Event {
	comment, _ := event["comment"].(map[string]any)
	if event["type"] != fileCommentEvent || len(objects(comment["files"])) == 0 {
		return event
	}
	return realtime.Event{"type": fileCommentEvent, "file_id": event["file_id"]}
}

// sharedWith says whether a file is in a channel shared with a server: on a
// message there, or in a canvas or a list at its top.
func sharedWith(ctx context.Context, data *store.Store, file store.File, server string) bool {
	shares, err := data.FileShares(ctx, file.PK)
	if err != nil {
		return false
	}
	for _, share := range shares {
		if servers, err := data.SharedServers(ctx, share.Conversation); err == nil && slices.ContainsFunc(servers, func(one store.RemoteServer) bool { return one.ID == server }) {
			return true
		}
	}
	stands, err := data.StandsFor(ctx, file.PK, server)
	return err == nil && stands
}
