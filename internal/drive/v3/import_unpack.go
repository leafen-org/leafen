package v3

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/storedfiles"
)

// Unpacking one of an import's archives, in turns: a turn puts its files'
// bytes in first, outside any write, then records them together in one
// short one, so the drive's one connection stays others' (pace).

const (
	// importTurn and importMost are how many files a turn records: the fewest
	// while others use the drive and the most alone; a turn holds no more
	// than importTurnBytes of content besides its first file's, and looks at
	// no more than importWindow entries, as many pass unchanged.
	importTurn      = 10
	importMost      = 120
	importTurnBytes = 32 << 20
	importWindow    = 500
	// importSmall is the most a file holds to go in beside others of its
	// turn, importPuts at once.
	importSmall = 1 << 20
	importPuts  = 4
	// importTries is how often a turn that fails for the server's own reason
	// is tried before the import stops, and importStrikes how many files in a
	// row may fail so, each alone, before it is the server and not the file.
	importTries   = 3
	importStrikes = 5
)

// nextArchive is the first archive in whole and not yet unpacked, and how
// many are left when there is none.
func (run *importRun) nextArchive(ctx context.Context) (*importArchive, int, error) {
	db := run.api.store.DB()
	var archive importArchive
	err := db.QueryRowContext(ctx, `SELECT a.seq, a.next_entry, a.name, a.size, COALESCE(a.upload_id, ''), COALESCE(a.blob, ''), a.counted
		FROM import_archives a WHERE a.import_id = ? AND a.done = 0 AND NOT (`+archiveWaits+`) ORDER BY a.seq LIMIT 1`, run.id).
		Scan(&archive.seq, &archive.next, &archive.name, &archive.size, &archive.upload, &archive.blob, &archive.counted)
	if err == nil {
		return &archive, 1, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, 0, err
	}
	var left int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM import_archives WHERE import_id = ? AND done = 0`, run.id).Scan(&left)
	return nil, left, err
}

// archive unpacks one archive and lets go of it: what is left to unpack
// never waits for room the archives done already take.
//
// An archive's list of its entries is held whole while it is unpacked, so one
// of very many can take a small server past its memory, and the import, which
// goes on as the server starts, would at every start: it is begun as work the
// server may end in (account.Checks.Begin), from the entry it is at, and the
// import stops, saying so, once the server ended there again and again.
func (run *importRun) archive(ctx context.Context, archive *importArchive) error {
	place := fmt.Sprintf("%s-%d-%d", run.id, archive.seq, archive.next)
	over, err := run.api.checks.Begin("import", place, archive.size)
	defer over()
	if errors.Is(err, account.ErrSetAside) {
		run.api.checks.BeginAnew("import", place)
		return importStop("serverStopped")
	}
	if err != nil {
		return err
	}
	zipped, reader, err := run.api.openArchive(ctx, *archive)
	switch {
	case errors.Is(err, errArchivesGone):
		return importStop("archivesGone")
	case errors.Is(err, zip.ErrFormat):
		if err := run.commit(ctx, func(q querier, tally *importTally) error {
			tally.files++
			tally.left(archive.name, "notZip", "", 1)
			_, err := q.ExecContext(ctx, `UPDATE import_archives SET counted = 1, done = 1 WHERE import_id = ? AND seq = ?`, run.id, archive.seq)
			if err == nil {
				_, err = q.ExecContext(ctx, `UPDATE imports SET files = files + 1 WHERE id = ?`, run.id)
			}
			return err
		}); err != nil {
			return err
		}
		return run.api.dropArchive(ctx, archive.upload)
	case err != nil:
		return err
	}
	defer reader.from.Close()
	layout, err := run.lay(ctx, archive.name, zipped)
	if err != nil {
		return err
	}
	if err := run.makePlace(ctx); err != nil {
		return err
	}
	if !archive.counted {
		if err := run.readNotes(ctx, zipped, layout); err != nil {
			return err
		}
		if err := run.count(ctx, archive, zipped, layout); err != nil {
			return err
		}
	}
	if err := run.unpack(ctx, archive, zipped, reader, layout); err != nil {
		return err
	}
	return run.api.dropArchive(ctx, archive.upload)
}

// lay reads how an archive is laid out, beside the Takeout's folders the
// import's other archives had.
func (run *importRun) lay(ctx context.Context, name string, zipped *zip.Reader) (archiveLayout, error) {
	db := run.api.store.DB()
	var kept string
	if err := db.QueryRowContext(ctx, `SELECT products FROM imports WHERE id = ?`, run.id).Scan(&kept); err != nil {
		return archiveLayout{}, err
	}
	var products []string
	_ = json.Unmarshal([]byte(kept), &products)
	tops := map[string]bool{}
	for _, product := range products {
		tops[product] = true
	}
	layout := layoutOf(run.source, name, zipped, tops)
	if len(tops) > len(products) {
		products = slices.Sorted(maps.Keys(tops))
		if _, err := db.ExecContext(ctx, `UPDATE imports SET products = ? WHERE id = ?`, listed(products), run.id); err != nil {
			return archiveLayout{}, err
		}
	}
	return layout.under(tops), nil
}

// count reads how many files an archive has to look at and how large, and
// refuses at once what can't fit the storage limit rather than halfway.
func (run *importRun) count(ctx context.Context, archive *importArchive, zipped *zip.Reader, layout archiveLayout) error {
	var files, bytes, needed int64
	for start := 0; start < len(zipped.File); start += importWindow {
		entries, err := run.window(ctx, zipped, layout, start)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.counts() {
				continue
			}
			files++
			bytes += entry.size
			if entry.needed() {
				needed += entry.size
				if entry.known != nil {
					needed -= entry.known.size
				}
			}
		}
	}
	if err := run.fits(ctx, needed); err != nil {
		return err
	}
	return run.commit(ctx, func(q querier, _ *importTally) error {
		_, err := q.ExecContext(ctx, `UPDATE imports SET files = files + ?, bytes = bytes + ? WHERE id = ?`, files, bytes, run.id)
		if err == nil {
			_, err = q.ExecContext(ctx, `UPDATE import_archives SET counted = 1 WHERE import_id = ? AND seq = ?`, run.id, archive.seq)
		}
		return err
	})
}

// fits refuses an import that needs more than the storage limit leaves: the
// shared drive's it goes in, or the person's, whose what they bring is even
// in a folder of someone else's.
func (run *importRun) fits(ctx context.Context, needed int64) error {
	db := run.api.store.DB()
	var drive sql.NullString
	err := db.QueryRowContext(ctx, `SELECT f.drive_id FROM imports i JOIN files f ON f.id = CASE WHEN i.made = 1 THEN i.folder_id ELSE i.parent_id END
		WHERE i.id = ?`, run.id).Scan(&drive)
	if errors.Is(err, sql.ErrNoRows) {
		return importStop("folderGone")
	}
	if err != nil {
		return err
	}
	whose := run.userID
	if drive.Valid {
		whose = ""
	}
	limit, used, limited, err := run.api.limitFor(ctx, db, drive.String, whose)
	if err == nil && limited && needed > 0 && used+needed > limit {
		return importStop("storageQuotaExceeded")
	}
	return err
}

// window are the next entries from start, where each goes, and what the
// place has of it.
func (run *importRun) window(ctx context.Context, zipped *zip.Reader, layout archiveLayout, start int) ([]incoming, error) {
	db := run.api.store.DB()
	end := min(start+importWindow, len(zipped.File))
	entries := make([]incoming, 0, end-start)
	var notes []string
	for _, file := range zipped.File[start:end] {
		entry := layout.place(run.source, file)
		one := incoming{path: entry.path, named: entry.named, folder: entry.folder, size: int64(entry.UncompressedSize64), left: entry.left, leftAs: entry.leftAs, entry: file,
			modified: layout.modifiedOf(file)}
		if !entry.folder && one.path != "" && one.left == "" && run.settings.leavesOut(one.path, one.size, "", one.modified) {
			one.left, one.leftAs = "notWanted", one.named
		}
		if !entry.folder {
			one.sign = entry.sign(one.modified)
			if run.source == "googleDrive" && takeoutNote.MatchString(entry.path) {
				notes = append(notes, entry.path)
			}
		}
		entries = append(entries, one)
	}
	// What says something of another item is none itself.
	said, err := run.notesAmong(ctx, db, notes)
	if err != nil {
		return nil, err
	}
	for at := range entries {
		if said[entries[at].path] && !entries[at].folder {
			entries[at].path = ""
		}
	}
	return entries, run.lookUp(ctx, db, entries)
}

// unpack brings an archive's entries in, from the next one on.
func (run *importRun) unpack(ctx context.Context, archive *importArchive, zipped *zip.Reader, reader *archiveReader, layout archiveLayout) error {
	run.ahead.entries = nil
	total := len(zipped.File)
	tries, strikes, alone := 0, 0, false
	for at := archive.next; at < total || total == 0; {
		// What the turn puts in is held until it is written, no longer: the
		// import goes on for hours.
		putting, written := context.WithCancel(ctx)
		turn, err := run.gather(putting, zipped, reader, layout, at, alone)
		next := at + len(turn)
		if err == nil {
			err = run.record(ctx, archive, turn, next, next == total)
		}
		if err != nil {
			run.letGo(ctx, turn)
			run.ahead.entries = nil
		}
		written()
		var stop importStop
		switch {
		case err == nil:
			if tries == 0 {
				strikes = 0
			}
			at, archive.next, tries, alone = next, next, 0, false
			if at == total {
				return nil
			}
		case ctx.Err() != nil, errors.Is(err, errImportEnded), errors.As(err, &stop):
			return err
		default:
			// The server's own trouble: the turn again, then its files one by
			// one, so that one the drive can't write holds no other back.
			tries++
			if tries < importTries {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(tries) * time.Second):
				}
				alone = true
				continue
			}
			strikes++
			if strikes >= importStrikes {
				return importStop("backendError")
			}
			if err := run.giveUp(ctx, archive, zipped, layout, at); err != nil {
				return importStop("backendError")
			}
			at, archive.next, tries = at+1, at+1, 1
			if at == total {
				return nil
			}
		}
		if err := run.turns.next(ctx); err != nil {
			return err
		}
	}
	return nil
}

// giveUp leaves out the one entry the drive couldn't write.
func (run *importRun) giveUp(ctx context.Context, archive *importArchive, zipped *zip.Reader, layout archiveLayout, at int) error {
	entries, err := run.window(ctx, zipped, layout, at)
	if err != nil {
		return err
	}
	if entries[0].path != "" && entries[0].left == "" {
		entries[0].left = "refused"
	}
	return run.record(ctx, archive, entries[:1], at+1, at+1 == len(zipped.File))
}

// gather is the next turn: the entries from at on, the bytes of those that
// need them put in.
func (run *importRun) gather(ctx context.Context, zipped *zip.Reader, reader *archiveReader, layout archiveLayout, at int, alone bool) ([]incoming, error) {
	ahead := &run.ahead
	if at < ahead.start || at >= ahead.start+len(ahead.entries) {
		entries, err := run.window(ctx, zipped, layout, at)
		if err != nil {
			return nil, err
		}
		ahead.start, ahead.entries = at, entries
	}
	var turn []incoming
	work, size := 0, int64(0)
	for _, one := range ahead.entries[at-ahead.start:] {
		if len(turn) > 0 && (alone || work >= run.turns.size() || size >= importTurnBytes) {
			break
		}
		if one.folder {
			work++
		} else if one.needed() {
			work++
			size += one.size
		}
		turn = append(turn, one)
	}
	// Writing a small file is mostly waiting for the disk, so several go in at
	// once, each read out of the archive first; a larger one goes in as it is
	// read, by itself.
	failed := make([]error, len(turn))
	var writing sync.WaitGroup
	slots := make(chan struct{}, importPuts)
	put := func(index int, sent io.Reader) {
		turn[index].body, failed[index] = run.put(ctx, sent, turn[index].size, path.Base(turn[index].named))
	}
	for index := range turn {
		if one := &turn[index]; one.needed() && ctx.Err() == nil {
			opened, err := one.entry.Open()
			switch {
			case err != nil:
				failed[index] = importRefused("unreadable")
			case one.size > importSmall:
				put(index, opened)
				opened.Close()
			default:
				held, err := io.ReadAll(io.LimitReader(opened, importSmall+1))
				opened.Close()
				if err != nil {
					failed[index] = importRefused("unreadable")
					break
				}
				slots <- struct{}{}
				writing.Go(func() {
					defer func() {
						if broke := recover(); broke != nil {
							failed[index] = fmt.Errorf("drive: putting a file in stopped: %v", broke)
						}
						<-slots
					}()
					put(index, bytes.NewReader(held))
				})
			}
		}
	}
	writing.Wait()
	if err := ctx.Err(); err != nil {
		return turn, err
	}
	if err := reader.storeFailed(); err != nil {
		return turn, err
	}
	for index, err := range failed {
		var refused importRefused
		if errors.As(err, &refused) {
			turn[index].left = string(refused)
		} else if err != nil {
			return turn, err
		}
	}
	return turn, nil
}

// importRefused is why an item's bytes can't come as they are sent.
type importRefused string

func (refused importRefused) Error() string { return importReason(string(refused)) }

// sentReader reads an item's bytes from where they come, keeping apart an
// error in them from one in writing them.
type sentReader struct {
	from   io.Reader
	count  *atomic.Int64
	failed error
}

func (reader *sentReader) Read(buffer []byte) (int, error) {
	n, err := reader.from.Read(buffer)
	reader.count.Add(int64(n))
	if err != nil && err != io.EOF {
		reader.failed = err
	}
	return n, err
}

// put puts an item's bytes into the drive's storage.
func (run *importRun) put(ctx context.Context, sent io.Reader, size int64, name string) (*content, error) {
	from := &sentReader{from: sent, count: &run.reading}
	buffered := bufio.NewReader(from)
	head, _ := buffered.Peek(512)
	body, err := run.api.putPieces(ctx, buffered, size)
	switch {
	case err == nil:
		body.originalName, body.mimeType = name, typeFor(name, head)
		return body, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case from.failed != nil, errors.Is(err, storedfiles.ErrSize):
		return nil, importRefused("unreadable")
	case errors.Is(err, storedfiles.ErrNoRoom):
		return nil, importStop("serverFull")
	}
	return nil, err
}

// letGo lets go of the bytes of a turn that wasn't written.
func (run *importRun) letGo(ctx context.Context, turn []incoming) {
	for _, one := range turn {
		if one.body != nil {
			run.api.dropPieces(ctx, one.body.pieces)
		}
	}
	run.reading.Store(0)
}

// record writes a turn: its items, what it left out and why, how far the
// archive is.
func (run *importRun) record(ctx context.Context, archive *importArchive, turn []incoming, next int, last bool) error {
	return run.commit(ctx, func(q querier, tally *importTally) error {
		if err := run.open(ctx, q); err != nil {
			return err
		}
		for at := range turn {
			if err := run.take(ctx, q, &turn[at], tally); err != nil {
				return err
			}
		}
		_, err := q.ExecContext(ctx, `UPDATE import_archives SET next_entry = ?, done = ? WHERE import_id = ? AND seq = ?`, next, boolInt(last), run.id, archive.seq)
		return err
	})
}
