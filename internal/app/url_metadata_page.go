package app

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	// urlMetadataFirstPartBytes is as far as a page is read that has named
	// itself by then: a card comes from a page's head, which is there on nearly
	// every site, and so does the first paragraph that describes a page with no
	// description of its own.
	urlMetadataFirstPartBytes = 512 << 10
	// urlMetadataPastTitleBytes is how much is still read of a page once it
	// names itself past its first part: the tags of its card stand together.
	urlMetadataPastTitleBytes = 64 << 10
	// urlMetadataPastFirstPartFor is how long after its request a page may
	// still be read past its first part: what follows a page (its site's icon
	// asked for) is left the rest of the request's time.
	urlMetadataPastFirstPartFor = 5 * time.Second
)

// urlMetadataPage hands a page to its parser as it comes, no further than its
// card needs. Some sites put half a megabyte and more of script before a page's
// title (a video's page has its title 0.8 MB in, a shared album 1.1 MB): a page
// that hasn't named itself in its first part is read on, up to
// urlMetadataMaxDecodedBodyBytes, until it has.
type urlMetadataPage struct {
	source io.Reader
	// goesOn says, as the first part ends with no title in it, whether the page
	// is read past it. None, it never is.
	goesOn func() bool
	// goingOn is told once it is.
	goingOn func()

	first   bytes.Buffer // The page's first part, as far as it has come.
	read    int
	titleAt int // How far the page was read as it named itself, 0 before.
	past    bool
	failed  error
}

func (page *urlMetadataPage) Read(into []byte) (int, error) {
	left := page.reach() - page.read
	if left <= 0 {
		return 0, io.EOF
	}
	if len(into) > left {
		into = into[:left]
	}
	count, err := page.source.Read(into)
	if room := urlMetadataFirstPartBytes - page.first.Len(); room > 0 {
		page.first.Write(into[:min(count, room)])
	}
	page.read += count
	if err != nil && !errors.Is(err, io.EOF) {
		// Its first part is what every page is read for. One that stops coming
		// past it, or takes too long, has the card it has till then.
		if page.past {
			return count, io.EOF
		}
		page.failed = err
	}
	return count, err
}

// reach is how far the page is read, by what it has said so far.
func (page *urlMetadataPage) reach() int {
	if page.read < urlMetadataFirstPartBytes {
		return urlMetadataFirstPartBytes
	}
	if !page.past {
		if page.titleAt > 0 || page.goesOn == nil || !page.goesOn() {
			page.goesOn = nil
			return urlMetadataFirstPartBytes
		}
		page.past = true
		page.goingOn()
	}
	if page.titleAt > 0 {
		return min(page.titleAt+urlMetadataPastTitleBytes, urlMetadataMaxDecodedBodyBytes)
	}
	return urlMetadataMaxDecodedBodyBytes
}

// named is told by the parser that the page has said its title.
func (page *urlMetadataPage) named() {
	if page.titleAt == 0 {
		page.titleAt = page.read
	}
}

// urlMetadataHeadSays reports whether a page's head, now at its end, has all
// its card is made of, in the tags a card takes first: nothing after it is read
// then.
func urlMetadataHeadSays(values map[string]string, icons []urlMetadataIconLink) bool {
	for _, name := range []string{"og:title", "og:description", "og:image"} {
		if strings.TrimSpace(values[name]) == "" {
			return false
		}
	}
	return len(icons) > 0
}
