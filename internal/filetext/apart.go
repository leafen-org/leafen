package filetext

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/apart"
)

// A file's words are read in a process of its own (package apart), which
// reads the file from its input and writes the words to its output
// (apartAnswer): the PDF reader parses objects with no bound of its own, and
// a file can make it loop or ask for more memory than there is. Such a file
// ends as unread; the server, the other files and everything else go on.
// Where the platform starts no processes (a phone), or this one can't be
// started, the file is read in the server, bounded as everywhere by
// budget.go.

const (
	// apartGrace is how long past readTimeLimit the process has to give
	// its words before it is ended.
	apartGrace = 30 * time.Second
	// apartMaxAnswer is the most of an answer read.
	apartMaxAnswer = 16*MaxRunes + 1<<10
)

// reader is the work of reading a file's words apart: what it is handed, a
// line with the file's kind and size and then its bytes, and what it answers
// have been the same since its version 1.
var reader = apart.Work{Variable: "LEAFEN_FILE_TEXT_READER", Version: "1", Memory: 512 << 20, Time: readTimeLimit + apartGrace}

type apartAnswer struct {
	Text            string `json:"text"`
	Cut             bool   `json:"cut"`
	Suggested       bool   `json:"suggested,omitempty"`
	SuggestedUnseen bool   `json:"suggestedUnseen,omitempty"`
	UnreadPages     []int  `json:"unreadPages,omitempty"`
	Error           string `json:"error,omitempty"`
}

func init() {
	reader.Serve(serveApart)
}

// ReadsApart says whether files are read in a process of their own here.
func ReadsApart() bool { return apart.Runs() }

// extractApart reads a file in a process of its own; ran is false where no
// process could be started, for the file to be read here.
func extractApart(ctx context.Context, kind string, source io.ReaderAt, size int64) (read Reading, err error, ran bool) {
	var answer apartAnswer
	ran, err = reader.Run(ctx, func(input io.Writer) error {
		// What can't be given to the reader it reads as a file cut short.
		if _, err := fmt.Fprintf(input, "%s %d\n", kind, size); err == nil {
			_, _ = io.Copy(input, io.NewSectionReader(source, 0, size))
		}
		return nil
	}, func(output io.Reader) error {
		answerBytes, err := io.ReadAll(io.LimitReader(output, apartMaxAnswer))
		if err != nil {
			return err
		}
		if len(answerBytes) >= apartMaxAnswer {
			return errors.New("the file's reader answered too much")
		}
		if len(answerBytes) == 0 {
			return io.ErrUnexpectedEOF
		}
		if err := json.Unmarshal(answerBytes, &answer); err != nil {
			return fmt.Errorf("the file's reader answered badly: %w", err)
		}
		return nil
	})
	switch {
	case !ran:
		return Reading{}, nil, false
	case errors.Is(err, apart.ErrBounds):
		return Reading{}, fmt.Errorf("the file's reading: %w", err), true
	case errors.Is(err, apart.ErrStopped):
		return Reading{}, fmt.Errorf("the file's reader stopped: %w", err), true
	case err != nil:
		return Reading{}, err, true
	case answer.Error != "":
		return Reading{}, errors.New(answer.Error), true
	}
	return Reading{Text: answer.Text, Cut: answer.Cut, Suggested: answer.Suggested, SuggestedUnseen: answer.SuggestedUnseen, UnreadPages: answer.UnreadPages}, nil, true
}

// serveApart is the reading process: a line with the file's kind and size,
// then its bytes in; the answer out.
func serveApart(input io.Reader, output io.Writer) error {
	started := time.Now()
	lines := bufio.NewReader(input)
	head, err := lines.ReadString('\n')
	if err != nil {
		return err
	}
	kind, sizeText, _ := strings.Cut(strings.TrimSpace(head), " ")
	size, err := strconv.ParseInt(sizeText, 10, 64)
	if err != nil || size < 0 || size > MaxSourceBytes {
		return errors.New("the file's size isn't one read")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(lines, data); err != nil {
		return err
	}
	read, err := extractHere(kind, bytes.NewReader(data), size, started.Add(readTimeLimit))
	answer := apartAnswer{Text: read.Text, Cut: read.Cut, Suggested: read.Suggested, SuggestedUnseen: read.SuggestedUnseen, UnreadPages: read.UnreadPages}
	if err != nil {
		answer.Error = err.Error()
	}
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(answer)
}
