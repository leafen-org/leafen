package filetext

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/childstart"
)

// A file's words are read in a process of its own: this same program,
// started again with apartVariable set, which reads the file from its input
// and writes the words to its output (apartAnswer) before anything else in
// it starts. A process can be given a memory bound and ended when its time
// is up, which code in the server can't: the PDF reader parses objects with
// no bound of its own, and a file can make it loop or ask for more memory
// than there is. Such a file ends as unread; the server, the other files
// and everything else go on. Where the platform starts no processes (a
// phone), or this one can't be started, the file is read in the server,
// bounded as everywhere by budget.go.

const (
	apartVariable = "LEAFEN_FILE_TEXT_READER"
	apartVersion  = "1"
	// apartMemory is the most memory the process may take; past it, it ends.
	apartMemory = 512 << 20
	// apartGrace is how long past readTimeLimit the process has to give
	// its words before it is ended.
	apartGrace = 30 * time.Second
	// apartMaxAnswer is the most of an answer read.
	apartMaxAnswer = 16*MaxRunes + 1<<10
)

type apartAnswer struct {
	Text  string `json:"text"`
	Cut   bool   `json:"cut"`
	Error string `json:"error,omitempty"`
}

func init() {
	if os.Getenv(apartVariable) == apartVersion {
		os.Exit(serveApart(os.Stdin, os.Stdout))
	}
}

// ReadsApart says whether files are read in a process of their own here.
func ReadsApart() bool {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return false
	}
	_, err := os.Executable()
	return err == nil
}

// extractApart reads a file in a process of its own; ran is false where no
// process could be started, for the file to be read here.
func extractApart(ctx context.Context, kind string, source io.ReaderAt, size int64) (text string, cut bool, err error, ran bool) {
	if !ReadsApart() {
		return "", false, nil, false
	}
	executable, err := os.Executable()
	if err != nil {
		return "", false, nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeLimit+apartGrace)
	defer cancel()
	command := exec.Command(executable)
	command.Env = []string{apartVariable + "=" + apartVersion}
	command.Stderr = io.Discard
	readerWithoutWindow(command)
	input, output, err := childstart.Start(command)
	if err != nil {
		return "", false, nil, false
	}
	defer output.Close()
	// Its time up, or the read given up, the process ends, and with it its output.
	defer context.AfterFunc(ctx, func() { _ = command.Process.Kill() })()
	// A defect in handing the file over ends the reading process, and the
	// read fails with it, as a reader that broke does.
	var fed atomic.Value
	go func() {
		defer input.Close()
		defer func() {
			if recovered := recover(); recovered != nil {
				fed.Store(fmt.Errorf("the file couldn't be handed to its reader: %v", recovered))
				_ = command.Process.Kill()
			}
		}()
		if _, err := fmt.Fprintf(input, "%s %d\n", kind, size); err != nil {
			return
		}
		_, _ = io.Copy(input, io.NewSectionReader(source, 0, size))
	}()
	answerBytes, readErr := io.ReadAll(io.LimitReader(output, apartMaxAnswer))
	if len(answerBytes) >= apartMaxAnswer {
		_ = command.Process.Kill()
		readErr = errors.New("the file's reader answered too much")
	}
	waitErr := command.Wait()
	if broke, _ := fed.Load().(error); broke != nil {
		return "", false, broke, true
	}
	switch {
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "", false, errors.New("the file's reading ran past its time"), true
	case ctx.Err() != nil:
		return "", false, ctx.Err(), true
	case waitErr != nil:
		return "", false, fmt.Errorf("the file's reader stopped: %w", waitErr), true
	case readErr != nil:
		return "", false, readErr, true
	}
	var answer apartAnswer
	if err := json.Unmarshal(answerBytes, &answer); err != nil {
		return "", false, fmt.Errorf("the file's reader answered badly: %w", err), true
	}
	if answer.Error != "" {
		return "", false, errors.New(answer.Error), true
	}
	return answer.Text, answer.Cut, nil, true
}

// serveApart is the reading process: a line with the file's kind and size,
// then its bytes in; the answer out. It ends itself past apartMemory.
func serveApart(input io.Reader, output io.Writer) int {
	started := time.Now()
	runtime.GOMAXPROCS(2)
	debug.SetMemoryLimit(apartMemory / 2)
	debug.SetMaxStack(64 << 20)
	// Where the system ends processes when memory runs out, this one goes
	// first (Linux; elsewhere the file isn't there).
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
	go watchApartMemory()
	reader := bufio.NewReader(input)
	head, err := reader.ReadString('\n')
	if err != nil {
		return 2
	}
	kind, sizeText, _ := strings.Cut(strings.TrimSpace(head), " ")
	size, err := strconv.ParseInt(sizeText, 10, 64)
	if err != nil || size < 0 || size > MaxSourceBytes {
		return 2
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		return 2
	}
	text, cut, err := extractHere(kind, bytes.NewReader(data), size, started.Add(readTimeLimit))
	answer := apartAnswer{Text: text, Cut: cut}
	if err != nil {
		answer.Error = err.Error()
	}
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(answer); err != nil {
		return 2
	}
	return 0
}

// watchApartMemory ends the reading process once the memory it holds passes
// apartMemory.
func watchApartMemory() {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	for range time.Tick(10 * time.Millisecond) {
		metrics.Read(samples)
		if samples[0].Value.Kind() != metrics.KindUint64 || samples[1].Value.Kind() != metrics.KindUint64 {
			return
		}
		if samples[0].Value.Uint64()-samples[1].Value.Uint64() > apartMemory {
			os.Exit(3)
		}
	}
}
