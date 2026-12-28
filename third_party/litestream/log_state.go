package litestream

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/superfly/ltx"
)

// Leafen's addition to Litestream: how much of a database's WAL is in L0 files.
//
// Pos and the replica's own position tell which L0 files have gone, and nothing
// of what no L0 file holds yet. A commit is in the WAL alone until the monitor
// looks, every second, and for as long as its file is being put together: half
// a minute for half a gigabyte, or for the whole database where the WAL was
// started over. It is there alone too while the files can't be written, on a
// full disk, for as long as that lasts. The two positions agree all that time.

// LogPlace is a place in a WAL: the two salts name the WAL, which change each
// time it is started over, and Offset is a byte in it. The zero LogPlace is no
// place, as in a WAL that is empty.
type LogPlace struct {
	Salt1, Salt2 uint32
	Offset       int64
}

func (place LogPlace) sameLog(other LogPlace) bool {
	return place.Offset > 0 && other.Offset > 0 && place.Salt1 == other.Salt1 && place.Salt2 == other.Salt2
}

// LogState is how far a database's WAL goes, and how far the L0 files do.
type LogState struct {
	// End is where the last commit in the WAL ends.
	End LogPlace
	// Read is where the last L0 file ends, in the WAL it was made of.
	Read LogPlace
}

// Waits is whether the WAL may hold a commit that no L0 file does. A WAL started
// over since the last file counts as one: what the next file begins with, the
// WAL or the whole database, only its making finds out.
func (state LogState) Waits() bool {
	return !state.Read.sameLog(state.End) || state.Read.Offset < state.End.Offset
}

// Holds is whether the L0 files hold all that was in the WAL up to a place an
// earlier state ended at. A WAL is started over only once all of it is in L0
// files, or the first file after it is the whole database.
func (state LogState) Holds(place LogPlace) bool {
	if state.Read.sameLog(place) {
		return state.Read.Offset >= place.Offset
	}
	return state.Read.sameLog(state.End)
}

// LogState reads both, beside the sync that may be going on. The WAL is read
// first: where nothing waits, all that was committed as it was called is in L0
// files.
func (db *DB) LogState(ctx context.Context) (state LogState, err error) {
	handle, pageSize, err := db.logHandle(ctx)
	if err != nil {
		return state, err
	}
	if state.End, err = db.logEnd(ctx, handle, pageSize); err != nil {
		return state, err
	}
	pos, err := db.Pos()
	if err != nil {
		return state, fmt.Errorf("pos: %w", err)
	} else if pos.TXID == 0 {
		return state, nil
	}
	path := db.LTXPath(0, pos.TXID, pos.TXID)
	file, err := os.Open(path)
	if err != nil {
		return state, NewLTXError("open", path, 0, uint64(pos.TXID), uint64(pos.TXID), err)
	}
	defer func() { _ = file.Close() }()
	header, _, err := ltx.PeekHeader(file)
	if err != nil {
		return state, NewLTXError("decode", path, 0, uint64(pos.TXID), uint64(pos.TXID), fmt.Errorf("%w: %w", ErrLTXCorrupted, err))
	}
	state.Read = LogPlace{Salt1: header.WALSalt1, Salt2: header.WALSalt2, Offset: header.WALOffset + header.WALSize}
	return state, nil
}

// logHandle is the database's connections, not waited for where the database is
// being opened: that asks the replica's place, which may not answer.
func (db *DB) logHandle(ctx context.Context) (*sql.DB, int, error) {
	for try := 0; !db.mu.TryRLock(); try++ {
		if try == 20 {
			return nil, 0, &DBNotReadyError{Reason: "being opened"}
		}
		select {
		case <-ctx.Done():
			return nil, 0, context.Cause(ctx)
		case <-time.After(5 * time.Millisecond):
		}
	}
	defer db.mu.RUnlock()
	if db.db == nil || db.pageSize == 0 {
		return nil, 0, &DBNotReadyError{Reason: "not open"}
	}
	return db.db, db.pageSize, nil
}

// logEnd is where the last commit in the WAL ends.
func (db *DB) logEnd(ctx context.Context, handle *sql.DB, pageSize int) (LogPlace, error) {
	for try := 0; try < 10; try++ {
		before, err := db.logStart()
		if err != nil || before == (LogPlace{}) {
			return LogPlace{}, err
		}
		var busy, frameN, copiedN int
		if err := handle.QueryRowContext(ctx, `PRAGMA main.wal_checkpoint(NOOP)`).Scan(&busy, &frameN, &copiedN); err != nil && !isSQLiteBusyError(err) {
			return LogPlace{}, fmt.Errorf("query the wal's frames: %w", err)
		} else if err == nil && busy == 0 && frameN >= 0 {
			// The frames counted are those of the WAL whose header was read.
			if after, err := db.logStart(); err != nil {
				return LogPlace{}, err
			} else if after == before {
				before.Offset += int64(frameN) * int64(pageSize+WALFrameHeaderSize)
				return before, nil
			}
		}
		select {
		case <-ctx.Done():
			return LogPlace{}, context.Cause(ctx)
		case <-time.After(time.Millisecond):
		}
	}
	return LogPlace{}, errors.New("the wal is started over again and again")
}

// logStart is where the WAL's frames begin, zero for one that is empty.
func (db *DB) logStart() (LogPlace, error) {
	header, err := readWALHeader(db.WALPath())
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return LogPlace{}, nil
	} else if err != nil {
		return LogPlace{}, fmt.Errorf("read the wal's header: %w", err)
	}
	return LogPlace{Salt1: binary.BigEndian.Uint32(header[16:]), Salt2: binary.BigEndian.Uint32(header[20:]), Offset: WALHeaderSize}, nil
}
