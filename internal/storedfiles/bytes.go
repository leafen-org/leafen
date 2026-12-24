package storedfiles

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"regexp"
	"strings"
)

// A key is 32 hexadecimal digits after the first two of them as a folder,
// so no folder of an area holds more than a small share of its files.
var keyPattern = regexp.MustCompile(`^([0-9a-f]{2})/([0-9a-f]{32})$`)

// validKey says whether a key could be one Put made.
func validKey(key string) bool {
	parts := keyPattern.FindStringSubmatch(key)
	return parts != nil && parts[2][:2] == parts[1]
}

func newKey() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	name := hex.EncodeToString(raw)
	return name[:2] + "/" + name, nil
}

// Stored is bytes put in: their key in the service's area, how many there
// are and their SHA-256, for the service's record of the file.
type Stored struct {
	Key    string
	Size   int64
	SHA256 string
}

// Put writes size bytes read from body into the service's area under a new
// key. It refuses before writing anything when the data disk hasn't the
// room (ErrNoRoom), and leaves nothing behind when body holds more or fewer
// bytes than size (ErrSize), when reading body fails or when ctx ends.
func (area Area) Put(ctx context.Context, body io.Reader, size int64) (Stored, error) {
	backend, err := current()
	if err != nil {
		return Stored{}, err
	}
	if size < 0 {
		return Stored{}, fmt.Errorf("%w: a size of %d", ErrSize, size)
	}
	if err := backend.Room(size); err != nil {
		return Stored{}, errors.Join(ErrNoRoom, err)
	}
	key, err := newKey()
	if err != nil {
		return Stored{}, err
	}
	sized := &sizedReader{ctx: ctx, body: body, left: size, hash: sha256.New()}
	if err := backend.Write(ctx, area.prefix()+key, sized); err != nil {
		if sized.wrong {
			return Stored{}, ErrSize
		}
		return Stored{}, err
	}
	if sized.wrong || sized.left != 0 {
		// The store wrote what it read and stopped short of the end.
		_ = backend.Delete(context.WithoutCancel(ctx), area.prefix()+key)
		return Stored{}, ErrSize
	}
	return Stored{Key: key, Size: size, SHA256: hex.EncodeToString(sized.hash.Sum(nil))}, nil
}

// Open opens the bytes at a key of the service's area: ErrKey for a key no
// Put made, an error wrapping fs.ErrNotExist for bytes let go of.
func (area Area) Open(ctx context.Context, key string) (Reader, error) {
	backend, err := current()
	if err != nil {
		return nil, err
	}
	if !validKey(key) {
		return nil, ErrKey
	}
	return backend.Open(ctx, area.prefix()+key)
}

// Delete lets go of the bytes at a key of the service's area, once its
// record no longer points to them; bytes let go of already are no error.
// Bytes a service never lets go of are cleared a day after no record
// points to them (Sweep).
func (area Area) Delete(ctx context.Context, key string) error {
	backend, err := current()
	if err != nil {
		return err
	}
	if !validKey(key) {
		return ErrKey
	}
	return backend.Delete(ctx, area.prefix()+key)
}

// Clear lets go of all the bytes of the service's area, for a service that has
// let go of every record that points to any.
func (area Area) Clear(ctx context.Context) error {
	backend, err := current()
	if err != nil {
		return err
	}
	kept, err := backend.List(ctx, area.prefix())
	if err != nil {
		return err
	}
	for _, info := range kept {
		key, ours := strings.CutPrefix(info.Key, area.prefix())
		if !ours || !validKey(key) {
			continue
		}
		if err := backend.Delete(ctx, info.Key); err != nil {
			return err
		}
	}
	return nil
}

// sizedReader reads body as Put writes it: its SHA-256 as it goes, and an
// error the moment it holds more bytes than were said, ends with fewer, or
// ctx ends — so the store writes nothing.
type sizedReader struct {
	ctx   context.Context
	body  io.Reader
	left  int64
	hash  hash.Hash
	wrong bool
}

func (reader *sizedReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	// One byte past the size says the body holds more than it was said to.
	if int64(len(buffer)) > reader.left+1 {
		buffer = buffer[:reader.left+1]
	}
	read, err := reader.body.Read(buffer)
	if int64(read) > reader.left {
		reader.wrong = true
		return 0, ErrSize
	}
	reader.left -= int64(read)
	reader.hash.Write(buffer[:read])
	if errors.Is(err, io.EOF) && reader.left != 0 {
		reader.wrong = true
		return read, ErrSize
	}
	return read, err
}
