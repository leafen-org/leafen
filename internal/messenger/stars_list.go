package messenger

import (
	"context"
	"fmt"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// stars.list as the Web API's: what the person saved for later and hasn't
// finished, the newest saved first, a page at a time — by page and count (100
// unless asked), or by cursor and limit as its newer lists —, with how many
// there are in all. Only the page's messages are read. types, ours, keeps to
// messages or to files ("message", "file"): the screens read the files apart,
// and the messages as they are scrolled to.

// savedPage is how many saved items a page holds unless asked, and the
// most it holds.
const savedPage, savedPageMost = 100, 1000

func (w *web) starsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	kind := arg(call, "types")
	if kind != "" && kind != "message" && kind != "file" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	count, page := savedPage, 1
	// limit is the Web API's newer name for count; its 0 is none said.
	for _, one := range []struct {
		name string
		into *int
	}{{"count", &count}, {"limit", &count}, {"page", &page}} {
		text := arg(call, one.name)
		if text == "" || one.name == "limit" && text == "0" {
			continue
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		*one.into = n
	}
	count = min(count, savedPageMost)
	var after store.SavedPlace
	if cursor := arg(call, "cursor"); cursor != "" {
		if _, err := fmt.Sscanf(cursor, "%d-%d", &after.At, &after.ID); err != nil || after.At <= 0 || after.ID <= 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		page = 1
	}
	total, err := me.data.SavedCount(ctx, me.user.PK, kind)
	if err != nil {
		return nil, err
	}
	entries, more := []store.SavedEntry{}, false
	if skip := (page - 1) * count; page <= total/count+1 {
		if entries, more, err = me.data.SavedPage(ctx, me.user.PK, kind, after, skip, count); err != nil {
			return nil, err
		}
	}
	// A file is listed while the person may still read it.
	files, pks := map[string]store.File{}, []int64{}
	for _, entry := range entries {
		if entry.File == "" {
			pks = append(pks, entry.Message.User)
		} else if file, err := fileFor(ctx, me, me.user.PK, entry.File); err == nil {
			files[entry.File] = file
			pks = append(pks, file.User)
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	items := []savedItemWire{}
	for _, entry := range entries {
		if entry.File == "" {
			items = append(items, savedItemWire{Type: "message", Channel: entry.Conversation, DateCreate: entry.Place.At,
				Message: messageOut(entry.Message, people, me.workspace.ID, me.app != "")})
		} else if file, readable := files[entry.File]; readable {
			items = append(items, savedItemWire{Type: "file", DateCreate: entry.Place.At, File: w.fileObject(ctx, file, people)})
		}
	}
	next := ""
	if more && len(entries) > 0 {
		last := entries[len(entries)-1].Place
		next = fmt.Sprintf("%d-%d", last.At, last.ID)
	}
	return slackapi.Answer(starsListAnswer{Items: items, Paging: starsPagingWire{PerPage: count, Total: total, Page: page, Pages: max(1, (total+count-1)/count)},
		ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}
