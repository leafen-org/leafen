package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// A file is saved for later and made a to-do, as a message is ("저장됨에
// 추가", "해야 할 일 추가" on a canvas's or a list's ⋮).

// SaveFile puts a file in someone's saved items; ErrExists when it is there.
func (w *Writer) SaveFile(user int64, file string, at time.Time) error {
	result, err := w.exec(`INSERT INTO saved_items (user, file, saved_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, user, file, seconds(at))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrExists
	}
	return nil
}

// UnsaveFile takes a file out of someone's saved items; ErrNotFound when it
// isn't there.
func (w *Writer) UnsaveFile(user int64, file string) error {
	result, err := w.exec(`DELETE FROM saved_items WHERE user = ? AND file = ?`, user, file)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SavedFile is a file someone saved, and when.
type SavedFile struct {
	File    File
	SavedAt int64
}

// SavedFiles are the files a person saved and hasn't finished, not deleted,
// the newest saved first.
func (store *Store) SavedFiles(ctx context.Context, user int64) ([]SavedFile, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT s.file, s.saved_at FROM saved_items AS s JOIN files AS f ON f.id = s.file
		WHERE s.user = ? AND s.state = 'in_progress' AND f.deleted_at IS NULL ORDER BY s.saved_at DESC, s.id DESC`, user)
	if err != nil {
		return nil, err
	}
	type kept struct {
		id string
		at int64
	}
	ids := []kept{}
	for rows.Next() {
		one := kept{}
		if err := rows.Scan(&one.id, &one.at); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	saved := []SavedFile{}
	for _, one := range ids {
		file, err := store.FileByID(ctx, one.id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, SavedFile{File: file, SavedAt: one.at})
	}
	return saved, nil
}

// stepTodoFiles keeps the file a to-do is of, as a message's to-do keeps
// its message.
const stepTodoFiles = `ALTER TABLE todos ADD COLUMN file TEXT;`

// AddFileTodo makes a person's to-do of a file, titled by its name; one they
// have on it already is answered, open again.
func (w *Writer) AddFileTodo(id string, user int64, title, file string, at time.Time) (string, error) {
	var found string
	err := w.row(`SELECT id FROM todos WHERE user = ? AND file = ?`, user, file).Scan(&found)
	if err == nil {
		_, err = w.exec(`UPDATE todos SET status = 'open', completed_at = NULL, updated_at = ? WHERE id = ?`, at.Unix(), found)
		return found, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	_, err = w.exec(`INSERT INTO todos (id, user, title, file, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, id, user, title, file, at.Unix(), at.Unix())
	return id, err
}
