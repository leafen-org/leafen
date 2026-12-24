package store

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// ListState is a list as one of its versions keeps it.
type ListState struct {
	Title string
	List  List
	Items []ListItem
}

// SettleList keeps how a list stands as its newest version, a new one when
// the last began versionEvery ago, or was another person's — so the history
// names each who wrote. An edit comes before it: what a version holds is how
// the list stood at the end of that while.
func (store *Store) SettleList(ctx context.Context, file File, at time.Time) error {
	list, err := store.ListOf(ctx, file.PK)
	if err != nil {
		return err
	}
	state := ListState{Title: file.Title, List: list}
	for _, archived := range []bool{false, true} {
		items, err := store.ListItems(ctx, file.PK, archived, -1<<62, 0)
		if err != nil {
			return err
		}
		state.Items = append(state.Items, items...)
	}
	return store.Write(ctx, func(w *Writer) error {
		_, err := w.keepVersion(file, state, at)
		return err
	})
}

// keepVersion keeps how a list stands as its newest version, or in a new one
// (SettleList); it answers which.
func (w *Writer) keepVersion(file File, state ListState, at time.Time) (int64, error) {
	kept, err := packed(state)
	if err != nil {
		return 0, err
	}
	list := state.List
	var last, began, lastBy int64
	if err := w.row(`SELECT ifnull(max(version), 0), ifnull(max(began_at), 0) FROM list_versions WHERE list = ?`, file.PK).Scan(&last, &began); err != nil {
		return 0, err
	}
	if err := w.row(`SELECT ifnull((SELECT edited_by FROM list_versions WHERE list = ? AND version = ?), 0)`, file.PK, last).Scan(&lastBy); err != nil {
		return 0, err
	}
	if at.Unix()-began >= int64(versionEvery/time.Second) || (lastBy != 0 && list.EditedBy != 0 && lastBy != list.EditedBy) {
		last, began = last+1, at.Unix()
	}
	if _, err := w.exec(`INSERT INTO list_versions (list, version, state, title, edited_by, began_at, edited_at)
		VALUES (?, ?, ?, ?, nullif(?, 0), ?, ?)
		ON CONFLICT (list, version) DO UPDATE SET state = excluded.state, title = excluded.title, edited_by = excluded.edited_by, edited_at = excluded.edited_at`,
		file.PK, last, kept, file.Title, list.EditedBy, began, list.EditedAt); err != nil {
		return 0, err
	}
	_, err = w.exec(`DELETE FROM list_versions WHERE list = ? AND version <= ?`, file.PK, last-mostListVersions)
	return last, err
}

// mostListVersions is how many versions a list keeps.
const mostListVersions = 200

func packed(state ListState) ([]byte, error) {
	var kept bytes.Buffer
	writer := gzip.NewWriter(&kept)
	if err := errors.Join(json.NewEncoder(writer).Encode(state), writer.Close()); err != nil {
		return nil, err
	}
	return kept.Bytes(), nil
}

// ListVersions are a list's kept versions, the newest first.
func (store *Store) ListVersions(ctx context.Context, file int64) ([]CanvasVersion, error) {
	return scanVersions(store.db.QueryContext(ctx, `SELECT version, title, ifnull(edited_by, 0), edited_at FROM list_versions WHERE list = ? ORDER BY version DESC`, file))
}

// ListVersion is a list as one of its versions kept it.
func (store *Store) ListVersion(ctx context.Context, file, version int64) (ListState, error) {
	state, kept := ListState{}, []byte{}
	err := store.db.QueryRowContext(ctx, `SELECT state FROM list_versions WHERE list = ? AND version = ?`, file, version).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return state, ErrNotFound
	} else if err != nil {
		return state, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(kept))
	if err != nil {
		return state, err
	}
	whole, err := io.ReadAll(reader)
	if err != nil {
		return state, err
	}
	return state, json.Unmarshal(whole, &state)
}

// EmptyList takes out a list's items while nothing is written in any of them;
// false, with all of them left, where something is.
func (w *Writer) EmptyList(list int64) (bool, error) {
	var written bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM list_items WHERE list = ?1 AND (cells != '{}' OR archived_at IS NOT NULL OR parent IS NOT NULL))
		OR EXISTS (SELECT 1 FROM file_comments WHERE file = ?1)`, list).Scan(&written); err != nil || written {
		return false, err
	}
	_, err := w.exec(`DELETE FROM list_items WHERE list = ?`, list)
	return err == nil, err
}

// RestoreItems puts a list's items back as a version kept them, under the
// IDs they had; it answers them as they are kept now.
func (w *Writer) RestoreItems(list int64, items []ListItem) ([]ListItem, error) {
	if _, err := w.exec(`DELETE FROM list_items WHERE list = ?`, list); err != nil {
		return nil, err
	}
	restored, fresh := []ListItem{}, map[int64]int64{}
	for _, parents := range []bool{true, false} {
		for _, item := range items {
			if (item.Parent == 0) != parents {
				continue
			}
			was := item.PK
			item.List, item.Parent = list, fresh[item.Parent]
			item, err := w.AddListItem(item)
			if err != nil {
				return nil, err
			}
			fresh[was] = item.PK
			if item.Archived {
				if _, err := w.exec(`UPDATE list_items SET archived_at = updated_at WHERE pk = ?`, item.PK); err != nil {
					return nil, err
				}
			}
			restored = append(restored, item)
		}
	}
	return restored, nil
}
