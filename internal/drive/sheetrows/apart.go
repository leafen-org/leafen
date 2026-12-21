package sheetrows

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

// A workbook is read in a process of its own (package apart): what reading
// one takes is bounded here, but a part's words are unpacked as the XML
// reader reads them, whole, and a process can be given a memory bound and
// ended, which code in the server can't. Past its memory or its time the
// workbook is ErrTooLarge; one that broke the process, ErrNotWorkbook. Where
// the platform starts no processes, it is read here.

// reading is the work of reading a workbook apart: it is handed a line
// saying what is asked of it, then the workbook; it answers a line saying
// what it found, and, of a row added, the workbook it is then.
var reading = apart.Work{Variable: "LEAFEN_SHEET_ROWS", Version: "1", Memory: 512 << 20, Time: timeMost + 15*time.Second}

func init() {
	reading.Serve(serveReading)
}

type asked struct {
	// Add is the sheet a row is added to, "" for the tabs.
	Add    string            `json:"add,omitempty"`
	Values map[string]string `json:"values,omitempty"`
	Size   int64             `json:"size"`
}

type found struct {
	Tabs []Tab  `json:"tabs,omitempty"`
	Size int64  `json:"size,omitempty"`
	Why  string `json:"why,omitempty"`
}

// mostWorkbook is the largest workbook read, and answerLongest the longest
// answer before a workbook.
const (
	mostWorkbook  = 64 << 20
	answerLongest = 2 * namesMost
)

// Why a workbook is refused, as the reading answers it.
var refusals = map[string]error{"not_workbook": ErrNotWorkbook, "no_sheet": ErrNoSheet, "no_columns": ErrNoColumns, "too_large": ErrTooLarge}

// TabsApart are Tabs, read in a process of its own where one can be started.
func TabsApart(ctx context.Context, data []byte) ([]Tab, error) {
	answer, _, err := readApart(ctx, data, asked{Size: int64(len(data))}, false)
	if errors.Is(err, errHere) {
		return tabsOf(ctx, data)
	}
	return answer.Tabs, err
}

// AppendApart is Append, in a process of its own where one can be started.
func AppendApart(ctx context.Context, data []byte, sheet string, values map[string]string) ([]byte, error) {
	_, written, err := readApart(ctx, data, asked{Add: sheet, Values: values, Size: int64(len(data))}, true)
	if errors.Is(err, errHere) {
		return appendTo(ctx, data, sheet, values)
	}
	return written, err
}

// errHere is a workbook to be read here: no process can be started.
var errHere = errors.New("sheetrows: read here")

func readApart(ctx context.Context, data []byte, what asked, adds bool) (answer found, written []byte, err error) {
	if len(data) > mostWorkbook {
		return found{}, nil, ErrTooLarge
	}
	ran, err := reading.Run(ctx, func(input io.Writer) error {
		head, err := json.Marshal(what)
		if err != nil {
			return err
		}
		// A pipe that breaks is the process ended, which its end tells of.
		if _, err := input.Write(append(head, '\n')); err == nil {
			_, _ = input.Write(data)
		}
		return nil
	}, func(output io.Reader) error {
		buffered := bufio.NewReaderSize(output, 64<<10)
		line, err := readLine(buffered)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(line, &answer); err != nil {
			return fmt.Errorf("sheetrows: the reading answered badly: %w", err)
		}
		if answer.Why != "" || !adds {
			return nil
		}
		if answer.Size < 0 || answer.Size > 2*mostWorkbook {
			return fmt.Errorf("sheetrows: the reading answered a workbook of %d bytes", answer.Size)
		}
		written = make([]byte, answer.Size)
		_, err = io.ReadFull(buffered, written)
		return err
	})
	switch {
	case !ran:
		return found{}, nil, errHere
	case errors.Is(err, apart.ErrBounds):
		return found{}, nil, fmt.Errorf("%w: %w", ErrTooLarge, err)
	case errors.Is(err, apart.ErrStopped):
		return found{}, nil, fmt.Errorf("%w: %w", ErrNotWorkbook, err)
	case err != nil:
		return found{}, nil, err
	case answer.Why == "":
		return answer, written, nil
	case refusals[answer.Why] != nil:
		return found{}, nil, refusals[answer.Why]
	}
	return found{}, nil, errors.New(answer.Why)
}

// serveReading is the reading process: what is asked and the workbook in,
// what was found out.
func serveReading(handed io.Reader, output io.Writer) error {
	input := bufio.NewReader(handed)
	line, err := readLine(input)
	if err != nil {
		return err
	}
	var what asked
	if err := json.Unmarshal(line, &what); err != nil || what.Size < 0 || what.Size > mostWorkbook {
		return errors.New("sheetrows: the workbook given isn't one read")
	}
	data := make([]byte, what.Size)
	if _, err := io.ReadFull(input, data); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeMost)
	defer cancel()
	var answer found
	var written []byte
	if what.Add == "" {
		answer.Tabs, err = tabsOf(ctx, data)
	} else {
		written, err = appendTo(ctx, data, what.Add, what.Values)
		answer.Size = int64(len(written))
	}
	for name, refusal := range refusals {
		if errors.Is(err, refusal) {
			answer.Why = name
		}
	}
	if err != nil && answer.Why == "" {
		answer.Why = err.Error()
	}
	head, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	if _, err := output.Write(append(head, '\n')); err != nil || answer.Why != "" {
		return err
	}
	_, err = io.Copy(output, bytes.NewReader(written))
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
	return nil, errors.New("sheetrows: a line too long")
}
