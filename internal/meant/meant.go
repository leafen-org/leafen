// Package meant is what a person is asked before something is done in their
// name, line by line, by what each line means: the name of its words and what
// stands in them. The server says a line in Korean or in English, as an
// agent reads it and as a screen too old to know the line shows it; a screen
// that knows its name says it in the language its person reads
// (shared-web/src/askedWords.ts). Both read the one catalog, shared-web's
// asked.json: scripts/generate-asked-words.mjs makes of it a function a line,
// which takes what stands in its words, so a question can't be asked in words
// the screens don't have, nor leave out what they show.
//
// Names are others' to choose — a file's, a person's, an app's — and stand in
// a line as Name makes them: on one line, cut to a name's length, without
// letters that aren't seen or turn the line's way.
package meant

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Line is a line of a question.
type Line struct {
	// Means names the line's words, and Of is what stands in them.
	Means string           `json:"means"`
	Of    map[string]Value `json:"of,omitempty"`
	// text is a line in words no screen has, as Plain makes it.
	text string
}

// Value is what stands at one place of a line's words: one of these.
type Value struct {
	Name string `json:"name,omitempty"`
	// User is someone of the messenger by their ID there, whom its screen
	// names as it names them in a message.
	User  string  `json:"user,omitempty"`
	Count *int    `json:"count,omitempty"`
	At    string  `json:"at,omitempty"`
	Words *Line   `json:"words,omitempty"`
	List  []Value `json:"list,omitempty"`
}

// words are a line's words in Korean and in English, and in English for one
// where the line counts.
type words struct{ ko, en, one string }

const (
	nameMost = 120
	// listMost is how many of a list are named, the rest counted.
	listMost = 20
)

// Plain is a line in the server's own words, which no screen has in another
// language: what only an agent's person is asked, in their conversation.
func Plain(text string) Line { return Line{text: text} }

// PlainWords is such words at a place of another line.
func PlainWords(text string) Value { return Said(Plain(text)) }

// Said is a line's words at a place of another.
func Said(line Line) Value { return Value{Words: &line} }

// Name is a name, or anything else someone wrote, as a question says it.
func Name(text string) Value { return Text(text, nameMost) }

// User is someone of the messenger, by their ID there.
func User(id string) Value { return Value{User: id} }

// Text is Name for what is longer than a name, a message say.
func Text(text string, most int) Value {
	if text = OneLine(text, most); text == "" {
		return Said(Nameless)
	}
	return Value{Name: text}
}

// Names is a list of names.
func Names(names []string) Value {
	values := make([]Value, 0, len(names))
	for _, name := range names {
		values = append(values, Name(name))
	}
	return List(values)
}

// List is several values told one after another, those past the first few
// counted.
func List(values []Value) Value {
	if len(values) == 1 {
		return values[0]
	}
	if len(values) > listMost {
		return Said(AndMore(len(values)-listMost, List(values[:listMost])))
	}
	return Value{List: slices.Clone(values)}
}

// Count is a number that stands in a line for itself.
func Count(count int) Value { return Value{Count: &count} }

// At is a moment, which a screen says by its own clock.
func At(moment time.Time) Value { return Value{At: moment.UTC().Format(time.RFC3339)} }

// The lines made of others, in the punctuation of the language they are read
// in, rather than in words of their own.
const (
	on     = "on"
	within = "within"
	field  = "field"
	change = "change"
	noted  = "noted"
	is     = "is"
	turns  = "turns"
	only   = "only"
)

// shapes are those lines as Korean and English write them.
var shapes = map[string]string{on: "{does} · {what}", within: "{place} › {name}", field: "{field}: {value}",
	change: "{field}: {before} → {after}", noted: "{what} ({note})", is: "{who} — {role}", turns: "{who} — {before} → {after}", only: "{what}"}

// On is what is done, and to what.
func On(does Line, what Value) Line {
	return Line{Means: on, Of: map[string]Value{"does": Said(does), "what": what}}
}

// Quoted is a name in quotation marks.
func Quoted(name Value) Value { return Said(InQuotes(name)) }

// Within is a thing by the place it is in.
func Within(place, name Value) Value {
	return Said(Line{Means: within, Of: map[string]Value{"place": place, "name": name}})
}

// Field is what something is called and what it is.
func Field(called Line, value Value) Line {
	return Line{Means: field, Of: map[string]Value{"field": Said(called), "value": value}}
}

// Change is Field with what it was before.
func Change(called Line, before, after Value) Line {
	return Line{Means: change, Of: map[string]Value{"field": Said(called), "before": before, "after": after}}
}

// Noted is words with a note on them.
func Noted(what, note Value) Value {
	return Said(Line{Means: noted, Of: map[string]Value{"what": what, "note": note}})
}

// Is is someone, and what they are there.
func Is(who, role Value) Line {
	return Line{Means: is, Of: map[string]Value{"who": who, "role": role}}
}

// Turns is Is with what they were before.
func Turns(who, before, after Value) Line {
	return Line{Means: turns, Of: map[string]Value{"who": who, "before": before, "after": after}}
}

// Only is a line of one thing alone.
func Only(what Value) Line { return Line{Means: only, Of: map[string]Value{"what": what}} }

// Known says whether a screen can say the line: all of it has a meaning.
func (line Line) Known() bool {
	if line.Means == "" {
		return false
	}
	for _, value := range line.Of {
		if !value.known() {
			return false
		}
	}
	return true
}

func (value Value) known() bool {
	switch {
	case value.Words != nil:
		return value.Words.Known()
	case len(value.List) > 0:
		return !slices.ContainsFunc(value.List, func(each Value) bool { return !each.known() })
	}
	return value.Name != "" || value.User != "" || value.Count != nil || value.At != ""
}

// template is the line's words in a language, its places not filled in yet.
func (line Line) template(language string) string {
	template, shaped := shapes[line.Means]
	if !shaped {
		said := catalog[line.Means]
		template = said.en
		if count := line.Of["count"].Count; count != nil && *count == 1 && said.one != "" {
			template = said.one
		}
		if korean(language) {
			template = said.ko
		}
	}
	return template
}

// Piece is a stretch of a line: its words, or what stands at a place of it.
type Piece struct {
	Words, Place string
	Value        Value
}

// Pieces are a line as the server says it, cut where a value stands in it,
// for a card that sets those apart.
func (line Line) Pieces(language string) []Piece {
	pieces, rest := []Piece{}, line.template(language)
	for rest != "" {
		words, after, found := strings.Cut(rest, "{")
		if words != "" {
			pieces = append(pieces, Piece{Words: words})
		}
		if !found {
			break
		}
		place, next, _ := strings.Cut(after, "}")
		pieces, rest = append(pieces, Piece{Place: place, Value: line.Of[place]}), next
	}
	return pieces
}

// In is the line as the server says it: in Korean for "ko", in English for
// any other language.
func (line Line) In(language string) string {
	if line.Means == "" {
		return line.text
	}
	template := line.template(language)
	pairs := make([]string, 0, 2*len(line.Of))
	for place, value := range line.Of {
		pairs = append(pairs, "{"+place+"}", value.In(language))
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

// In is the value as it stands in the server's line.
func (value Value) In(language string) string {
	switch {
	case value.Words != nil:
		return value.Words.In(language)
	case value.Count != nil:
		return fmt.Sprint(*value.Count)
	case value.At != "":
		if at, err := time.Parse(time.RFC3339, value.At); err == nil {
			return at.UTC().Format("2006-01-02 15:04") + " UTC"
		}
	case value.User != "":
		return "<@" + value.User + ">"
	case len(value.List) > 0:
		said := make([]string, 0, len(value.List))
		for _, each := range value.List {
			said = append(said, each.In(language))
		}
		return strings.Join(said, ", ")
	}
	return value.Name
}

func korean(language string) bool { return strings.HasPrefix(language, "ko") }

// Question is a question's lines by their meaning, beside its sentences
// (account.AppQuestion): Details has one for each of the sentences' lines,
// null where a line has no meaning a screen knows, whose sentence it shows.
type Question struct {
	Does    *Line   `json:"does,omitempty"`
	Details []*Line `json:"details,omitempty"`
	Effect  []*Line `json:"effect,omitempty"`
}

// Asked is a question's lines by their meaning, nil where none has one.
func Asked(does Line, details, effect []Line) *Question {
	asked, any := &Question{}, false
	known := func(line Line) *Line {
		if !line.Known() {
			return nil
		}
		any = true
		return &line
	}
	asked.Does = known(does)
	for _, line := range details {
		asked.Details = append(asked.Details, known(line))
	}
	for _, line := range effect {
		asked.Effect = append(asked.Effect, known(line))
	}
	if !any {
		return nil
	}
	return asked
}

// OneLine is text on one line, no longer than most: with a space for each
// run of what isn't seen — blanks, controls, marks that turn a line's way,
// letters drawn as nothing — but for the joiners letters and emoji are
// written with.
func OneLine(text string, most int) string {
	runes := []rune(strings.Join(strings.FieldsFunc(text, unseen), " "))
	// A joiner beside nothing it joins is one more thing not seen.
	runes = []rune(strings.Trim(string(runes), "\u200c\u200d "))
	if len(runes) > most {
		return strings.TrimRight(string(runes[:most]), "\u200c\u200d ") + "…"
	}
	return string(runes)
}

func unseen(one rune) bool {
	switch one {
	case '\u200c', '\u200d':
		return false
	case '\u034f', '\u115f', '\u1160', '\u17b4', '\u17b5', '\u2800', '\u3164', '\uffa0':
		return true
	}
	return unicode.IsSpace(one) || unicode.IsControl(one) || unicode.In(one, unicode.Cf)
}
