package v3

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"sort"
	"strings"
	"sync"

	"leafen.org/leafen/internal/storedfiles"
)

// A file's bytes are kept as pieces cut where the content itself says
// (content-defined chunking, FastCDC's way, as Dropbox and restic keep
// theirs): the same piece is kept once however many versions and copies
// hold it, so a version that changed a little keeps only the pieces that
// changed, and its backup is small too. The pieces are the file's bytes as
// they came, cut and never rewritten: put back in order they are the file,
// byte for byte, whatever its kind.
//
// A version names its bytes by a content reference: "c:" and a content's ID
// for pieces, or, for a version written before the pieces, the key of its
// bytes whole in the stored files.

const (
	chunkMin  = 256 << 10
	chunkAvg  = 1 << 20
	chunkMax  = 4 << 20
	chunkedOf = "c:"
)

// gear is the rolling hash's table: 256 numbers from a fixed seed. It never
// changes — a change would cut new files where old ones weren't, and the
// same pieces would no longer be found.
var gear = func() (table [256]uint64) {
	state := uint64(0x6c6561666e647276) // "leafndrv"
	for i := range table {
		state += 0x9e3779b97f4a7c15
		z := state
		z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
		z = (z ^ z>>27) * 0x94d049bb133111eb
		table[i] = z ^ z>>31
	}
	return table
}()

// The masks look at the hash's top bits, which follow the last 64 bytes:
// a harder one before the average length and an easier one after it, so
// pieces gather near the average (FastCDC's normalized chunking).
const (
	maskHard = uint64(1<<22-1) << (64 - 22)
	maskEasy = uint64(1<<18-1) << (64 - 18)
)

// cut is where the next piece of data ends.
func cut(data []byte) int {
	n := len(data)
	if n <= chunkMin {
		return n
	}
	if n > chunkMax {
		n = chunkMax
	}
	normal := chunkAvg
	if normal > n {
		normal = n
	}
	var hash uint64
	i := chunkMin
	for ; i < normal; i++ {
		hash = hash<<1 + gear[data[i]]
		if hash&maskHard == 0 {
			return i + 1
		}
	}
	for ; i < n; i++ {
		hash = hash<<1 + gear[data[i]]
		if hash&maskEasy == 0 {
			return i + 1
		}
	}
	return n
}

// castagnoli is the CRC-32C a client may send with a content (sentWhole).
var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// piece is one piece of a content: its hash names it, its key holds it.
type piece struct {
	hash, key string
	size      int64
	fresh     bool // put now, not yet recorded
}

// putting are the pieces of contents being put now, by their keys and their
// hashes: nothing records a piece until its version is written, and an
// upload may take longer than the day an unrecorded one is left alone. The
// clean-up of the stored files (Holds) and of the pieces' records
// (forgetContents) leaves them.
var putting = struct {
	mutex sync.Mutex
	held  map[string]int
}{held: map[string]int{}}

// holding says whether a piece, by its key or its hash, is of a content being put.
func holding(name string) bool {
	putting.mutex.Lock()
	defer putting.mutex.Unlock()
	return putting.held[name] > 0
}

// hold is what one content being put holds, until it is released.
type hold struct {
	names    []string
	released bool
}

func (held *hold) piece(p piece) {
	putting.mutex.Lock()
	defer putting.mutex.Unlock()
	if held.released {
		return
	}
	for _, name := range []string{p.key, p.hash} {
		putting.held[name]++
		held.names = append(held.names, name)
	}
}

func (held *hold) release() {
	putting.mutex.Lock()
	defer putting.mutex.Unlock()
	for _, name := range held.names {
		if putting.held[name]--; putting.held[name] <= 0 {
			delete(putting.held, name)
		}
	}
	held.names, held.released = nil, true
}

// putPieces cuts body into pieces and puts each one not kept already,
// reading exactly size bytes, or all there is where size is unknown (-1): a
// body of no given length — a multipart upload's content, a WebDAV PUT sent
// in chunks — goes into the drive's area piece by piece as it arrives, each
// piece meeting the data disk's floor, rather than first into the server's
// temporary folder, which no floor guards.
func (api *API) putPieces(ctx context.Context, body io.Reader, size int64) (*content, error) {
	whole, sum, short, crc := sha256.New(), md5.New(), sha1.New(), crc32.New(castagnoli)
	bounded := body
	if size >= 0 {
		bounded = io.LimitReader(body, size+1)
	}
	// No more room than the content takes: an import brings in tens of
	// thousands of small files one after another.
	room := chunkMax
	if size >= 0 && size < chunkMax {
		room = int(size) + 1
	}
	reader := bufio.NewReaderSize(io.TeeReader(bounded, io.MultiWriter(whole, sum, short, crc)), room)
	stored := &content{size: size}
	// Held until the request ends, its version written by then; work that
	// outlasts one gives each of its writes a context that ends with it.
	held := &hold{}
	if ctx.Done() == nil {
		defer held.release()
	} else {
		context.AfterFunc(ctx, held.release)
	}
	buffer := make([]byte, 0, room)
	var read int64
	for {
		for len(buffer) < room {
			n, err := reader.Read(buffer[len(buffer):room])
			buffer = buffer[:len(buffer)+n]
			read += int64(n)
			if err == io.EOF {
				break
			}
			if err != nil {
				api.dropPieces(ctx, stored.pieces)
				return nil, err
			}
		}
		if size >= 0 && read > size {
			api.dropPieces(ctx, stored.pieces)
			return nil, storedfiles.ErrSize
		}
		if len(buffer) == 0 {
			break
		}
		end := cut(buffer)
		data := buffer[:end]
		hashed := sha256.Sum256(data)
		found := piece{hash: hex.EncodeToString(hashed[:]), size: int64(len(data))}
		// A piece kept already is held as it is found — its time made now's, so
		// the tending that lets go of pieces no content has leaves it a day —
		// as nothing records it until the version is written.
		err := api.store.DB().ChangeRowContext(ctx, `UPDATE chunks SET created_time = ? WHERE hash = ? AND size = ? RETURNING key`,
			Now(), found.hash, found.size).Scan(&found.key)
		if errors.Is(err, sql.ErrNoRows) {
			put, err := api.files.Put(ctx, bytes.NewReader(data), found.size)
			if err != nil {
				api.dropPieces(ctx, stored.pieces)
				return nil, err
			}
			found.key, found.fresh = put.Key, true
		} else if err != nil {
			api.dropPieces(ctx, stored.pieces)
			return nil, err
		}
		held.piece(found)
		stored.pieces = append(stored.pieces, found)
		buffer = append(buffer[:0], buffer[end:]...)
	}
	if size < 0 {
		stored.size = read
	} else if read != size {
		api.dropPieces(ctx, stored.pieces)
		return nil, storedfiles.ErrSize
	}
	stored.md5, stored.sha256, stored.sha1 = hex.EncodeToString(sum.Sum(nil)), hex.EncodeToString(whole.Sum(nil)), hex.EncodeToString(short.Sum(nil))
	stored.crc32c = crc.Sum32()
	return stored, nil
}

// dropPieces lets go of the pieces put for a content not recorded.
func (api *API) dropPieces(ctx context.Context, pieces []piece) {
	for _, p := range pieces {
		if p.fresh {
			_ = api.files.Delete(context.WithoutCancel(ctx), p.key)
		}
	}
}

// errPieceGone is a piece found kept that was let go of before its content
// was recorded: the version isn't written, and sent again its bytes go in anew.
var errPieceGone = errors.New("drive: a piece found kept was let go of before the content was recorded")

// recordContent writes a content's pieces and gives its reference, in the
// transaction its version is written in. A content already recorded (a
// copy's) keeps its reference. A piece found kept must still be kept, under
// the key it was found by: one let go of meanwhile — an upload longer than
// the day it was held — fails the record rather than point at no bytes.
func recordContent(ctx context.Context, q querier, body *content) (string, error) {
	if body.key != "" {
		return body.key, nil
	}
	id := NewID()
	now := Now()
	if _, err := q.ExecContext(ctx, `INSERT INTO contents (id, size, md5, sha256, sha1, created_time) VALUES (?, ?, ?, ?, ?, ?)`,
		id, body.size, body.md5, body.sha256, body.sha1, now); err != nil {
		return "", err
	}
	for seq, p := range body.pieces {
		if p.fresh {
			if _, err := q.ExecContext(ctx, `INSERT INTO chunks (hash, key, size, created_time) VALUES (?, ?, ?, ?)
				ON CONFLICT (hash) DO UPDATE SET created_time = excluded.created_time`, p.hash, p.key, p.size, now); err != nil {
				return "", err
			}
		} else {
			held, err := q.ExecContext(ctx, `UPDATE chunks SET created_time = ? WHERE hash = ? AND key = ?`, now, p.hash, p.key)
			if err != nil {
				return "", err
			}
			if n, err := held.RowsAffected(); err != nil || n != 1 {
				return "", errPieceGone
			}
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO content_chunks (content_id, seq, hash) VALUES (?, ?, ?)`, id, seq, p.hash); err != nil {
			return "", err
		}
	}
	body.key = chunkedOf + id
	return body.key, nil
}

// readable says whether a content's bytes are all there: each of its
// pieces opens, or its bytes kept whole do.
func (api *API) readable(ctx context.Context, ref string) error {
	keys := []string{ref}
	if strings.HasPrefix(ref, chunkedOf) {
		keys = nil
		rows, err := api.store.DB().QueryContext(ctx, `SELECT c.key FROM content_chunks p JOIN chunks c ON c.hash = p.hash
			WHERE p.content_id = ? ORDER BY p.seq`, strings.TrimPrefix(ref, chunkedOf))
		if err != nil {
			return err
		}
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				rows.Close()
				return err
			}
			keys = append(keys, key)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for at, key := range keys {
		opened, err := api.files.Open(ctx, key)
		if err != nil {
			// Said without the stored file's own name, which is the server's.
			_ = err
			return fmt.Errorf("piece %d of %d of its content is missing or can't be read", at+1, len(keys))
		}
		opened.Close()
	}
	return nil
}

// openContent opens a version's bytes from the start or any point.
func (api *API) openContent(ctx context.Context, ref string) (io.ReadSeekCloser, error) {
	if !strings.HasPrefix(ref, chunkedOf) {
		return api.files.Open(ctx, ref)
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT c.key, c.size FROM content_chunks p JOIN chunks c ON c.hash = p.hash
		WHERE p.content_id = ? ORDER BY p.seq`, strings.TrimPrefix(ref, chunkedOf))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []piece
	for rows.Next() {
		var p piece
		if err := rows.Scan(&p.key, &p.size); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return api.joined(ctx, list), rows.Err()
}

// openPut opens a content put in, before or after its version is written.
func (api *API) openPut(ctx context.Context, body *content) (io.ReadSeekCloser, error) {
	if body.key != "" {
		return api.openContent(ctx, body.key)
	}
	return api.joined(ctx, body.pieces), nil
}

// joined reads pieces as the one content they are.
func (api *API) joined(ctx context.Context, list []piece) *pieces {
	whole := &pieces{ctx: ctx, area: api.files, list: list}
	for _, p := range list {
		whole.starts = append(whole.starts, whole.size)
		whole.size += p.size
	}
	return whole
}

// pieces reads a content's pieces in order as one stream, opening each as
// it is reached. starts holds where each piece begins, so a read finds its
// piece by halving rather than counting from the first, and a read that
// goes on where the last stopped, in the piece open, neither looks nor
// seeks: reading a content through takes as long as its pieces' bytes, not
// as their count squared.
type pieces struct {
	ctx      context.Context
	area     *storedfiles.Area
	list     []piece
	starts   []int64
	size, at int64
	open     storedfiles.Reader
	openAt   int
	// openPos is where in the open piece its reader stands.
	openPos int64
}

func (p *pieces) Read(buffer []byte) (int, error) {
	if p.at >= p.size {
		return 0, io.EOF
	}
	index := p.openAt
	if p.open == nil || p.at < p.starts[index] || p.at >= p.starts[index]+p.list[index].size {
		index = sort.Search(len(p.list), func(i int) bool { return p.starts[i]+p.list[i].size > p.at })
	}
	start := p.starts[index]
	if p.open == nil || p.openAt != index {
		if p.open != nil {
			p.open.Close()
		}
		reader, err := p.area.Open(p.ctx, p.list[index].key)
		if err != nil {
			p.open = nil
			return 0, fmt.Errorf("a piece of the content: %w", err)
		}
		p.open, p.openAt, p.openPos = reader, index, 0
	}
	if p.openPos != p.at-start {
		if _, err := p.open.Seek(p.at-start, io.SeekStart); err != nil {
			return 0, err
		}
		p.openPos = p.at - start
	}
	n, err := p.open.Read(buffer[:min(int64(len(buffer)), start+p.list[index].size-p.at)])
	p.at += int64(n)
	p.openPos += int64(n)
	if err == io.EOF && n > 0 {
		err = nil
	}
	return n, err
}

func (p *pieces) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += p.at
	case io.SeekEnd:
		offset += p.size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start")
	}
	p.at = offset
	return offset, nil
}

func (p *pieces) Close() error {
	if p.open != nil {
		return p.open.Close()
	}
	return nil
}
