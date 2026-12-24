package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sending side of a moved workspace's history (workspace_move_history.go
// takes it in): the history of each page and database page the bundle
// carries — and only those, the pages its mover may read — as this server
// keeps it, a page at a time as it stood at one moment: its start, its
// versions, checkpoints, events, history spans and bookmarks, its end. A page
// whose history hasn't begun sends none, and keeps the history its import
// writes.

// writeWorkspaceMoveHistory writes the history of the bundle's pages to
// outPath and gives its SHA-256 and length.
func writeWorkspaceMoveHistory(app core.App, workspaceID, bundlePath, outPath string) (string, int64, error) {
	pages, err := workspaceMoveBundlePages(bundlePath)
	if err != nil {
		return "", 0, err
	}
	temporary := outPath + ".tmp"
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(temporary)
	digest := sha256.New()
	counted := &countingWriter{writer: io.MultiWriter(file, digest)}
	buffered := bufio.NewWriterSize(counted, 1<<20)
	writer := &workspaceMoveHistoryWriter{out: buffered}
	for _, page := range pages {
		var begun int
		if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}} [[checkpoint]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[checkpoint]].[[page_id]]
			WHERE [[checkpoint]].[[page_id]] = {:page} AND [[checkpoint]].[[version_cursor]] = 0 AND [[page]].[[workspace]] = {:workspace})`).
			Bind(dbx.Params{"page": page, "workspace": workspaceID}).Row(&begun); err != nil {
			_ = file.Close()
			return "", 0, err
		}
		if begun == 0 {
			continue
		}
		if err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
			return writeWorkspaceMovePageHistory(txApp, page, writer)
		}); err != nil {
			_ = file.Close()
			return "", 0, err
		}
	}
	if err := errors.Join(buffered.Flush(), file.Sync(), file.Close()); err != nil {
		return "", 0, err
	}
	if err := os.Rename(temporary, outPath); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(digest.Sum(nil)), counted.written, nil
}

type countingWriter struct {
	writer  io.Writer
	written int64
}

func (counter *countingWriter) Write(part []byte) (int, error) {
	n, err := counter.writer.Write(part)
	counter.written += int64(n)
	return n, err
}

// writeWorkspaceMovePageHistory writes one page's history as it stands at
// one moment, each row as it is read (workspace_move_history_write.go).
func writeWorkspaceMovePageHistory(app core.App, page string, writer *workspaceMoveHistoryWriter) error {
	if err := writer.line(workspaceMoveHistoryLine{Page: page}); err != nil {
		return err
	}
	of := func(statement string) *dbx.Query {
		return app.DB().NewQuery(statement).Bind(dbx.Params{"page": page})
	}
	if err := eachWorkspaceMoveHistoryRow(of(`SELECT [[id]], [[version_cursor]], [[actor_id]], [[source]], [[created_at]], [[connection_name]]
		FROM {{leafen_page_history_versions}} WHERE [[page_id]] = {:page} ORDER BY [[version_cursor]]`),
		func(row *workspaceMoveHistoryVersion) error {
			return writer.line(workspaceMoveHistoryLine{Version: row})
		}); err != nil {
		return err
	}
	if err := workspaceMoveHistoryCheckpoints.write(app, page, 0, writer); err != nil {
		return err
	}
	if err := workspaceMoveHistoryEvents.write(app, page, 1, writer); err != nil {
		return err
	}
	if err := eachWorkspaceMoveHistoryRow(of(`SELECT [[block_id]], [[valid_from]], [[valid_through]], [[after_id]], [[parent_id]], [[type]],
			[[content]], [[created_at]], [[updated_at]]
		FROM {{leafen_page_history_block_spans}} WHERE [[page_id]] = {:page} ORDER BY [[block_id]], [[valid_from]]`),
		func(row *workspaceMoveHistoryBlockSpan) error {
			return writer.line(workspaceMoveHistoryLine{BlockSpan: row})
		}); err != nil {
		return err
	}
	if err := eachWorkspaceMoveHistoryRow(of(`SELECT [[block_id]], [[valid_from]], [[valid_through]], [[plain_text]], [[rich_text]]
		FROM {{leafen_page_history_text_spans}} WHERE [[page_id]] = {:page} ORDER BY [[block_id]], [[valid_from]]`),
		func(row *workspaceMoveHistoryTextSpan) error {
			return writer.line(workspaceMoveHistoryLine{TextSpan: row})
		}); err != nil {
		return err
	}
	if err := eachWorkspaceMoveHistoryRow(of(`SELECT [[id]], [[version_id]], [[name]], [[author_id]], [[created_at]], [[updated_at]]
		FROM {{leafen_page_history_bookmarks}} WHERE [[page_id]] = {:page} ORDER BY [[id]]`),
		func(row *workspaceMoveHistoryBookmark) error {
			return writer.line(workspaceMoveHistoryLine{Bookmark: row})
		}); err != nil {
		return err
	}
	return writer.line(workspaceMoveHistoryLine{End: page})
}

// workspaceMoveBundlePages are the pages and database pages a bundle
// carries, in its order: of each line of its entities only the kind and
// the value's ID, the rest read past as it comes (workspace_move_bundle_lines.go).
func workspaceMoveBundlePages(bundlePath string) ([]string, error) {
	pages, seen := []string{}, map[string]bool{}
	found, err := eachWorkspaceMoveBundleLine(bundlePath, workspaceExportEntitiesPath, func(lines *workspaceMoveHistoryReader) error {
		kind, id := "", ""
		err := lines.object(func(key string) error {
			switch key {
			case "kind":
				return lines.text(&kind)
			case "value":
				return lines.member("id", &id)
			}
			return lines.skip(nil)
		})
		if err == nil && (kind == workspaceExportItemPage || kind == workspaceExportItemRow) && id != "" && !seen[id] {
			seen[id] = true
			pages = append(pages, id)
		}
		return err
	})
	if err != nil {
		return nil, errors.New("a line of the bundle's entities doesn't read")
	}
	if !found {
		return nil, errors.New("the bundle has no entities")
	}
	return pages, nil
}
