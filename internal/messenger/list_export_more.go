package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A list written out as JSON may take, as its download window offers, each
// item's thread — its comments, the oldest first — and the files its cells
// hold. A CSV has room for neither, so its window asks for JSON then.

// exportWith is what a call asks a list's JSON to take besides its items:
// t its items' threads, f their files.
func exportWith(call *slackapi.Call) string {
	with := ""
	if flag(call, "include_threads") {
		with += "t"
	}
	if flag(call, "include_attachments") {
		with += "f"
	}
	return with
}

// exportBesides puts on each item written out what with asks for.
func (w *web) exportBesides(ctx context.Context, open openList, items []map[string]any, with string) error {
	if strings.Contains(with, "t") {
		if err := w.exportThreads(ctx, open, items); err != nil {
			return err
		}
	}
	if strings.Contains(with, "f") {
		return w.exportFiles(ctx, open, items)
	}
	return nil
}

// exportThreads puts each item's comments on it: when (ts), who, the words,
// their blocks and the files put in them.
func (w *web) exportThreads(ctx context.Context, open openList, items []map[string]any) error {
	comments := []store.Comment{}
	for after := ""; ; {
		page, err := open.me.data.Comments(ctx, open.file.PK, after, 1000)
		if err != nil {
			return err
		}
		comments = append(comments, page...)
		if len(page) < 1000 {
			break
		}
		after = page[len(page)-1].ID
	}
	numbers, ids := make([]int64, 0, len(comments)), make([]string, 0, len(comments))
	for _, comment := range comments {
		numbers, ids = append(numbers, comment.User), append(ids, comment.ID)
	}
	files, err := open.me.data.CommentFiles(ctx, ids)
	if err != nil {
		return err
	}
	people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, numbers)
	if err != nil {
		return err
	}
	byItem := map[string][]map[string]any{}
	for _, comment := range comments {
		said := map[string]any{"ts": fmt.Sprintf("%d.%06d", comment.CreatedAt/1000, comment.CreatedAt%1000*1000), "user_id": people[comment.User].ID, "text": comment.Text}
		if comment.Blocks != "" {
			said["rich_text"] = json.RawMessage(comment.Blocks)
		}
		if comment.Thread != "" {
			said["thread_id"] = comment.Thread
		}
		if put := files[comment.ID]; len(put) > 0 {
			objects := make([]map[string]any, 0, len(put))
			for _, file := range put {
				objects = append(objects, w.fileObject(ctx, file, people))
			}
			said["files"] = objects
		}
		byItem[comment.Anchor] = append(byItem[comment.Anchor], said)
	}
	for _, item := range items {
		if thread := byItem[fmt.Sprint(item["id"])]; len(thread) > 0 {
			item["thread"] = thread
		}
	}
	return nil
}

// exportFiles puts on each item the files its cells hold that are still
// there, as files.info answers each.
func (w *web) exportFiles(ctx context.Context, open openList, items []map[string]any) error {
	held := []string{}
	for _, column := range open.list.Columns {
		if column.Type == "attachment" {
			held = append(held, column.ID)
		}
	}
	if len(held) == 0 {
		return nil
	}
	for _, item := range items {
		kept, err := open.me.data.ItemOf(ctx, open.file.PK, fmt.Sprint(item["id"]))
		if err != nil {
			return err
		}
		files := []map[string]any{}
		for _, column := range held {
			ids := []string{}
			_ = json.Unmarshal(kept.Cells[column], &ids)
			for _, id := range ids {
				file, err := open.me.data.FileByID(ctx, id)
				if err != nil || file.Deleted {
					continue
				}
				people, err := open.me.data.PeopleByPK(ctx, open.me.workspace, []int64{file.User})
				if err != nil {
					return err
				}
				files = append(files, w.fileObject(ctx, file, people))
			}
		}
		if len(files) > 0 {
			item["attachments"] = files
		}
	}
	return nil
}
