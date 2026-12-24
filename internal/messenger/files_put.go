package messenger

import (
	"context"
	"errors"
	"io"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a message or a comment takes as its files (files): uploads of its
// writer's, made files as it goes, and files there are already, picked again
// from those they may read, which stay the files they are.

// putFile is one of them, before it goes: what it is called and shows, its
// bytes, and — where they are kept here — by what key.
type putFile struct {
	name, mimetype, title, alt string
	size                       int64
	key                        string
	media                      *clipMedia
	open                       func() (io.ReadCloser, error)
}

// putFile reads one a call names, for its bytes to go to another server.
func (w *web) putFile(ctx context.Context, me caller, one uploadWanted) (putFile, error) {
	upload, err := me.data.Upload(ctx, one.ID)
	if errors.Is(err, store.ErrNotFound) {
		file, err := w.pickedFile(ctx, me, one.ID)
		return w.fileToPut(ctx, me, file), err
	}
	if err != nil {
		return putFile{}, err
	}
	if upload.User != me.user.PK || upload.StoredKey == "" {
		return putFile{}, slackapi.Refuse("file_not_found")
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return putFile{}, slackapi.Refuse("service_unavailable")
	}
	put := putFile{name: upload.Filename, title: cmpOr(one.Title, upload.Filename), size: upload.Length, key: upload.StoredKey, media: one.Media,
		open: func() (io.ReadCloser, error) {
			bytes, err := area.Open(ctx, upload.StoredKey)
			if err != nil {
				return nil, slackapi.Refuse("file_not_found")
			}
			return bytes, nil
		}}
	put.mimetype, _ = fileKind(upload.Filename)
	if one.Alt != nil {
		put.alt = *one.Alt
	}
	return put, nil
}

// fileToPut is a file there is already, for its bytes to go to another server.
func (w *web) fileToPut(ctx context.Context, me caller, file store.File) putFile {
	return putFile{name: file.Name, title: file.Title, alt: file.Alt, mimetype: file.Mimetype, size: file.Size, key: file.StoredKey, media: mediaOf(file),
		open: func() (io.ReadCloser, error) {
			bytes, _, err := w.bytesOf(ctx, me.data, file)
			return bytes, err
		}}
}

// mayGo looks a file over before its bytes go to the server that keeps a
// channel, a canvas or a list. One another server keeps was let in by it.
func (w *web) mayGo(ctx context.Context, me caller, channel store.Channel, put putFile) error {
	if put.key == "" {
		return nil
	}
	return w.mayLeave(ctx, me, channel, sayingFile{key: put.key, name: put.name, mimetype: put.mimetype, size: put.size})
}

// pickedFile is a file there is already, put in a message or a comment by one
// here who reads it: not a canvas or a list, which go by their links.
func (w *web) pickedFile(ctx context.Context, me caller, id string) (store.File, error) {
	if me.remote != "" {
		return store.File{}, slackapi.Refuse("file_not_found")
	}
	file, err := w.fileOpened(ctx, me, id)
	if err == nil && file.Given() {
		err = slackapi.Refuse("file_not_found")
	}
	return file, err
}

// pickedFiles are those of a call's files there are already, by the IDs it
// names them by. One another server keeps is made one here first, so it stays
// for whoever reads what it is put in.
func (w *web) pickedFiles(ctx context.Context, me caller, wanted []uploadWanted) (map[string]store.File, error) {
	picked := map[string]store.File{}
	for _, one := range wanted {
		if _, err := me.data.Upload(ctx, one.ID); err == nil {
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		file, err := w.pickedFile(ctx, me, one.ID)
		if err == nil && fileKeeper(file) != "" {
			file, err = w.bringHere(ctx, me, file)
		}
		if err != nil {
			return nil, err
		}
		picked[one.ID] = file
	}
	return picked, nil
}
