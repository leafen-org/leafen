// codeColorReader and codeRun below are a Go port of the tokenizer of
// Prism 1.30.0 (https://github.com/PrismJS/prism, components/prism-core.js),
// under its MIT License:
//
// Copyright (c) 2012 Lea Verou
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.
//
// The third-party notices list it too (web/notices/THIRD-PARTY-NOTICES.txt).

package app

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"
)

// The colors an exported file holds its code in, as the editor draws them:
// the grammars the editor reads each language by and the light theme's rules,
// taken from the editor's own (code_colors.generated.json, made by
// scripts/generate-code-colors.mjs). A language's grammar is its tokens in
// the order they are looked for, each with its patterns, JavaScript regular
// expressions a formula's reader reads (database_formula_patterns.go).

//go:embed code_colors.generated.json
var codeColorsJSON []byte

type codeColors struct {
	// Languages is the grammar each language's code is read by, named by a
	// language that has it.
	Languages map[string]string `json:"languages"`
	// License is Prism's, whose grammars and colors these are.
	License string `json:"license"`
	// CSS is the light theme's rules for an exported document.
	CSS string `json:"css"`
	// Colored are the names of tokens the rules tell apart.
	Colored []string `json:"colored"`
	// Grammars are the grammars, each a list of the ones it is made of with
	// its own first.
	Grammars map[string]json.RawMessage `json:"grammars"`
}

var readCodeColors = sync.OnceValue(func() codeColors {
	var colors codeColors
	if err := json.Unmarshal(codeColorsJSON, &colors); err != nil {
		panic("code colors: " + err.Error())
	}
	return colors
})

type codeGrammar []codeGrammarToken

type codeGrammarToken struct {
	name     string
	patterns []*codeGrammarPattern
}

// codeGrammarPattern is one way a token is written: its expression, whether
// its first group only stands before the token (lookbehind), whether it may
// take in what an earlier token's end cut short (greedy), its other names,
// and which of the grammar's parts reads what is inside it.
type codeGrammarPattern struct {
	Source     string   `json:"p"`
	Flags      string   `json:"f"`
	Lookbehind bool     `json:"l"`
	Greedy     bool     `json:"g"`
	Alias      []string `json:"a"`
	Inside     *int     `json:"i"`

	expression *regexp2.Regexp
}

func (token *codeGrammarToken) UnmarshalJSON(raw []byte) error {
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return err
	}
	if len(parts) == 0 {
		return errors.New("a grammar's token has no name")
	}
	if err := json.Unmarshal(parts[0], &token.name); err != nil {
		return err
	}
	for _, part := range parts[1:] {
		pattern := &codeGrammarPattern{}
		if err := json.Unmarshal(part, pattern); err != nil {
			return err
		}
		token.patterns = append(token.patterns, pattern)
	}
	return nil
}

// compile reads the pattern's expression, its flags written as a group
// around it.
func (pattern *codeGrammarPattern) compile() error {
	written := pattern.Source
	if pattern.Flags != "" {
		written = "(?" + pattern.Flags + ":" + written + ")"
	}
	source, err := databaseFormulaPatternSource(written)
	if err != nil {
		return err
	}
	pattern.expression, err = regexp2.Compile(source, regexp2.ECMAScript)
	if err == nil {
		pattern.expression.MatchTimeout = codeColorMatchTimeout
	}
	return err
}

// codeColorMatchTimeout is how long one search may take: a search that goes
// on past it leaves its block uncolored.
const codeColorMatchTimeout = 250 * time.Millisecond

var readCodeGrammars = struct {
	sync.Mutex
	grammars map[string][]codeGrammar
}{grammars: map[string][]codeGrammar{}}

// codeGrammars are the parts of a language's grammar, nil for a language
// without one.
func codeGrammars(language string) ([]codeGrammar, error) {
	colors := readCodeColors()
	name, known := colors.Languages[language]
	if !known {
		return nil, nil
	}
	readCodeGrammars.Lock()
	defer readCodeGrammars.Unlock()
	if grammars, read := readCodeGrammars.grammars[name]; read {
		return grammars, nil
	}
	var grammars []codeGrammar
	if err := json.Unmarshal(colors.Grammars[name], &grammars); err != nil {
		return nil, err
	}
	for _, grammar := range grammars {
		for _, token := range grammar {
			for _, pattern := range token.patterns {
				if err := pattern.compile(); err != nil {
					return nil, err
				}
			}
		}
	}
	readCodeGrammars.grammars[name] = grammars
	return grammars, nil
}

// codePiece is a piece of a code being read, in the order the code has them:
// a token once pattern is set, else words still to look through.
type codePiece struct {
	from, to   int
	token      string
	pattern    *codeGrammarPattern
	inside     *codePiece
	prev, next *codePiece
}

// codeColorReader reads one code by its language's grammar, the way the
// editor does: each pattern in turn is looked for in the words no token took
// yet, and a greedy one in the code as a whole, where it may take in tokens
// found before it, which are then looked for again.
type codeColorReader struct {
	runes    []rune
	grammars []codeGrammar
	until    time.Time
}

var errCodeColorsLate = errors.New("the code took too long to color")

// find is where the pattern next stands in the code from at to end, its
// lookbehind left out, false where it doesn't.
func (reader *codeColorReader) find(pattern *codeGrammarPattern, text []rune, at int) (from, to int, found bool, err error) {
	if time.Now().After(reader.until) {
		return 0, 0, false, errCodeColorsLate
	}
	match, err := pattern.expression.FindRunesMatchStartingAt(text, at)
	if err != nil || match == nil {
		return 0, 0, false, err
	}
	from, to = match.RuneIndex, match.RuneIndex+match.RuneLength
	if pattern.Lookbehind {
		if before := match.GroupByNumber(1); before != nil {
			from += before.RuneLength
		}
	}
	return from, to, true, nil
}

// codeRematch is the pattern a part of the code is looked through again up
// to, and how far.
type codeRematch struct {
	pattern *codeGrammarPattern
	reach   int
}

// read is the pieces of the code between from and to by one of its
// grammar's parts.
func (reader *codeColorReader) read(from, to, part int) (*codePiece, error) {
	head, tail := &codePiece{}, &codePiece{}
	head.next, tail.prev = tail, head
	text := &codePiece{from: from, to: to}
	head.follow(text)
	run := &codeRun{reader: reader, text: reader.runes[from:to], base: from, grammar: reader.grammars[part], tail: tail, pieces: 1}
	return head, run.look(head, 0, nil)
}

// follow puts next right after the piece.
func (piece *codePiece) follow(next *codePiece) {
	next.prev, next.next = piece, piece.next
	piece.next.prev = next
	piece.next = next
}

// codeRun is one part of a code being read by one grammar: its places are
// counted from base.
type codeRun struct {
	reader  *codeColorReader
	text    []rune
	base    int
	grammar codeGrammar
	tail    *codePiece
	pieces  int
}

func (piece *codePiece) length() int { return piece.to - piece.from }

// look looks for each of the grammar's patterns from the piece after start,
// which stands at.
func (run *codeRun) look(start *codePiece, at int, again *codeRematch) error {
	for _, token := range run.grammar {
		for _, pattern := range token.patterns {
			if again != nil && again.pattern == pattern {
				return nil
			}
			if err := run.lookFor(token.name, pattern, start, at, again); err != nil {
				return err
			}
		}
	}
	return nil
}

func (run *codeRun) lookFor(name string, pattern *codeGrammarPattern, start *codePiece, at int, again *codeRematch) error {
	for piece := start.next; piece != run.tail; at, piece = at+piece.length(), piece.next {
		if again != nil && at >= again.reach || run.pieces > len(run.text) {
			return nil
		}
		if piece.pattern != nil {
			continue
		}
		var from, to int
		removed, end := 1, at+piece.length()
		if pattern.Greedy {
			matchFrom, matchTo, found, err := run.reader.find(pattern, run.text, at)
			if err != nil {
				return err
			}
			if !found || matchFrom >= len(run.text) {
				return nil
			}
			// The piece the match starts in.
			for matchFrom >= end {
				piece = piece.next
				end += piece.length()
			}
			at = end - piece.length()
			if piece.pattern != nil {
				continue
			}
			// The last piece it reaches into.
			removed, end = 0, at
			for last := piece; last != run.tail && (end < matchTo || last.pattern == nil); last = last.next {
				removed++
				end += last.length()
			}
			from, to = matchFrom, matchTo
		} else {
			matchFrom, matchTo, found, err := run.reader.find(pattern, run.text[at:end], 0)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			from, to = at+matchFrom, at+matchTo
		}
		if again != nil && end > again.reach {
			again.reach = end
		}
		found, err := run.put(name, pattern, piece, removed, at, from, to, end)
		if err != nil {
			return err
		}
		piece, at = found, from
		if removed > 1 {
			// Tokens were taken in, so what is left of them is looked through again.
			nested := &codeRematch{pattern: pattern, reach: end}
			if err := run.look(piece.prev, at, nested); err != nil {
				return err
			}
			if again != nil && nested.reach > again.reach {
				again.reach = nested.reach
			}
		}
	}
	return nil
}

// put puts the token found from from to to in place of the removed pieces
// that start with first, which stand from at to end, with the words left
// before and after it.
func (run *codeRun) put(name string, pattern *codeGrammarPattern, first *codePiece, removed, at, from, to, end int) (*codePiece, error) {
	before, after := first.prev, first
	for range removed {
		after = after.next
		run.pieces--
	}
	before.next, after.prev = after, before
	add := func(piece *codePiece) {
		before.follow(piece)
		before = piece
		run.pieces++
	}
	if from > at {
		add(&codePiece{from: run.base + at, to: run.base + from})
	}
	token := &codePiece{from: run.base + from, to: run.base + to, token: name, pattern: pattern}
	if pattern.Inside != nil {
		inside, err := run.reader.read(token.from, token.to, *pattern.Inside)
		if err != nil {
			return nil, err
		}
		token.inside = inside
	}
	add(token)
	if to < end {
		add(&codePiece{from: run.base + to, to: run.base + end})
	}
	return token, nil
}

// codeColorNames are the names among a token's that color it, its own and
// those of the tokens around it.
type codeColorNames []string

func (names codeColorNames) with(token string, alias []string) codeColorNames {
	colored := readCodeColors().Colored
	result := slices.Clone(names)
	for _, name := range append([]string{token}, alias...) {
		if slices.Contains(colored, name) && !slices.Contains(result, name) {
			result = append(result, name)
		}
	}
	slices.Sort(result)
	return result
}

// codeColorPieceOpen is how a colored piece begins, up to its names.
const codeColorPieceOpen = `<span class="token `

// codeColorWriter writes a code's pieces, those next to each other of the
// same colors as one.
type codeColorWriter struct {
	out   strings.Builder
	names string
	runes []rune
}

func (writer *codeColorWriter) end() {
	if len(writer.runes) == 0 {
		return
	}
	text := workspaceExportEscape(databaseFormulaPatternText(writer.runes))
	if writer.names != "" {
		text = codeColorPieceOpen + writer.names + `">` + text + `</span>`
	}
	writer.out.WriteString(text)
	writer.runes = nil
}

// halved says whether next is the second half of a character (an emoji) whose
// first one ends what is written: a grammar may end a token between the two,
// and each alone is no character.
func (writer *codeColorWriter) halved(next rune) bool {
	if len(writer.runes) == 0 {
		return false
	}
	last := writer.runes[len(writer.runes)-1]
	return utf16.DecodeRune(last-databaseFormulaSurrogateShift, next-databaseFormulaSurrogateShift) != utf8.RuneError
}

func (writer *codeColorWriter) pieces(runes []rune, head *codePiece, names codeColorNames) {
	for piece := head.next; piece.next != nil; piece = piece.next {
		if piece.length() == 0 {
			continue
		}
		own := names
		if piece.pattern != nil {
			own = names.with(piece.token, piece.pattern.Alias)
		}
		if piece.inside != nil {
			writer.pieces(runes, piece.inside, own)
			continue
		}
		from := piece.from
		if written := strings.Join(own, " "); written != writer.names {
			if from < piece.to && writer.halved(runes[from]) {
				writer.runes = append(writer.runes, runes[from])
				from++
			}
			writer.end()
			writer.names = written
		}
		writer.runes = append(writer.runes, runes[from:piece.to]...)
	}
}

// coloredCodeHTML is code as HTML in its language's colors, each piece of a
// color a <span class="token …"> the light theme's rules color, and false
// for one that can't be colored by the time until: it stays as it is, plain.
func coloredCodeHTML(code, language string, until time.Time) (string, bool) {
	grammars, err := codeGrammars(language)
	if err != nil || grammars == nil || code == "" {
		return "", false
	}
	reader := &codeColorReader{runes: databaseFormulaPatternRunes(code), grammars: grammars, until: until}
	pieces, err := reader.read(0, len(reader.runes), 0)
	if err != nil {
		return "", false
	}
	writer := &codeColorWriter{}
	writer.pieces(reader.runes, pieces, nil)
	writer.end()
	return writer.out.String(), true
}
