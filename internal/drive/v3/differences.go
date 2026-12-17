package v3

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/drive/wopi"
	"leafen.org/leafen/internal/servedfiles"
)

// Content sent as what it holds apart from content the other side has: a
// large file's versions hold nearly the same bytes, and the pieces they are
// kept in (chunks.go) say which without either being read. One line of JSON
// gives the size and the parts in order — [0, from, length] a run of the
// bytes the other side has, [1, length] a run of new ones — and the new ones
// follow it, one after another. The office's screens join them, and send
// what they save so (office-web/src/differences.ts).

const differenceType = "application/vnd.leafen.difference"

type difference struct {
	Size  int64     `json:"size"`
	Parts [][]int64 `json:"parts"`
}

// piecesOf is the pieces a content is kept in, in order; none for one kept
// whole, from before the pieces.
func (api *API) piecesOf(ctx context.Context, ref string) ([]piece, error) {
	if !strings.HasPrefix(ref, chunkedOf) {
		return nil, nil
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT c.hash, c.key, c.size FROM content_chunks p JOIN chunks c ON c.hash = p.hash
		WHERE p.content_id = ? ORDER BY p.seq`, strings.TrimPrefix(ref, chunkedOf))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []piece
	for rows.Next() {
		var p piece
		if err := rows.Scan(&p.hash, &p.key, &p.size); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// serveDifference answers the content to as its difference from the content
// from, and whether it did: nothing is answered where either is kept whole
// or their pieces have nothing in common, as the content itself says it then.
func (api *API) serveDifference(response http.ResponseWriter, request *http.Request, from, to string) bool {
	ctx := request.Context()
	has, err := api.piecesOf(ctx, from)
	if err != nil || len(has) == 0 {
		return false
	}
	wanted, err := api.piecesOf(ctx, to)
	if err != nil || len(wanted) == 0 {
		return false
	}
	starts := make(map[string]int64, len(has))
	var at int64
	for _, p := range has {
		starts[p.hash] = at
		at += p.size
	}
	var made difference
	var fresh []piece
	var sent int64
	for _, p := range wanted {
		made.Size += p.size
		last := len(made.Parts) - 1
		if start, ok := starts[p.hash]; ok {
			if last >= 0 && made.Parts[last][0] == 0 && made.Parts[last][1]+made.Parts[last][2] == start {
				made.Parts[last][2] += p.size
			} else {
				made.Parts = append(made.Parts, []int64{0, start, p.size})
			}
			continue
		}
		if last >= 0 && made.Parts[last][0] == 1 {
			made.Parts[last][1] += p.size
		} else {
			made.Parts = append(made.Parts, []int64{1, p.size})
		}
		fresh = append(fresh, p)
		sent += p.size
	}
	if sent == made.Size {
		return false
	}
	head, err := json.Marshal(made)
	if err != nil {
		return false
	}
	head = append(head, '\n')
	body := &pieces{ctx: ctx, area: api.files, list: fresh}
	for _, p := range fresh {
		body.starts = append(body.starts, body.size)
		body.size += p.size
	}
	defer body.Close()
	servedfiles.SignedInHeader(response.Header(), servedfiles.File{Name: "difference", Type: differenceType})
	response.Header().Set("Content-Length", strconv.FormatInt(int64(len(head))+sent, 10))
	if _, err := response.Write(head); err != nil {
		return true
	}
	// Broken off where a piece can't be read: the length given says so to the reader.
	_, _ = io.Copy(response, body)
	return true
}

// differenceMost is how long the line of parts may be, and differenceParts
// how many it may hold.
const (
	differenceMost  = 4 << 20
	differenceParts = 100_000
)

// addedTo is the content a save sent as its difference from one of the
// file's versions makes, read from that version's bytes and the new ones in
// turn, and its size. A version the drive hasn't any more, or a difference
// that doesn't hold together, is wopi.ErrBase: the editor sends the whole.
// So is one that makes more than the version and the new bytes hold, taking
// runs of the version again and again: a small request would otherwise have
// the server write a file of any size, past the most a save may hold.
func (api *API) addedTo(ctx context.Context, fileID, version string, body io.Reader) (io.ReadCloser, int64, error) {
	found, err := scanRevision(api.store.DB().QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, fileID, version))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, wopi.ErrBase
	}
	if err != nil {
		return nil, 0, err
	}
	fresh := bufio.NewReader(body)
	line, err := io.ReadAll(io.LimitReader(&untilNewline{from: fresh}, differenceMost+1))
	if err != nil {
		return nil, 0, err
	}
	var sent difference
	if len(line) > differenceMost || json.Unmarshal(line, &sent) != nil || len(sent.Parts) > differenceParts {
		return nil, 0, wopi.ErrBase
	}
	var whole, kept int64
	for _, part := range sent.Parts {
		switch {
		case len(part) == 3 && part[0] == 0 && part[1] >= 0 && part[2] > 0 && part[2] <= found.size && part[1] <= found.size-part[2]:
			whole += part[2]
			kept += part[2]
		case len(part) == 2 && part[0] == 1 && part[1] > 0 && part[1] <= sent.Size:
			whole += part[1]
		default:
			return nil, 0, wopi.ErrBase
		}
		if whole > sent.Size || kept > found.size {
			return nil, 0, wopi.ErrBase
		}
	}
	if whole != sent.Size {
		return nil, 0, wopi.ErrBase
	}
	base, err := api.openContent(ctx, found.key)
	if err != nil {
		return nil, 0, wopi.ErrBase
	}
	return &joining{base: base, fresh: fresh, parts: sent.Parts}, whole, nil
}

// untilNewline reads up to the first newline, which it takes and doesn't give.
type untilNewline struct {
	from *bufio.Reader
	done bool
}

func (u *untilNewline) Read(into []byte) (int, error) {
	if u.done {
		return 0, io.EOF
	}
	for n := range into {
		b, err := u.from.ReadByte()
		if err != nil {
			return n, err
		}
		if b == '\n' {
			u.done = true
			return n, io.EOF
		}
		into[n] = b
	}
	return len(into), nil
}

// joining reads the content a difference makes.
type joining struct {
	base  io.ReadSeekCloser
	fresh io.Reader
	parts [][]int64
	now   io.Reader
	left  int64
}

func (j *joining) Read(into []byte) (int, error) {
	for j.left == 0 {
		if len(j.parts) == 0 {
			return 0, io.EOF
		}
		part := j.parts[0]
		j.parts = j.parts[1:]
		if part[0] == 1 {
			j.now, j.left = j.fresh, part[1]
			continue
		}
		if _, err := j.base.Seek(part[1], io.SeekStart); err != nil {
			return 0, err
		}
		j.now, j.left = j.base, part[2]
	}
	if int64(len(into)) > j.left {
		into = into[:j.left]
	}
	n, err := j.now.Read(into)
	j.left -= int64(n)
	if err == io.EOF && (n > 0 || j.left > 0) {
		err = nil
		if n == 0 {
			// The new bytes ended before what the parts said.
			err = io.ErrUnexpectedEOF
		}
	}
	return n, err
}

func (j *joining) Close() error { return j.base.Close() }
