package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What this server has sent of its data folder's files, one row a file in its
// log database, which nothing copies (replica_files.go). A look through the
// folder compares every file with it, up to once a second: held whole, with
// the paths a look found beside it, half a million files took a server two
// hundred and fifty megabytes for as long as it ran, and writing all of the
// list out as much again. Read from the disk at each look, the rows would be
// read all day long. So a look goes by a mark of each path, with the size and
// time it was sent at: some fifty bytes a file, however long its path. The
// paths and the contents themselves are read from the rows when they are
// asked for: a file's as it is listed, those of files that went, and all of
// them where the whole list is written.

// replicaFileState is what the replica holds for a path, and the file's
// size and time when it was sent.
type replicaFileState struct {
	Bytes      int64
	ModifiedNS int64
	SHA256     string
}

// replicaFileMark is a path's: as much of its SHA-256 as no two paths share.
type replicaFileMark [16]byte

func replicaFileMarkOf(path string) replicaFileMark {
	digest := sha256.Sum256([]byte(path))
	return replicaFileMark(digest[:16])
}

// replicaFileAsSent is a file's size and time as it was sent, and the last
// look that found it in the folder.
type replicaFileAsSent struct {
	bytes, modifiedNS int64
	look              uint32
}

type replicaFilesSent struct {
	app  core.App
	held map[replicaFileMark]replicaFileAsSent
	// look is the look now, and found how many of those held it found.
	look  uint32
	found int
	// lacking is how many of those held the place lacks the content of, and
	// lostPaths the files neither it nor this server has (replica_files_lost.go).
	lacking   int
	lostPaths map[string]replicaFileState
}

// replicaFilesSentRead is how many rows are read at once where all of them
// are gone through, so no read of the log database lasts long.
const replicaFilesSentRead = 1000

// ensureReplicaFileTable makes the log database's table of what was sent.
func ensureReplicaFileTable(app core.App) error {
	_, err := app.AuxDB().NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_replica_files}} (
		[[path]] TEXT PRIMARY KEY NOT NULL,
		[[bytes]] INTEGER NOT NULL,
		[[modified_ns]] INTEGER NOT NULL,
		[[sha256]] TEXT NOT NULL
	)`).Execute()
	return err
}

// openReplicaFilesSent reads what this server's log database says was sent.
func openReplicaFilesSent(app core.App) (*replicaFilesSent, error) {
	sent := &replicaFilesSent{app: app}
	if err := ensureReplicaFileTable(app); err != nil {
		return nil, err
	}
	return sent, sent.load()
}

// set keeps a file as it was sent, and drop none for its mark.
func (sent *replicaFilesSent) set(mark replicaFileMark, file replicaFileAsSent) {
	sent.drop(mark)
	sent.held[mark] = file
	if file.modifiedNS == replicaFileLacking {
		sent.lacking++
	}
}

func (sent *replicaFilesSent) drop(mark replicaFileMark) {
	if sent.lacks(mark) {
		sent.lacking--
	}
	delete(sent.held, mark)
}

func (sent *replicaFilesSent) load() error {
	count := 0
	if err := sent.app.AuxDB().NewQuery(`SELECT COUNT(*) FROM {{leafen_replica_files}}`).Row(&count); err != nil {
		return err
	}
	sent.held, sent.lacking, sent.lostPaths = make(map[replicaFileMark]replicaFileAsSent, count), 0, map[string]replicaFileState{}
	rows, err := sent.app.AuxDB().NewQuery(`SELECT [[path]], [[bytes]], [[modified_ns]], CASE [[modified_ns]] WHEN {:lost} THEN [[sha256]] ELSE '' END
		FROM {{leafen_replica_files}}`).Bind(dbx.Params{"lost": replicaFileLost}).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		path, content, file := "", "", replicaFileAsSent{}
		if err := rows.Scan(&path, &file.bytes, &file.modifiedNS, &content); err != nil {
			return err
		}
		if file.modifiedNS == replicaFileLost {
			sent.lostPaths[path] = replicaFileState{Bytes: file.bytes, ModifiedNS: file.modifiedNS, SHA256: content}
			continue
		}
		sent.set(replicaFileMarkOf(path), file)
	}
	return rows.Err()
}

// forgetAll has nothing sent.
func (sent *replicaFilesSent) forgetAll() error {
	clear(sent.held)
	clear(sent.lostPaths)
	sent.lacking = 0
	_, err := sent.app.AuxDB().NewQuery(`DELETE FROM {{leafen_replica_files}}`).Execute()
	return err
}

// begins starts a look through the folder.
func (sent *replicaFilesSent) begins() {
	sent.look++
	sent.found = 0
}

// find notes that the look found a file, and says whether it is as it was
// sent.
func (sent *replicaFilesSent) find(path string, bytes, modifiedNS int64) bool {
	mark := replicaFileMarkOf(path)
	file, listed := sent.held[mark]
	if !listed {
		return false
	}
	if file.look != sent.look {
		file.look = sent.look
		sent.held[mark] = file
		sent.found++
	}
	return file.bytes == bytes && file.modifiedNS == modifiedNS
}

// lost is how many of the files sent the look, just over, didn't find.
func (sent *replicaFilesSent) lost() int { return len(sent.held) - sent.found }

// misses is whether a mark is a file's on the list that the look didn't find.
func (sent *replicaFilesSent) misses(mark replicaFileMark) bool {
	file, listed := sent.held[mark]
	return listed && file.look != sent.look
}

// each hands over every file on the list, in the order the rows lie, which a
// disk that seeks reads soonest. A file may be kept or let go of meanwhile.
func (sent *replicaFilesSent) each(ctx context.Context, file func(path string, state replicaFileState) error) error {
	last := int64(math.MinInt64)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		rows := []struct {
			Row        int64  `db:"row"`
			Path       string `db:"path"`
			Bytes      int64  `db:"bytes"`
			ModifiedNS int64  `db:"modified_ns"`
			SHA256     string `db:"sha256"`
		}{}
		if err := sent.app.AuxDB().NewQuery(`SELECT [[rowid]] AS [[row]], [[path]], [[bytes]], [[modified_ns]], [[sha256]] FROM {{leafen_replica_files}}
			WHERE [[rowid]] > {:last} AND [[modified_ns]] <> {:lost} ORDER BY [[rowid]] LIMIT {:most}`).
			Bind(dbx.Params{"last": last, "lost": replicaFileLost, "most": replicaFilesSentRead}).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			if err := file(row.Path, replicaFileState{Bytes: row.Bytes, ModifiedNS: row.ModifiedNS, SHA256: row.SHA256}); err != nil {
				return err
			}
			last = row.Row
		}
		if len(rows) < replicaFilesSentRead {
			return nil
		}
	}
}

// content is the SHA-256 a path was last sent with, "" for one not sent.
func (sent *replicaFilesSent) content(path string) (string, error) {
	if _, listed := sent.held[replicaFileMarkOf(path)]; !listed {
		return "", nil
	}
	contents := []string{}
	err := sent.app.AuxDB().NewQuery(`SELECT [[sha256]] FROM {{leafen_replica_files}} WHERE [[path]] = {:path}`).
		Bind(dbx.Params{"path": path}).Column(&contents)
	if err != nil || len(contents) == 0 {
		return "", err
	}
	return contents[0], nil
}

// remember keeps what was sent, and forgets what was taken off the list.
func (sent *replicaFilesSent) remember(updates map[string]replicaFileState, removed []string) error {
	err := sent.app.AuxRunInTransaction(func(txApp core.App) error {
		tx := txApp.AuxDB()
		for _, path := range removed {
			if _, err := tx.NewQuery(`DELETE FROM {{leafen_replica_files}} WHERE [[path]] = {:path}`).
				Bind(dbx.Params{"path": path}).Execute(); err != nil {
				return err
			}
		}
		for path, state := range updates {
			if _, err := tx.NewQuery(`INSERT INTO {{leafen_replica_files}} ([[path]], [[bytes]], [[modified_ns]], [[sha256]])
				VALUES ({:path}, {:bytes}, {:modified}, {:sha256})
				ON CONFLICT ([[path]]) DO UPDATE SET [[bytes]] = excluded.[[bytes]],
					[[modified_ns]] = excluded.[[modified_ns]], [[sha256]] = excluded.[[sha256]]`).
				Bind(dbx.Params{"path": path, "bytes": state.Bytes, "modified": state.ModifiedNS, "sha256": state.SHA256}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// A look under way counts those it found: one sent meanwhile is found.
	for _, path := range removed {
		mark := replicaFileMarkOf(path)
		if file, listed := sent.held[mark]; listed && file.look == sent.look {
			sent.found--
		}
		sent.drop(mark)
		delete(sent.lostPaths, path)
	}
	for path, state := range updates {
		mark := replicaFileMarkOf(path)
		if file, listed := sent.held[mark]; !listed || file.look != sent.look {
			sent.found++
		}
		sent.set(mark, replicaFileAsSent{bytes: state.Bytes, modifiedNS: state.ModifiedNS, look: sent.look})
		delete(sent.lostPaths, path)
	}
	return nil
}

// takeOver has the replica's own list be what was sent, where this server has
// none: a server restored elsewhere, or one whose log database went. It
// says no file's time, so each file is compared by its content. All of it is
// kept or nothing: a part would read as all that was sent, and the files it
// lacks that are gone from the folder too, or that a record names still,
// would go off the list unasked.
func (sent *replicaFilesSent) takeOver(listed *replicaFilesListed) error {
	type row struct {
		Path   string `json:"path"`
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	}
	if err := sent.app.AuxRunInTransaction(func(txApp core.App) error {
		rows := make([]row, 0, replicaFilesSentRead)
		put := func() error {
			raw, err := json.Marshal(rows)
			if err != nil || len(rows) == 0 {
				return err
			}
			rows = rows[:0]
			_, err = txApp.AuxDB().NewQuery(`INSERT INTO {{leafen_replica_files}} ([[path]], [[bytes]], [[modified_ns]], [[sha256]])
				SELECT json_extract([[value]], '$.path'), json_extract([[value]], '$.bytes'), 0, json_extract([[value]], '$.sha256')
				FROM json_each({:rows}) WHERE true
				ON CONFLICT ([[path]]) DO NOTHING`).Bind(dbx.Params{"rows": string(raw)}).Execute()
			return err
		}
		if err := listed.each(func(entry scheduledBackupEntry) error {
			rows = append(rows, row{entry.Path, entry.Bytes, entry.SHA256})
			if len(rows) < replicaFilesSentRead {
				return nil
			}
			return put()
		}); err != nil {
			return err
		}
		return put()
	}); err != nil {
		return err
	}
	return sent.load()
}

// writeWholeTo writes a piece that says all of the list, as json.Marshal
// writes a replicaFilesPiece.
func (sent *replicaFilesSent) writeWholeTo(ctx context.Context, output io.Writer, key *scheduledBackupKey) error {
	head, err := json.Marshal(replicaFilesPiece{Format: replicaFilesFormat, Version: replicaFilesVersion, Whole: true, Set: []scheduledBackupEntry{}})
	if err != nil {
		return err
	}
	const end = "]}"
	writer := bufio.NewWriterSize(output, 64<<10)
	_, _ = writer.Write(head[:len(head)-len(end)])
	first := true
	if err := sent.each(ctx, func(path string, state replicaFileState) error {
		entry := scheduledBackupEntry{Path: path, SHA256: state.SHA256, Bytes: state.Bytes}
		if key != nil {
			entry.Blob = key.blobName(state.SHA256)
		}
		raw, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if !first {
			_ = writer.WriteByte(',')
		}
		first = false
		_, err = writer.Write(raw)
		return err
	}); err != nil {
		return err
	}
	_, _ = writer.WriteString(end)
	return writer.Flush()
}
