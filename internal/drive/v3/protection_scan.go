package v3

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/dlp"
)

// The files are looked at for the data protection rules (protection.go)
// beside the requests that change them, after the search has read their
// words: the ones that changed, and when a rule did, every file. What a rule
// finds is kept whether or not the rule holds for the file — a file goes from
// one person to another, a person from a unit to another —, and is asked of
// its place each time (guards); the log hears of it once it holds.

// protectFewest and protectMost are how many files one write of this takes,
// and protectSpan how long a turn of it goes on before what came meanwhile
// has its own.
const (
	protectFewest = 20
	protectMost   = 160
	protectSpan   = 30 * time.Second
)

// looked is a file as the rules found it.
type looked struct {
	item  *file
	times int64
	place protectedPlace
	// met is what each rule that is met found, by the rule's ID, and unread
	// the rules that couldn't be asked yet: the file's words aren't read.
	met    map[string][]dlp.Find
	unread []string
}

// protectTurn looks at the files that wait, saying whether more do.
func (api *API) protectTurn(ctx context.Context) (bool, error) {
	turns, until := newPace(ctx, api.store.DB(), &api.requests, protectFewest, protectMost), time.Now().Add(protectSpan)
	for {
		more, err := api.protectSome(ctx, turns.size())
		if err != nil || !more {
			return false, err
		}
		if time.Now().After(until) {
			return true, nil
		}
		if err := turns.next(ctx); err != nil {
			return false, err
		}
	}
}

func (api *API) protectSome(ctx context.Context, size int) (bool, error) {
	db := api.store.DB()
	rules, ready, err := api.protections(ctx)
	if err != nil {
		return false, err
	}
	rules = slices.DeleteFunc(slices.Clone(rules), func(rule *protectionRule) bool { return rule.State != ruleActive })
	if len(rules) == 0 {
		return false, api.letProtectionGo(ctx)
	}
	waiting := map[string]int64{}
	var ids []string
	rows, err := db.QueryContext(ctx, `SELECT file_id, times FROM protection_pending LIMIT ?`, size)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id string
		var times int64
		if err := rows.Scan(&id, &times); err != nil {
			rows.Close()
			return false, err
		}
		ids, waiting[id] = append(ids, id), times
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	walking := len(ids) == 0
	if walking {
		var cursor sql.NullString
		if err := db.QueryRowContext(ctx, `SELECT cursor FROM protection_state WHERE id = 1`).Scan(&cursor); err != nil {
			return false, err
		}
		if !cursor.Valid {
			if err := api.letProtectionGo(ctx); err != nil {
				return false, err
			}
			return false, api.protectPlaces(ctx)
		}
		if ids, err = idsOf(ctx, db, `SELECT id FROM files WHERE id > ? ORDER BY id LIMIT ?`, cursor.String, size); err != nil {
			return false, err
		}
	}
	all := make([]*looked, 0, len(ids))
	for _, id := range ids {
		one, err := api.lookAt(ctx, id, rules, ready)
		if err != nil {
			return false, err
		}
		if one == nil {
			one = &looked{item: &file{ID: id}}
		}
		one.times = waiting[id]
		all = append(all, one)
	}
	return true, api.keepLooked(ctx, rules, all, walking)
}

// lookAt asks the rules about a file, nil for one that is gone or is no file.
func (api *API) lookAt(ctx context.Context, id string, rules []*protectionRule, ready map[string]dlp.Detector) (*looked, error) {
	item := &file{ID: id}
	one := &looked{item: item, met: map[string][]dlp.Find{}}
	var text, key sql.NullString
	var waits, app, sent bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT f.name, f.mime_type, f.owner_id, f.drive_id, f.last_modifying_user_id, t.text, r.blob,
		f.head_revision_id IS NOT NULL AND t.file_id IS NULL AND EXISTS (SELECT 1 FROM text_pending p WHERE p.file_id = f.id),
		f.head_revision_id IS NOT NULL AND t.file_id IS NULL AND f.size <= ? AND EXISTS (SELECT 1 FROM drives d WHERE d.id = f.drive_id AND d.app_id IS NOT NULL),
		EXISTS (SELECT 1 FROM place_files w WHERE w.file_id = f.id AND w.waiting = 1)
		FROM files f LEFT JOIN file_texts t ON t.file_id = f.id AND t.revision_id = f.head_revision_id
		LEFT JOIN revisions r ON r.id = f.head_revision_id WHERE f.id = ?`, textMost, id).
		Scan(&item.Name, &item.MimeType, &item.Owner, &item.Drive, &item.LastModifier, &text, &key, &waits, &app, &sent)
	// What someone sent an app is looked at once the app takes it.
	if errors.Is(err, sql.ErrNoRows) || err == nil && (item.isFolder() || item.isShortcut() || sent) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// An app's file, whose words nothing else asks for, is read for the rules that do.
	if app && !waits && (plainText(item.MimeType) || SearchesText != nil && SearchesText(item.MimeType, item.Name)) &&
		slices.ContainsFunc(rules, func(rule *protectionRule) bool { return rule.condition.Reads("body", "all_content", "suggestion") }) {
		if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO text_pending (file_id, failures) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, afterPeople); err != nil {
			return nil, err
		}
		waits = true
	}
	content := dlp.Content{Name: item.Name, MimeType: item.MimeType, Body: text.String}
	suggestions := slices.ContainsFunc(rules, func(rule *protectionRule) bool { return rule.condition.Reads("suggestion", "all_content") })
	if suggestions && key.Valid && item.MimeType == wordType {
		if content.Suggestions, err = api.suggestionsIn(ctx, key.String); err != nil {
			return nil, err
		}
	}
	if slices.ContainsFunc(rules, func(rule *protectionRule) bool { return rule.condition.Reads("label") }) {
		if content.Labels, err = labelsCarried(ctx, api.store.DB(), id); err != nil {
			return nil, err
		}
	}
	if one.place, err = api.placeOf(ctx, api.store.DB(), item); err != nil {
		return nil, err
	}
	for _, rule := range rules {
		if waits && rule.condition.Reads("body", "all_content", "suggestion") {
			one.unread = append(one.unread, rule.ID)
			continue
		}
		if met, finds := rule.condition.Matches(content, ready); met {
			one.met[rule.ID] = finds
		}
	}
	return one, nil
}

const wordType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"

// suggestionsIn are the changes suggested in a document that no one took
// yet, what they put in and what they take out; "" for one that can't be
// read.
func (api *API) suggestionsIn(ctx context.Context, key string) (string, error) {
	reader, err := api.openContent(ctx, key)
	if err != nil {
		return "", nil
	}
	content, err := io.ReadAll(io.LimitReader(reader, textMost))
	reader.Close()
	if err != nil {
		return "", ctx.Err()
	}
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return "", nil
	}
	body, err := archive.Open("word/document.xml")
	if err != nil {
		return "", nil
	}
	defer body.Close()
	decoder, suggested, writes := xml.NewDecoder(io.LimitReader(body, textMost)), 0, false
	var text strings.Builder
	for text.Len() < plainMost {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch one := token.(type) {
		case xml.StartElement:
			switch one.Name.Local {
			case "ins", "del":
				suggested++
			case "t", "delText":
				writes = suggested > 0
			}
		case xml.EndElement:
			switch one.Name.Local {
			case "ins", "del":
				suggested--
				text.WriteByte('\n')
			case "t", "delText":
				writes = false
			}
		case xml.CharData:
			if writes {
				text.Write(one)
			}
		}
	}
	return text.String(), ctx.Err()
}

// keepLooked keeps what the rules found in some files, in one write, unless
// a rule changed since they were asked; then the files wait on.
func (api *API) keepLooked(ctx context.Context, rules []*protectionRule, all []*looked, walking bool) error {
	units, err := api.directory.Units(ctx)
	if err != nil {
		return err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var round int64
	if err := tx.QueryRowContext(ctx, `SELECT round FROM protection_state WHERE id = 1`).Scan(&round); err != nil || round != api.protectionRound() {
		return err
	}
	ids := make([]string, 0, len(all))
	for _, one := range all {
		ids = append(ids, one.item.ID)
	}
	type finding struct {
		found       string
		holds, told bool
	}
	kept := map[string]map[string]finding{}
	rows, err := tx.QueryContext(ctx, `SELECT file_id, rule_id, found, holds, told FROM protection_findings WHERE file_id IN (SELECT value FROM json_each(?))`, listed(ids))
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, rule string
		var one finding
		if err := rows.Scan(&id, &rule, &one.found, &one.holds, &one.told); err != nil {
			rows.Close()
			return err
		}
		if kept[id] == nil {
			kept[id] = map[string]finding{}
		}
		kept[id][rule] = one
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now, administrators := Now(), sync.OnceValues(func() ([]string, error) { return api.administrators(ctx, tx) })
	for _, one := range all {
		id := one.item.ID
		for _, rule := range rules {
			finds, met := one.met[rule.ID]
			before, had := kept[id][rule.ID]
			holds := rule.holds(units, one.place)
			switch {
			case met:
				found, err := json.Marshal(orNone(finds))
				if err != nil {
					return err
				}
				tells := holds && !before.told
				if had && before.found == string(found) && before.holds == holds && !tells {
					break
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO protection_findings (file_id, rule_id, found, holds, told, time) VALUES (?, ?, ?, ?, ?, ?)
					ON CONFLICT (file_id, rule_id) DO UPDATE SET found = excluded.found, holds = excluded.holds, told = told OR excluded.told`,
					id, rule.ID, string(found), holds, tells, now); err != nil {
					return err
				}
				if tells {
					if err := api.tellFound(ctx, tx, rule, one.item, finds, walking, administrators); err != nil {
						return err
					}
				}
			case had && !slices.Contains(one.unread, rule.ID):
				if _, err := tx.ExecContext(ctx, `DELETE FROM protection_findings WHERE file_id = ? AND rule_id = ?`, id, rule.ID); err != nil {
					return err
				}
				if before.told {
					if err := writeLog(ctx, tx, ruleEvent(rule, one.item, eventUnmatched, walking, nil)); err != nil {
						return err
					}
				}
			}
		}
		if one.met != nil {
			if err := api.labelBy(ctx, tx, rules, one.item); err != nil {
				return err
			}
		}
		if !walking {
			if _, err := tx.ExecContext(ctx, `DELETE FROM protection_pending WHERE file_id = ? AND times = ?`, id, one.times); err != nil {
				return err
			}
		}
	}
	if walking {
		var cursor any
		if len(ids) > 0 {
			cursor = ids[len(ids)-1]
		}
		if _, err := tx.ExecContext(ctx, `UPDATE protection_state SET cursor = ? WHERE id = 1`, cursor); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func orNone(finds []dlp.Find) []dlp.Find {
	if finds == nil {
		return []dlp.Find{}
	}
	return finds
}

// letProtectionGo lets go, a few at a time, of what rules found, and of the
// labels they put on, that are taken away or turned off, and of the files
// that wait while none looks at them.
func (api *API) letProtectionGo(ctx context.Context) error {
	db := api.store.DB()
	rules, _, err := api.protections(ctx)
	if err != nil {
		return err
	}
	rules = slices.DeleteFunc(slices.Clone(rules), func(rule *protectionRule) bool { return rule.State != ruleActive })
	var labelled []string
	if err := api.inWrites(ctx, func(size int) (ids []string, err error) {
		labelled, err = idsOf(ctx, db, `SELECT DISTINCT l.file_id FROM protection_rules r JOIN protection_labels l ON l.rule_id = r.id WHERE r.state <> 'ACTIVE' LIMIT ?`, size)
		return labelled, err
	}, func(tx *sql.Tx, _ string) error {
		for _, id := range labelled {
			item := &file{ID: id}
			if err := tx.QueryRowContext(ctx, `SELECT name, mime_type, owner_id, drive_id FROM files WHERE id = ?`, id).Scan(&item.Name, &item.MimeType, &item.Owner, &item.Drive); err != nil {
				return err
			}
			if err := api.labelBy(ctx, tx, rules, item); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT f.file_id FROM protection_rules r JOIN protection_findings f ON f.rule_id = r.id WHERE r.state <> 'ACTIVE' LIMIT ?`, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM protection_findings WHERE file_id IN (SELECT value FROM json_each(?))
			AND rule_id IN (SELECT id FROM protection_rules WHERE state <> 'ACTIVE')`)
	}); err != nil {
		return err
	}
	if err := api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT file_id FROM protection_pending WHERE NOT EXISTS (SELECT 1 FROM protection_rules WHERE state = 'ACTIVE') LIMIT ?`, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM protection_pending WHERE file_id IN (SELECT value FROM json_each(?))
			AND NOT EXISTS (SELECT 1 FROM protection_rules WHERE state = 'ACTIVE')`)
	}); err != nil {
		return err
	}
	gone, err := idsOf(ctx, db, `SELECT id FROM protection_rules WHERE state = 'DELETED'`)
	if err != nil || len(gone) == 0 {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM protection_rules WHERE state = 'DELETED' AND NOT EXISTS (SELECT 1 FROM protection_findings f WHERE f.rule_id = protection_rules.id)`)
	return err
}
