package servedfiles

import (
	"bytes"
	"io"
	"net/http"
	"strings"
)

// A player is given a stored file's own bytes and nothing else. Some files are
// no film and no sound but say where to play one from — a list of places, a
// film whose header names another —, and a browser's player goes to all they
// name as soon as the page the file stands on is opened, whatever name and type
// the file is kept under. So what a file is is told by its bytes: a player that
// asks for such a file is given none of it, and its address opens it to save
// alone. Whoever saves one has it as it was sent.

const (
	// startRead is how much of a file is read to tell what it is.
	startRead = 1 << 10
	// listMark begins a list of places to play from.
	listMark = "#EXTM3U"
	// refusesPlay is why nothing plays, for whoever reads the answer.
	refusesPlay = "This file says where else to play from, and only what a file itself holds is played. Download it to save it."
	// notKept has a browser keep none of such a file: a player is given what the
	// browser has kept with nothing asked here.
	notKept = "no-store"
)

// PlaysElsewhere is whether a player given a file would go to other places for
// what to play, told by the file's bytes; content is at its beginning after.
func PlaysElsewhere(content io.ReadSeeker) (bool, error) {
	return namesOthers(content, false)
}

// KeptFromPlayer is whether a browser's player asks for a file that would send
// it elsewhere (PlaysElsewhere), or for words, which no player plays and some
// go on from; it is to be refused (RefusePlay). content is at its beginning
// after, where a player asks.
func KeptFromPlayer(request *http.Request, content io.ReadSeeker) (bool, error) {
	switch askedBy(request) {
	case aPlayer:
		return namesOthers(content, true)
	case maybeAPlayer:
		// Words someone downloads in parts are theirs.
		return namesOthers(content, false)
	}
	return false, nil
}

func namesOthers(content io.ReadSeeker, words bool) (bool, error) {
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	start, err := io.ReadAll(io.LimitReader(content, startRead))
	if err != nil {
		return false, err
	}
	others := isList(start) || words && isWords(start)
	if !others {
		if others, err = filmNamesAnother(content); err != nil {
			return false, err
		}
	}
	_, err = content.Seek(0, io.SeekStart)
	return others, err
}

func isList(start []byte) bool {
	// What may stand before a text's first letter is passed over, though a player may read none after it.
	start = bytes.TrimLeft(bytes.TrimPrefix(start, []byte("\xef\xbb\xbf")), " \t\r\n\v\f\x00")
	return len(start) >= len(listMark) && bytes.EqualFold(start[:len(listMark)], []byte(listMark))
}

// isWords is whether a file begins with nothing but words, as no film and no
// sound does, and every list or page of places to play from.
func isWords(start []byte) bool {
	return len(start) > 0 && !bytes.ContainsFunc(start, func(sign rune) bool {
		return sign < ' ' && !strings.ContainsRune("\t\r\n\v\f\x1b", sign)
	})
}

// asker is who asks for a file, as far as the request shows.
type asker int

const (
	anyone asker = iota
	// aPlayer is a browser's player, as the browser says itself.
	aPlayer
	// maybeAPlayer asks as one does, and may be a program that downloads.
	maybeAPlayer
)

// askedBy tells a browser's player that asks for a file's beginning, without
// which it goes on to nothing. A browser says so itself (Sec-Fetch-Dest), but
// only to a server at a safe address, and not where a page's worker asks in the
// player's stead; a player's first request shows as well by the part it asks
// for: all of the file from its first byte on, or that byte and the next. A
// program with a sign-in or a key of its own, which may ask for the same, is
// none.
func askedBy(request *http.Request) asker {
	part := partAsked(request)
	switch request.Header.Get("Sec-Fetch-Dest") {
	case "audio", "video":
		if fromBeginning(part) {
			return aPlayer
		}
		return anyone
	}
	if (part == "bytes=0-" || part == "bytes=0-1") && request.Header.Get("Authorization") == "" {
		return maybeAPlayer
	}
	return anyone
}

// AsksAsPlayer is whether a browser's player asks, or may be asking.
func AsksAsPlayer(request *http.Request) bool {
	return askedBy(request) != anyone
}

func partAsked(request *http.Request) string {
	return strings.ReplaceAll(strings.ToLower(request.Header.Get("Range")), " ", "")
}

// fromBeginning is whether the part asked for may hold a file's first bytes.
func fromBeginning(part string) bool {
	from, one := strings.CutPrefix(part, "bytes=")
	return !one || from == "" || from[0] < '1' || from[0] > '9' || strings.Contains(from, ",")
}

// RefusePlay answers a player that asks for such a file with none of it, which
// the page's player shows as a file it can't play.
func RefusePlay(response http.ResponseWriter) {
	header := response.Header()
	for _, name := range []string{"Content-Disposition", "Content-Length", "ETag", "Last-Modified"} {
		header.Del(name)
	}
	write(header, "text/plain; charset=utf-8", savedPolicy, "")
	header.Set("Cache-Control", notKept)
	response.WriteHeader(http.StatusUnsupportedMediaType)
	_, _ = io.WriteString(response, refusesPlay+"\n")
}

// Plays is whether a file going out so may open in place in a player.
func (serving Serving) Plays() bool {
	return strings.HasPrefix(serving.Type, "audio/") || strings.HasPrefix(serving.Type, "video/")
}
