package messenger

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A file in a canvas or a list, or in what is said of it, is kept by the
// server that keeps that: whoever opens it, on any server, asks one place.
// Someone here who puts a file in one another server keeps sends its bytes
// there first — as the comment, the call or the edit that names it goes, or
// as it is put up for it — and it is named by its ID there; one of theirs
// pasted in a canvas kept here is brought here the same way.

// filesOnTheWay is a call whose files (files, uploads of the caller's) go to
// another server, sent there first and named by their IDs there. place is what
// they are for there: the canvas or the list (file), or the channel (channel)
// one is being made in.
func (w *web) filesOnTheWay(ctx context.Context, me caller, keeper store.RemoteServer, call *slackapi.Call, place map[string]any) (*slackapi.Call, error) {
	wanted, err := uploadsWanted(call)
	if err != nil || len(wanted) == 0 {
		return call, err
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "files"); err != nil {
		return nil, err
	}
	// All of them are looked over before any goes. The channel they are read in
	// is the keeper's to know: the rules of a private one here are theirs.
	going := []putFile{}
	for _, one := range wanted {
		put, err := w.putFile(ctx, me, one)
		if err == nil {
			err = w.mayGo(ctx, me, store.Channel{Kind: "private"}, put)
		}
		if err != nil {
			return nil, err
		}
		going = append(going, put)
	}
	sent := []uploadWanted{}
	for _, put := range going {
		one, err := w.uploadFor(ctx, me, keeper, place, put)
		if err != nil {
			return nil, err
		}
		sent = append(sent, one)
	}
	list, err := json.Marshal(sent)
	if err != nil {
		return nil, err
	}
	args := maps.Clone(call.Args)
	args["files"] = string(list)
	return with(call, args), nil
}

// uploadFor sends a file's bytes to another server as someone here, for a
// place there, and answers it as the upload it is there. A clip's still stays
// behind: the keeper's readers see it play.
func (w *web) uploadFor(ctx context.Context, me caller, keeper store.RemoteServer, place map[string]any, put putFile) (uploadWanted, error) {
	bytes, err := put.open()
	if err != nil {
		return uploadWanted{}, err
	}
	defer bytes.Close()
	id, err := w.uploadTo(ctx, me.data, keeper, put.size, bytes, func(ctx context.Context) (map[string]any, error) {
		args := maps.Clone(place)
		args["filename"], args["length"] = put.name, strconv.FormatInt(put.size, 10)
		return w.askAsThem(ctx, me, keeper, filesGetUploadURLExternalMethod, args)
	})
	return uploadWanted{ID: id, Title: put.title, Alt: &put.alt, Media: put.media}, err
}

// completeThere makes files there of uploads sent to another server, for a
// place there, and keeps them here as that server's.
func (w *web) completeThere(ctx context.Context, me caller, keeper store.RemoteServer, place map[string]any, files string) ([]store.File, error) {
	args := maps.Clone(place)
	args["files"] = files
	answer, err := w.askAsThem(ctx, me, keeper, filesCompleteUploadExternalMethod, args)
	if err != nil {
		return nil, err
	}
	return w.keepMet(ctx, me, keeper.ID, mcpArg(place, "file"), objects(answer["files"]))
}

// completeElsewhere makes files of the caller's uploads where the canvas or
// the list they are for (file) is kept, when that is another server.
func (w *web) completeElsewhere(ctx context.Context, me caller, call *slackapi.Call) (slackapi.Result, bool, error) {
	holder := arg(call, "file")
	keeper, there, err := w.keeperFor(ctx, me, holder)
	if err != nil || !there {
		return nil, there, err
	}
	place := map[string]any{"file": holder}
	sent, err := w.filesOnTheWay(ctx, me, keeper, call, place)
	if err != nil {
		return nil, true, err
	}
	files, err := w.completeThere(ctx, me, keeper, place, arg(sent, "files"))
	if err != nil {
		return nil, true, err
	}
	people, answer := map[int64]store.Person{me.user.PK: {PK: me.user.PK, ID: me.user.ID}}, filesUploadedAnswer{Files: []fileWire{}}
	for _, file := range files {
		answer.Files = append(answer.Files, w.fileRecord(ctx, file, people))
	}
	return slackapi.Answer(answer), true, nil
}

// keeperFor is the server that keeps a canvas or a list the caller names,
// when it is neither this one nor the caller's own.
func (w *web) keeperFor(ctx context.Context, me caller, holder string) (store.RemoteServer, bool, error) {
	if holder == "" {
		return store.RemoteServer{}, false, nil
	}
	server := keeperOf(ctx, me.data, holder)
	if server == "" || server == me.remote {
		return store.RemoteServer{}, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return known, true, slackapi.Refuse("file_not_found")
	}
	return known, true, nil
}

// filesBring makes files the caller reads (files) ready to stand in a canvas
// or a list (file) they paste them in: each kept by another server than that
// is brought to where it is kept, a file of the caller's there, and answered
// by its new ID; one kept there already, and one the caller doesn't read, is
// left out. The name is ours.
func (w *web) filesBring(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted, err := names(call, "files")
	if err != nil {
		return nil, err
	}
	holder := arg(call, "file")
	if holder == "" || len(wanted) == 0 || len(wanted) > mostAsked {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	keeper, there, err := w.keeperFor(ctx, me, holder)
	if err != nil {
		return nil, err
	}
	if !there {
		if _, _, err := w.commentedByID(ctx, me, holder); err != nil {
			return nil, err
		}
	}
	brought := map[string]string{}
	for _, id := range wanted {
		file, err := w.fileOpened(ctx, me, id)
		if isRefusal(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		if file.Given() || fileKeeper(file) == keeper.ID || brought[id] != "" {
			continue
		}
		if fileKeeper(file) != "" {
			if file, err = w.bringHere(ctx, me, file); err != nil {
				return nil, err
			}
		}
		if there {
			if file, err = w.sendThere(ctx, me, keeper, map[string]any{"file": holder}, file); err != nil {
				return nil, err
			}
		}
		brought[id] = file.ID
	}
	return slackapi.Answer(filesBroughtAnswer{Files: brought}), nil
}

// bringHere makes a file here, the caller's, of one another server keeps.
func (w *web) bringHere(ctx context.Context, me caller, file store.File) (store.File, error) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return file, slackapi.Refuse("service_unavailable")
	}
	bytes, size, err := w.bytesOf(ctx, me.data, file)
	if err != nil {
		return file, err
	}
	defer bytes.Close()
	if size > maxFileSize {
		return file, slackapi.Refuse("file_upload_size_restricted")
	}
	stored, err := area.Put(ctx, bytes, size)
	if err != nil {
		return file, slackapi.Refuse("remote_unreachable")
	}
	id, err := ids.New(ids.File)
	if err != nil {
		return file, err
	}
	// An upload of its own first, as completeUploads reads those there are.
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.StartUpload(id, me.user.PK, file.Name, stored.Size, w.now()); err != nil {
			return err
		}
		_, err := writer.Uploaded(id, stored.Key)
		return err
	}); err != nil {
		return file, err
	}
	made := store.File{}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		files, err := completeUploads(ctx, writer, me, []uploadWanted{{ID: id, Title: file.Title, Alt: &file.Alt, Media: mediaOf(file)}}, nil, w.now())
		if err == nil {
			made = files[0]
		}
		return err
	})
	return made, err
}

// sendThere makes a file there, the caller's, of one kept here.
func (w *web) sendThere(ctx context.Context, me caller, keeper store.RemoteServer, place map[string]any, file store.File) (store.File, error) {
	if err := w.refuseAcross(ctx, me, me.workspace.ID, "files"); err != nil {
		return file, err
	}
	put := w.fileToPut(ctx, me, file)
	if err := w.mayGo(ctx, me, store.Channel{Kind: "private"}, put); err != nil {
		return file, err
	}
	one, err := w.uploadFor(ctx, me, keeper, place, put)
	if err != nil {
		return file, err
	}
	sent, err := json.Marshal([]uploadWanted{one})
	if err != nil {
		return file, err
	}
	made, err := w.completeThere(ctx, me, keeper, place, string(sent))
	if err == nil && len(made) != 1 {
		err = slackapi.Refuse("remote_unreachable")
	}
	if err != nil {
		return file, err
	}
	return made[0], nil
}

// mediaOf is what a clip says of itself, nil for any other file.
func mediaOf(file store.File) *clipMedia {
	media := clipMedia{}
	if file.Media == "" || json.Unmarshal([]byte(file.Media), &media) != nil {
		return nil
	}
	return &media
}

// The files a call that writes a canvas or a list names: a card's address in
// Markdown, and a cell's value on its own.
var (
	cardNamed = regexp.MustCompile(`\]\((F[A-Z0-9]+)\)`)
	cellNamed = regexp.MustCompile(`"(F[A-Z0-9]+)"`)
)

// namedInCalls is, for each method that writes a canvas or a list, the
// argument that names the files put in it, and how.
var namedInCalls = map[string]struct {
	arg   string
	named *regexp.Regexp
}{
	canvasesEditMethod: {"changes", cardNamed}, canvasesCreateMethod: {"document_content", cardNamed}, conversationsCanvasesCreateMethod: {"document_content", cardNamed},
	slackListsItemsCreateMethod: {"initial_fields", cellNamed}, slackListsItemsUpdateMethod: {"cells", cellNamed},
}

// bringNamed is a call that writes a canvas or a list another server keeps,
// the files of this server's it puts there sent first and named by their IDs
// there.
func (w *web) bringNamed(ctx context.Context, me caller, keeper store.RemoteServer, method string, call *slackapi.Call) (*slackapi.Call, error) {
	names, ok := namedInCalls[method]
	if !ok || call.Args[names.arg] == nil {
		return call, nil
	}
	written, ok := call.Args[names.arg].(string)
	if !ok {
		encoded, err := json.Marshal(call.Args[names.arg])
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		written = string(encoded)
	}
	place := map[string]any{"file": keptFile(call.Args)}
	if place["file"] == "" {
		place = map[string]any{"channel": cmpOr(arg(call, "channel_id"), arg(call, "channel"))}
	}
	pairs, seen := []string{}, map[string]bool{}
	for _, found := range names.named.FindAllStringSubmatch(written, -1) {
		if seen[found[1]] {
			continue
		}
		seen[found[1]] = true
		// One that isn't the caller's to read, or isn't here, is the keeper's to refuse.
		file, err := fileFor(ctx, me, me.user.PK, found[1])
		if isRefusal(err) || err == nil && (file.Given() || file.StoredKey == "") {
			continue
		} else if err != nil {
			return nil, err
		}
		made, err := w.sendThere(ctx, me, keeper, place, file)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, found[0], strings.Replace(found[0], found[1], made.ID, 1))
	}
	if len(pairs) == 0 {
		return call, nil
	}
	args := maps.Clone(call.Args)
	args[names.arg] = strings.NewReplacer(pairs...).Replace(written)
	return with(call, args), nil
}
