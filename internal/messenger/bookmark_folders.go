package messenger

import (
	"context"
	"errors"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The folders at a conversation's top, as Slack's: each a tab that holds
// links and files. Slack publishes the methods of the links in them
// (bookmarks.add and the rest, parent_id naming the folder) and none of the
// folders themselves, nor of putting a file in one: these ones' names are
// ours, and bookmarks.list has links alone. One added with no folder named
// goes in the conversation's first, made for it where there is none — with
// no name, for each reader's screen to say in their language.
func (w *web) registerFolders(api *slackapi.API) {
	api.Handle(bookmarksFoldersListMethod, reading(w.foldersList))
	api.Handle(bookmarksFoldersAddMethod, changing(w.foldersAdd))
	api.Handle(bookmarksFoldersRenameMethod, changing(w.foldersRename))
	api.Handle(bookmarksFoldersRemoveMethod, changing(w.foldersRemove))
	api.Handle(bookmarksMoveMethod, changing(w.bookmarksMove))
}

// mostFolderName is how long a folder's name may be, as a tab's.
const mostFolderName = 80

// folderOf is the folder of a channel an ID names.
func folderOf(list []store.Bookmark, id string) (store.Bookmark, error) {
	for _, one := range list {
		if one.ID == id && one.Type == store.BookmarkFolder {
			return one, nil
		}
	}
	return store.Bookmark{}, slackapi.Refuse("folder_not_found")
}

// kept are the links and files of a list, without the folders they are in.
func kept(list []store.Bookmark) []store.Bookmark {
	links := []store.Bookmark{}
	for _, one := range list {
		if one.Type != store.BookmarkFolder {
			links = append(links, one)
		}
	}
	return links
}

// entityOf is the file a bookmark is, by its ID; nil for a link, as Slack's.
func entityOf(one store.Bookmark) *string {
	if one.Entity == "" {
		return nil
	}
	return &one.Entity
}

// fileHere is a file a person puts in a folder of a channel, and what they
// may do with it: a canvas or a list they may open, which its people may
// open then, or a file on a message there.
func (w *web) fileHere(ctx context.Context, me caller, channel store.Channel, id string) (store.File, string, error) {
	file, err := fileFor(ctx, me, me.user.PK, id)
	if err != nil {
		return file, "", err
	}
	if !file.Given() {
		shared, err := me.data.SharedIn(ctx, file.PK, channel.PK)
		if err == nil && !shared {
			err = slackapi.Refuse("file_not_in_channel")
		}
		return file, "", err
	}
	if channel.ExtShared {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, map[bool]string{true: "lists", false: "canvases"}[file.Filetype == store.ListFiletype]); err != nil {
			return file, "", err
		}
	}
	access, err := me.data.FileAccess(ctx, me.user.PK, file.PK)
	return file, access, err
}

// fileInFolder is a file as a folder's line shows it, nil for one that is
// gone or that the caller may not open. Someone of a server the channel is
// shared with gets no address: their own server has the file by its ID.
func (w *web) fileInFolder(ctx context.Context, me caller, id string) (map[string]any, error) {
	file, err := fileFor(ctx, me, me.user.PK, id)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	object := w.fileObject(ctx, file, people)
	if me.remote != "" {
		for _, address := range []string{"url_private", "url_private_download", "thumb_360"} {
			delete(object, address)
		}
	}
	return object, nil
}

// foldersList is a channel's folders, each with the links and files in it.
func (w *web) foldersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	folders := []bookmarkFolderWire{}
	for _, folder := range list {
		if folder.Type != store.BookmarkFolder {
			continue
		}
		items := []bookmarkWire{}
		for _, one := range list {
			if one.Parent != folder.ID {
				continue
			}
			item := bookmarkObject(one, channel)
			if one.Type == store.BookmarkFile {
				file, err := w.fileInFolder(ctx, me, one.Entity)
				if err != nil {
					return nil, err
				} else if file == nil {
					continue
				}
				item.File = file
			}
			items = append(items, item)
		}
		folders = append(folders, bookmarkFolderWire{ID: folder.ID, Title: folder.Title, Bookmarks: items})
	}
	return slackapi.Answer(bookmarkFoldersListAnswer{Folders: folders}), nil
}

// folderName reads the name a call gives a folder.
func folderName(call *slackapi.Call) (string, error) {
	title := arg(call, "title")
	if title == "" || utf8.RuneCountInString(title) > mostFolderName {
		return "", slackapi.Refuse("invalid_arguments")
	}
	return title, nil
}

func (w *web) foldersAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabRow)
	if err != nil {
		return nil, err
	}
	title, err := folderName(call)
	if err != nil {
		return nil, err
	}
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if len(tabs) >= mostTabs {
		return nil, slackapi.Refuse("too_many_tabs")
	}
	tab, err := tabID()
	if err != nil {
		return nil, err
	}
	var folder store.Bookmark
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		folder, err = writer.AddFolder(channel.PK, me.user.PK, title, tab, w.now())
		return err
	}); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Answer(bookmarkFolderAnswer{Folder: bookmarkFolderWire{ID: folder.ID, Title: folder.Title, Bookmarks: []bookmarkWire{}}}), nil
}

// changeFolder changes the folder a call names.
func (w *web) changeFolder(ctx context.Context, call *slackapi.Call, change func(*store.Writer, caller, store.Channel, store.Bookmark) error) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabInside)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	folder, err := folderOf(list, arg(call, "folder_id"))
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return change(writer, me, channel, folder) }); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Result{}, nil
}

func (w *web) foldersRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	title, err := folderName(call)
	if err != nil {
		return nil, err
	}
	return w.changeFolder(ctx, call, func(writer *store.Writer, me caller, _ store.Channel, folder store.Bookmark) error {
		folder.Title, folder.UpdatedAt = title, w.now().Unix()
		return writer.EditBookmark(folder, me.user.PK)
	})
}

// foldersRemove takes a folder away with what is in it.
func (w *web) foldersRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.changeFolder(ctx, call, func(writer *store.Writer, _ caller, channel store.Channel, folder store.Bookmark) error {
		return writer.RemoveFolder(channel.PK, folder.ID)
	})
}

// bookmarksMove puts a link or a file in another of its channel's folders.
func (w *web) bookmarksMove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabInside)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	folder, err := folderOf(list, arg(call, "parent_id"))
	if err != nil {
		return nil, err
	}
	one, err := w.bookmarkAt(ctx, me, channel, call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.MoveBookmark(one, folder.ID, me.user.PK, w.now()) }); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Result{}, nil
}

// folderFor is the folder what is being added goes in: the one named, else
// the conversation's first, made now where it has none.
func folderFor(writer *store.Writer, w *web, me caller, channel store.Channel, named string) (string, error) {
	if named != "" {
		return named, nil
	}
	first, err := writer.FirstFolder(channel.PK)
	if !errors.Is(err, store.ErrNotFound) {
		return first, err
	}
	tab, err := tabID()
	if err != nil {
		return "", err
	}
	made, err := writer.AddFolder(channel.PK, me.user.PK, "", tab, w.now())
	return made.ID, err
}
