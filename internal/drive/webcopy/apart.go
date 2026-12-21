package webcopy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"leafen.org/leafen/internal/apart"
)

// A copy is made in a process of its own (package apart). A file can make
// the code that copies it recurse past any stack, hold more memory than the
// server has to give, or work far past its time between two reads, and none
// of that could be ended in the server, whose every reader and editor it
// would take down with it. Made apart, such a copy fails alone, as too
// large where it went past its memory or its time, as one that can't be made
// where it broke the process. Where the platform starts no processes, the
// copy is made here, by this package's own limits.

const (
	// copyMemory is the most a copy's making may hold: the file and the
	// copy, a part put together and a picture's pixels read, with room.
	copyMemory = 768 << 20
	// copyGrace is how long past timeMost the making has to answer.
	copyGrace = 15 * time.Second
	// answerLongest is the longest line handed or answered before the
	// bytes that follow it.
	answerLongest = 1 << 16
)

// copier is the work of making a copy apart: it is handed a line saying the
// file's size and what its copy is to hold, then the file; it answers a
// line saying the copy's size and what there is to say of it, or why there
// is none, then the copy.
var copier = apart.Work{Variable: "LEAFEN_PUBLISHED_COPY", Version: "1", Memory: copyMemory, Time: timeMost + copyGrace}

func init() {
	copier.Serve(serveCopy)
}

type handed struct {
	Size   int64    `json:"size"`
	Sheets []string `json:"sheets,omitempty"`
}

type answered struct {
	Size int64 `json:"size"`
	Made Made  `json:"made"`
	// Why is why there is no copy: a refusal's name, or a failure's words.
	Why string `json:"why,omitempty"`
}

// Why a copy is refused, as the making answers it.
var refusals = map[string]error{"large": ErrTooLarge, "nothing": ErrNothing, "unsupported": ErrUnsupported}

// Copy makes the copy of the file source reads, of size bytes, as Make does,
// in a process of its own where one can be started, and gives keep its
// bytes and how many there are. A copy that failed is ErrTooLarge,
// ErrNothing or ErrUnsupported as Make's is, or the failure of keep or of
// reading source.
func Copy(ctx context.Context, source io.Reader, size int64, asked Asked, keep func(copied io.Reader, size int64) error) (Made, error) {
	if size > SourceMost {
		return Made{}, ErrTooLarge
	}
	var said answered
	read := &sourceReader{from: source}
	ran, err := copier.Run(ctx, func(input io.Writer) error {
		head, err := json.Marshal(handed{Size: size, Sheets: asked.Sheets})
		if err != nil {
			return err
		}
		// A pipe that breaks is the process ended, which its end tells of;
		// a file that ends short is copied as what there is of it.
		if _, err := input.Write(append(head, '\n')); err == nil {
			_, _ = io.CopyN(input, read, size)
		}
		return read.err
	}, func(output io.Reader) error {
		buffered := bufio.NewReaderSize(output, 64<<10)
		line, err := readLine(buffered)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(line, &said); err != nil {
			return fmt.Errorf("webcopy: the copying answered badly: %w", err)
		}
		if said.Why != "" {
			return nil
		}
		if said.Size < 0 || said.Size > copyMost {
			return fmt.Errorf("webcopy: the copying answered a copy of %d bytes", said.Size)
		}
		return keep(io.LimitReader(buffered, said.Size), said.Size)
	})
	switch {
	case !ran:
		return makeHere(ctx, source, size, asked, keep)
	case errors.Is(err, apart.ErrBounds):
		return Made{}, fmt.Errorf("%w: %w", ErrTooLarge, err)
	case errors.Is(err, apart.ErrStopped):
		return Made{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	case err != nil:
		return Made{}, err
	case said.Why == "":
		return said.Made, nil
	case refusals[said.Why] != nil:
		return Made{}, refusals[said.Why]
	}
	return Made{}, errors.New(said.Why)
}

// makeHere makes the copy in this process.
func makeHere(ctx context.Context, source io.Reader, size int64, asked Asked, keep func(io.Reader, int64) error) (Made, error) {
	content, err := io.ReadAll(io.LimitReader(source, size))
	if err != nil {
		return Made{}, err
	}
	written := bytes.Buffer{}
	said, err := Make(ctx, bytes.NewReader(content), int64(len(content)), asked, &written)
	if err != nil {
		return Made{}, err
	}
	return said, keep(bytes.NewReader(written.Bytes()), int64(written.Len()))
}

// serveCopy is the making process: what it is handed in, the copy out.
func serveCopy(from io.Reader, output io.Writer) error {
	input := bufio.NewReader(from)
	line, err := readLine(input)
	if err != nil {
		return err
	}
	var asked handed
	if err := json.Unmarshal(line, &asked); err != nil || asked.Size < 0 || asked.Size > SourceMost {
		return errors.New("webcopy: the file given isn't one copied")
	}
	content := make([]byte, asked.Size)
	if _, err := io.ReadFull(input, content); err != nil {
		return err
	}
	written := bytes.Buffer{}
	said := answered{}
	said.Made, err = Make(context.Background(), bytes.NewReader(content), asked.Size, Asked{Sheets: asked.Sheets}, &written)
	for name, refusal := range refusals {
		if errors.Is(err, refusal) {
			said.Why = name
		}
	}
	if err != nil && said.Why == "" {
		said.Why = err.Error()
	}
	if err == nil {
		said.Size = int64(written.Len())
	}
	head, err := json.Marshal(said)
	if err != nil {
		return err
	}
	if _, err := output.Write(append(head, '\n')); err != nil || said.Why != "" {
		return err
	}
	_, err = output.Write(written.Bytes())
	return err
}

// readLine reads a line of what was handed or answered, no longer than
// answerLongest.
func readLine(from *bufio.Reader) ([]byte, error) {
	line := []byte{}
	for len(line) < answerLongest {
		one, err := from.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if one == '\n' {
			return line, nil
		}
		line = append(line, one)
	}
	return nil, errors.New("webcopy: a line too long")
}

// sourceReader reads the file, keeping its failure apart from the pipe's.
type sourceReader struct {
	from io.Reader
	err  error
}

func (source *sourceReader) Read(into []byte) (int, error) {
	count, err := source.from.Read(into)
	if err != nil && !errors.Is(err, io.EOF) {
		source.err = err
	}
	return count, err
}
