package app

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strings"
)

// jsonWords reads the strings of JSON written a part at a time, each with the
// name of its field.
type jsonWords struct {
	found func(field, value string)

	inside, escaped bool
	word            []byte
	// field is the last name of one, and last a string that is a field's name
	// or a value by what follows it, where waits.
	field, last string
	waits       bool
}

// longestJSONWord is how much of a string is read; what is over is longer than
// any name.
const longestJSONWord = 64 << 10

func (words *jsonWords) read(data []byte) {
	for _, letter := range data {
		if words.inside {
			switch {
			case words.escaped:
				words.escaped = false
			case letter == '\\':
				words.escaped = true
			case letter == '"':
				words.inside, words.last, words.waits = false, jsonWordOf(words.word), true
				words.word = words.word[:0]
				continue
			}
			if len(words.word) < longestJSONWord {
				words.word = append(words.word, letter)
			}
			continue
		}
		switch letter {
		case ' ', '\t', '\r', '\n':
			continue
		case ':':
			if words.waits {
				words.field, words.waits = words.last, false
			}
			continue
		}
		words.settle()
		words.inside = letter == '"'
	}
	// One at the end of a part goes out with it, though what follows says it
	// was a field's name.
	if words.waits {
		words.found(words.field, words.last)
	}
}

func (words *jsonWords) settle() {
	if words.waits {
		words.waits = false
		words.found(words.field, words.last)
	}
}

func jsonWordOf(written []byte) string {
	word := ""
	if json.Unmarshal(append(append([]byte{'"'}, written...), '"'), &word) != nil {
		return string(written)
	}
	return word
}

// wordsRead is an answer read as it is written, each part of it before it is
// sent: an agent's next request may come as soon as it has it.
type wordsRead struct {
	http.ResponseWriter
	// opens is told an answer begins that is no refusal; found has a string of
	// its JSON, and part that all of a part's were.
	opens, part func()
	words       jsonWords

	started, refused, isJSON bool
}

func (answer *wordsRead) Unwrap() http.ResponseWriter { return answer.ResponseWriter }

func (answer *wordsRead) Flush() {
	// dropped error: one that can't be flushed is sent as it ends
	_ = http.NewResponseController(answer.ResponseWriter).Flush()
}

func (answer *wordsRead) WriteHeader(status int) {
	if status >= http.StatusOK {
		answer.start(status, nil)
	}
	answer.ResponseWriter.WriteHeader(status)
}

func (answer *wordsRead) Write(data []byte) (int, error) {
	answer.start(http.StatusOK, data)
	if answer.isJSON && !answer.refused {
		answer.words.read(data)
		answer.part()
	}
	return answer.ResponseWriter.Write(data)
}

func (answer *wordsRead) start(status int, data []byte) {
	if answer.started {
		return
	}
	answer.started, answer.refused = true, status >= http.StatusBadRequest
	media, _, _ := strings.Cut(cmp.Or(answer.Header().Get("Content-Type"), http.DetectContentType(data)), ";")
	// A batch's answer is each request's, one after another.
	answer.isJSON = strings.HasSuffix(media, "json") || strings.HasPrefix(media, "multipart/") || media == "text/event-stream"
	if !answer.refused {
		answer.opens()
	}
}
