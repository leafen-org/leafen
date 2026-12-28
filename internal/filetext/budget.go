package filetext

import (
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// What reading one file may cost, whatever the file says of itself: the
// readers take in at most maxDecodedBytes in all — the parts a zip names
// unpacked, a compound file's streams, a PDF's page tree and pages — and
// stop at readTimeLimit; one part is read up to maxPartBytes. A file that
// reaches a bound keeps the words read by then, as a file read in part, so
// a crafted file costs about what a large real one does and no more.
const (
	maxDecodedBytes = MaxDecodedBytes
	// MaxDecodedBytes is that bound, which the drive's other readers of a
	// file someone sent keep to as well (sheetrows).
	MaxDecodedBytes = 4 * MaxSourceBytes
	readTimeLimit   = 60 * time.Second
	// maxLineBytes is the most of a line kept before it is taken as a line
	// of its own, so a line that never ends is read in pieces.
	maxLineBytes = 1 << 16
	// unreadPagesMost is how many of a PDF's pages not read whole are named.
	unreadPagesMost = 1000
)

// textCollector gathers text lines up to the limit, notes words it had no
// room for, and keeps the file's budget.
type textCollector struct {
	builder strings.Builder
	runes   int
	cut     bool
	// most is how many characters are kept where that is fewer than
	// MaxRunes, as of what a ZIP holds.
	most int
	// decoded counts what the readers took in; deadline is when reading
	// gives up; over says the budget ran out.
	decoded  int64
	deadline time.Time
	checks   int
	over     bool
	// suggested says that the file holds suggested edits (suggestedEdits);
	// seeking, that the file is looked at for them to its end, past the words
	// kept, until one is seen; partStopped, that a part was read only up to
	// its limit, so what follows in it wasn't looked at.
	suggested, seeking, partStopped bool
	// unreadPages are the PDF's pages not read whole (Reading.UnreadPages).
	unreadPages []int
	// err is the first failure a reader met.
	err error
}

func (collector *textCollector) add(text string) {
	// With the words all kept, a file looked at for suggested edits to its end only notes there were more.
	if collector.full() {
		collector.cut = collector.cut || strings.TrimSpace(text) != ""
		return
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if collector.full() {
			collector.cut = true
			continue
		}
		if collector.builder.Len() > 0 {
			collector.builder.WriteByte('\n')
			collector.runes++
		}
		if room := collector.limit() - collector.runes; utf8.RuneCountInString(line) > room {
			line = string([]rune(line)[:room])
			collector.cut = true
		}
		collector.builder.WriteString(line)
		collector.runes += utf8.RuneCountInString(line)
	}
}

// unreadPage notes a page of a PDF that wasn't read whole.
func (collector *textCollector) unreadPage(number int) {
	if len(collector.unreadPages) < unreadPagesMost {
		collector.unreadPages = append(collector.unreadPages, number)
	}
}

func (collector *textCollector) full() bool { return collector.runes >= collector.limit() }

func (collector *textCollector) limit() int {
	if collector.most > 0 {
		return collector.most
	}
	return MaxRunes
}

func (collector *textCollector) String() string { return collector.builder.String() }

// spend counts bytes a reader took in.
func (collector *textCollector) spend(bytes int) { collector.decoded += int64(bytes) }

// done says reading should end: the words are all the collector keeps —
// unless the file is still looked at for suggested edits —, or the file's
// budget ran out, which marks it as read in part.
func (collector *textCollector) done() bool {
	if collector.full() && !(collector.seeking && !collector.suggested) || collector.over {
		return true
	}
	collector.checks++
	if collector.decoded >= maxDecodedBytes ||
		collector.checks%64 == 0 && !collector.deadline.IsZero() && time.Now().After(collector.deadline) {
		collector.over, collector.cut = true, true
	}
	return collector.over
}

// fail keeps the first failure a reader met.
func (collector *textCollector) fail(err error) {
	if err != nil && collector.err == nil {
		collector.err = err
	}
}

// result is what Extract gives: the words and whether they are only some of
// the file's. A failure after some words were read — a part broken or cut
// short, a page the reader trips on — keeps them, as a file read in part;
// only a file of which nothing was read is the failure.
func (collector *textCollector) result() (string, bool, error) {
	text := collector.String()
	if collector.err != nil && text == "" {
		return "", false, collector.err
	}
	return text, collector.cut || collector.full() || collector.err != nil, nil
}

// partReader reads one part of a file — a zip's XML part, an HWP section, a
// PDF page's content — up to maxPartBytes of it and no further than the
// file's budget; stopped says it ended there, short of the part's end.
type partReader struct {
	reader    io.Reader
	left      int64
	collected *textCollector
	stopped   bool
	probed    bool
}

func (collector *textCollector) part(reader io.Reader) *partReader {
	return &partReader{reader: reader, left: maxPartBytes, collected: collector}
}

func (part *partReader) Read(buffer []byte) (int, error) {
	if part.stopped {
		return 0, io.EOF
	}
	if part.left <= 0 {
		// One byte more says whether the part went on past its limit.
		if !part.probed {
			part.probed = true
			var probe [1]byte
			if read, _ := io.ReadFull(part.reader, probe[:]); read > 0 {
				part.stopped, part.collected.cut, part.collected.partStopped = true, true, true
			}
		}
		return 0, io.EOF
	}
	if part.collected.done() {
		part.stopped = true
		return 0, io.EOF
	}
	if int64(len(buffer)) > part.left {
		buffer = buffer[:part.left]
	}
	read, err := part.reader.Read(buffer)
	part.left -= int64(read)
	part.collected.spend(read)
	return read, err
}
