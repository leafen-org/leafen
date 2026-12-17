package canvasdoc

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// MostMarkdown is how many characters one document_content may have, and
// MostCells how many cells a table, as Slack's.
const (
	MostMarkdown = 1 << 20
	MostCells    = 300
)

// BadContent is Markdown a canvas can't hold, with why, as Slack's answers
// tell it in their detail.
type BadContent struct{ Detail string }

func (bad *BadContent) Error() string { return bad.Detail }

func badAt(line int, words string, args ...any) error {
	return &BadContent{Detail: fmt.Sprintf("'content' error: line %d: %s", line, fmt.Sprintf(words, args...))}
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, extension.Linkify))

// Places finds what an address of this server names: File which file ("" for
// none), so a picture or a card is kept by its ID, and Message which message
// (its channel and ts). Either may be nil.
type Places struct {
	File    func(address string) string
	Message func(address string) (channel, ts string)
}

// FromMarkdown reads Markdown as a canvas's blocks.
func FromMarkdown(source string, places Places) ([]Node, error) {
	if len([]rune(source)) > MostMarkdown {
		return nil, &BadContent{Detail: "'content' error: the markdown is longer than 1,048,576 characters"}
	}
	source = strings.ReplaceAll(source, "\r\n", "\n")
	// Blocks begun on one line, one in the other — "+ + + x", ">>>" — are
	// counted before the Markdown is read: read, each would cost as much as
	// all before it.
	fence := ""
	for at, line := range strings.Split(source, "\n") {
		if mark := fenceLine.FindStringSubmatch(line); mark != nil {
			if fence == "" {
				fence = mark[1]
			} else if strings.HasPrefix(mark[1], fence) {
				fence = ""
			}
			continue
		}
		if fence == "" && depthOf(line) > mostDepth {
			return nil, badAt(at+1, "blocks stand in blocks more than %d deep", mostDepth)
		}
	}
	return (&reader{places: places}).blocks(source, 1, "")
}

// depthOf is how many blocks a line of Markdown begins, one in the other:
// its quote marks and list markers before its words.
func depthOf(line string) int {
	// A line of - * or _ alone draws a line across.
	if rest := strings.Trim(line, " \t"); len(rest) >= 3 && strings.Trim(rest, " \t"+rest[:1]) == "" && strings.ContainsRune("-*_", rune(rest[0])) {
		return 0
	}
	depth := 0
	for {
		line = strings.TrimLeft(line, " \t")
		switch {
		case strings.HasPrefix(line, ">"):
			line = line[1:]
		case len(line) > 1 && strings.ContainsRune("-+*", rune(line[0])) && (line[1] == ' ' || line[1] == '\t'):
			line = line[2:]
		default:
			digits := len(line) - len(strings.TrimLeft(line, "0123456789"))
			if digits == 0 || digits > 9 || len(line) < digits+2 || !strings.ContainsRune(".)", rune(line[digits])) || line[digits+1] != ' ' && line[digits+1] != '\t' {
				return depth
			}
			line = line[digits+2:]
		}
		if depth++; depth > mostDepth {
			return depth
		}
	}
}

// Line reads Markdown as one line of words (a title's).
func Line(source string, places Places) ([]Node, error) {
	blocks, err := FromMarkdown(strings.ReplaceAll(source, "\n", " "), places)
	if err != nil || len(blocks) == 0 {
		return nil, err
	}
	words := []Node{}
	for _, part := range blocks[0].Content {
		if part.Type == Text || part.Type == Emoji {
			part.Marks = nil
			words = append(words, part)
		}
	}
	return words, nil
}

type reader struct{ places Places }

var (
	fenceLine = regexp.MustCompile("^ {0,3}(```+|~~~+)")
	openLine  = regexp.MustCompile(`^ {0,3}:{3,}\s*(?:\{\s*)?\.?(callout|layout|column)\b[^}]*\}?\s*$`)
	closeLine = regexp.MustCompile(`^ {0,3}:{3,}\s*$`)
)

// blocks reads Markdown with Slack's own blocks in it — a callout, a layout
// and its columns, between lines of ::: — the rest as Markdown has it. at is
// the line the text begins on, within the ::: block it stands in ("" for
// none).
func (r *reader) blocks(source string, at int, within string) ([]Node, error) {
	lines := strings.Split(source, "\n")
	found := []Node{}
	plain := func(from, to int) error {
		if from >= to {
			return nil
		}
		nodes, err := r.plain(strings.Join(lines[from:to], "\n"), at+from)
		found = append(found, nodes...)
		return err
	}
	start, fence := 0, ""
	for i := 0; i < len(lines); i++ {
		if mark := fenceLine.FindStringSubmatch(lines[i]); mark != nil {
			if fence == "" {
				fence = mark[1]
			} else if strings.HasPrefix(mark[1], fence) {
				fence = ""
			}
			continue
		}
		open := openLine.FindStringSubmatch(lines[i])
		if fence != "" || open == nil {
			continue
		}
		// What may stand where is known before what stands in it is read: a
		// layout holds columns, a column what isn't a layout or column, a
		// callout no ::: block — three deep at most, however deep it is
		// written.
		if why := nested(within, open[1]); why != "" {
			return nil, badAt(at+i, "%s", why)
		}
		if err := plain(start, i); err != nil {
			return nil, err
		}
		end := closing(lines, i)
		if end < 0 {
			return nil, badAt(at+i, "a ::: block that doesn't end")
		}
		inside, err := r.blocks(strings.Join(lines[i+1:end], "\n"), at+i+1, open[1])
		if err != nil {
			return nil, err
		}
		node, err := container(open[1], inside, at+i)
		if err != nil {
			return nil, err
		}
		found = append(found, node)
		i, start = end, end+1
	}
	if err := plain(start, len(lines)); err != nil {
		return nil, err
	}
	return found, nil
}

// nested says why a ::: block of a kind may not stand within another, ""
// when it may.
func nested(within, kind string) string {
	name := map[string]string{"layout": "Layout", "column": "Layout", "callout": "Callout"}[kind]
	switch {
	case within == "" && kind == "column":
		return "a column stands in a layout"
	case within == "layout" && kind != "column", within == "column" && kind != "callout", within == "callout":
		return fmt.Sprintf("Unsupported block type (%s) within %s", name, within)
	}
	return ""
}

// closing is the line that ends the ::: block begun at start, -1 for none.
func closing(lines []string, start int) int {
	depth, fence := 0, ""
	for i := start; i < len(lines); i++ {
		switch mark := fenceLine.FindStringSubmatch(lines[i]); {
		case mark != nil && fence == "":
			fence = mark[1]
		case mark != nil && strings.HasPrefix(mark[1], fence):
			fence = ""
		case fence != "":
		case openLine.MatchString(lines[i]):
			depth++
		case closeLine.MatchString(lines[i]):
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func container(kind string, inside []Node, line int) (Node, error) {
	if len(inside) == 0 {
		inside = []Node{{Type: Paragraph}}
	}
	switch kind {
	case "callout":
		for _, block := range inside {
			switch block.Type {
			case Paragraph, Code, BulletList, OrderedList, TaskList, Heading:
			default:
				return Node{}, badAt(line, "Unsupported block type (%s) within callout", slackName(block.Type))
			}
		}
		return Node{Type: Callout, Content: inside}, nil
	case "column":
		for _, block := range inside {
			if block.Type == Columns || block.Type == Column || block.Type == Table {
				return Node{}, badAt(line, "Unsupported block type (%s) within column", slackName(block.Type))
			}
		}
		return Node{Type: Column, Content: inside}, nil
	default:
		for _, block := range inside {
			if block.Type != Column {
				return Node{}, badAt(line, "Unsupported block type (%s) within layout", slackName(block.Type))
			}
		}
		if len(inside) > 3 {
			return Node{}, badAt(line, "a layout has at most 3 columns")
		}
		return Node{Type: Columns, Content: inside}, nil
	}
}

// slackName is a block as Slack's refusals name it.
func slackName(kind string) string {
	switch kind {
	case BulletList, OrderedList, TaskList:
		return "List"
	case Code:
		return "CodeBlock"
	case Rule:
		return "Divider"
	case Quote:
		return "BlockQuote"
	case Columns, Column:
		return "Layout"
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

// page is one stretch of Markdown being read: its text, the line it begins
// on, where each of its lines begins (found once), and how deep its blocks
// are read.
type page struct {
	*reader
	source []byte
	at     int
	starts []int
	depth  int
}

// mostDepth is how deep blocks stand in blocks — lists in lists, quotes —
// past which Markdown is refused, as no canvas is written so.
const mostDepth = 32

func (r *reader) plain(source string, at int) ([]Node, error) {
	p := &page{reader: r, source: []byte(source), at: at}
	tree := markdown.Parser().Parse(text.NewReader(p.source))
	return p.children(tree, "")
}

// line is the line a block of the Markdown stands on.
func (p *page) line(node ast.Node) int {
	for ; node != nil; node = node.FirstChild() {
		if node.Type() == ast.TypeBlock && node.Lines() != nil && node.Lines().Len() > 0 {
			if p.starts == nil {
				p.starts = []int{0}
				for at, one := range p.source {
					if one == '\n' {
						p.starts = append(p.starts, at+1)
					}
				}
			}
			at, _ := slices.BinarySearch(p.starts, node.Lines().At(0).Start+1)
			return p.at + at - 1
		}
	}
	return p.at
}

// children reads a block's blocks; within names the block for a refusal.
func (p *page) children(parent ast.Node, within string) ([]Node, error) {
	if p.depth++; p.depth > mostDepth {
		return nil, badAt(p.line(parent), "blocks stand in blocks more than %d deep", mostDepth)
	}
	defer func() { p.depth-- }()
	found := []Node{}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		node, err := p.block(child)
		if err != nil {
			return nil, err
		}
		if node == nil {
			continue
		}
		for _, one := range node {
			if why := holds(within, one.Type); !why {
				return nil, badAt(p.line(child), "Unsupported block type (%s) within %s", slackName(one.Type), within)
			}
		}
		found = append(found, node...)
	}
	return found, nil
}

// holds says whether a block may stand in another.
func holds(within, kind string) bool {
	switch within {
	case "block quote":
		return kind == Paragraph || kind == Code
	case "list item":
		return kind == Paragraph || kind == BulletList || kind == OrderedList || kind == TaskList
	}
	return true
}

func (p *page) block(node ast.Node) ([]Node, error) {
	switch block := node.(type) {
	case *ast.Heading:
		words, _ := p.words(block, nil)
		return []Node{{Type: Heading, Attrs: map[string]any{"level": min(block.Level, 3)}, Content: words}}, nil
	case *ast.Paragraph, *ast.TextBlock:
		return p.paragraph(node), nil
	case *ast.ThematicBreak:
		return []Node{{Type: Rule}}, nil
	case *ast.Blockquote:
		inside, err := p.children(block, "block quote")
		return []Node{{Type: Quote, Content: orLine(inside)}}, err
	case *ast.FencedCodeBlock:
		return []Node{codeNode(p.raw(block), string(block.Language(p.source)))}, nil
	case *ast.CodeBlock:
		return []Node{codeNode(p.raw(block), "")}, nil
	case *ast.HTMLBlock:
		return []Node{{Type: Paragraph, Content: plainText(strings.TrimRight(p.raw(block), "\n"))}}, nil
	case *ast.List:
		return p.list(block)
	case *extast.Table:
		return p.table(block)
	}
	return nil, badAt(p.line(node), "Unsupported block type (%s)", node.Kind().String())
}

func orLine(blocks []Node) []Node {
	if len(blocks) == 0 {
		return []Node{{Type: Paragraph}}
	}
	return blocks
}

func (p *page) raw(node ast.Node) string {
	var words strings.Builder
	for i := range node.Lines().Len() {
		line := node.Lines().At(i)
		words.Write(line.Value(p.source))
	}
	return words.String()
}

func codeNode(words, language string) Node {
	node := Node{Type: Code, Content: plainText(strings.TrimSuffix(words, "\n"))}
	if language != "" {
		node.Attrs = map[string]any{"language": language}
	}
	return node
}

func plainText(words string) []Node {
	if words == "" {
		return nil
	}
	return []Node{{Type: Text, Text: words}}
}

// paragraph reads a paragraph: a line of words — or, when a card stands in
// it alone (a person, a file, a page), the card; a picture stands on its own
// wherever it is.
func (p *page) paragraph(node ast.Node) []Node {
	words, cards := p.words(node, nil)
	if len(cards) == 0 {
		return []Node{{Type: Paragraph, Content: words}}
	}
	blank := true
	for _, word := range words {
		blank = blank && word.Type == Text && strings.TrimSpace(word.Text) == ""
	}
	if blank {
		return cards
	}
	found := []Node{{Type: Paragraph, Content: words}}
	for _, card := range cards {
		if card.Type == Image {
			found = append(found, card)
		}
	}
	return found
}

func (p *page) list(list *ast.List) ([]Node, error) {
	kind, item := BulletList, ListItem
	if list.IsOrdered() {
		kind = OrderedList
	}
	if first := list.FirstChild(); first != nil && checkOf(first) != nil {
		kind, item = TaskList, TaskItem
	}
	made := Node{Type: kind}
	if kind == OrderedList && list.Start != 1 {
		made.Attrs = map[string]any{"start": list.Start}
	}
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		inside, err := p.children(child, "list item")
		if err != nil {
			return nil, err
		}
		if len(inside) == 0 || inside[0].Type != Paragraph {
			inside = append([]Node{{Type: Paragraph}}, inside...)
		}
		one := Node{Type: item, Content: inside}
		if item == TaskItem {
			box := checkOf(child)
			one.Attrs = map[string]any{"checked": box != nil && box.IsChecked}
		}
		made.Content = append(made.Content, one)
	}
	return []Node{made}, nil
}

// checkOf is a list item's box, nil for none.
func checkOf(item ast.Node) *extast.TaskCheckBox {
	line := item.FirstChild()
	if line == nil || line.FirstChild() == nil {
		return nil
	}
	box, _ := line.FirstChild().(*extast.TaskCheckBox)
	return box
}

var cellBreak = regexp.MustCompile(`(?i)<br\s*/?>`)

// table reads a table, each cell's text — lines by <br> — as blocks of its
// own: words, lists and checklists.
func (p *page) table(table *extast.Table) ([]Node, error) {
	made := Node{Type: Table}
	cells := 0
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		kind := TableCell
		if _, head := row.(*extast.TableHeader); head {
			kind = TableHeader
		}
		line := Node{Type: TableRow}
		for child := row.FirstChild(); child != nil; child = child.NextSibling() {
			if cells++; cells > MostCells {
				return nil, badAt(p.line(table), "a table has at most %d cells", MostCells)
			}
			source := ""
			if child.Lines() != nil && child.Lines().Len() > 0 {
				source = strings.ReplaceAll(strings.TrimSpace(p.raw(child)), `\|`, "|")
			}
			blocks, err := p.plain(cellBreak.ReplaceAllString(source, "\n"), p.line(child))
			if err != nil {
				return nil, err
			}
			for _, block := range blocks {
				if !holds("list item", block.Type) && block.Type != Image && block.Type != File && block.Type != UserCard && block.Type != Message {
					return nil, badAt(p.line(child), "Unsupported block type (%s) within table", slackName(block.Type))
				}
			}
			line.Content = append(line.Content, Node{Type: kind, Content: orLine(blocks)})
		}
		made.Content = append(made.Content, line)
	}
	return []Node{made}, nil
}

// words reads a line's parts with the formats around them, and the cards and
// pictures that stood among them.
func (p *page) words(parent ast.Node, formats map[string]map[string]any) (words, cards []Node) {
	_, code := formats[Span]
	// The text read so far, whole before what it names is looked for: Markdown
	// hands an emoji's name over in pieces, cut at its underscores.
	var text strings.Builder
	flush := func() {
		parts := splitMentions(text.String(), code)
		text.Reset()
		for _, part := range parts {
			if part.Type == Text {
				part.Marks = formats
			}
			words = append(words, part)
		}
	}
	add := func(more string) { text.WriteString(more) }
	within := func(child ast.Node, name string, settings map[string]any) {
		inner := map[string]map[string]any{name: settings}
		for format, kept := range formats {
			inner[format] = kept
		}
		more, stood := p.words(child, inner)
		words, cards = append(words, more...), append(cards, stood...)
	}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		switch child.(type) {
		case *ast.Text, *ast.String, *ast.RawHTML:
		default:
			flush()
		}
		switch part := child.(type) {
		case *ast.Text:
			add(unescape(part.Segment.Value(p.source)))
			switch {
			case part.HardLineBreak():
				flush()
				words = append(words, Node{Type: Break})
			case part.SoftLineBreak():
				add(" ")
			}
		case *ast.String:
			add(string(part.Value))
		case *ast.CodeSpan:
			within(part, Span, nil)
		case *ast.Emphasis:
			if part.Level >= 2 {
				within(part, Bold, nil)
			} else {
				within(part, Italic, nil)
			}
		case *extast.Strikethrough:
			within(part, Strike, nil)
		case *ast.Link:
			if address := string(part.Destination); opens(address) {
				within(part, Link, map[string]any{"href": address})
			} else {
				more, stood := p.words(part, formats)
				words, cards = append(words, more...), append(cards, stood...)
			}
		case *ast.AutoLink:
			address := string(part.URL(p.source))
			if part.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(address, "mailto:") {
				address = "mailto:" + address
			}
			linked := map[string]map[string]any{Link: {"href": address}}
			for format, kept := range formats {
				linked[format] = kept
			}
			words = append(words, Node{Type: Text, Text: string(part.Label(p.source)), Marks: linked})
		case *ast.Image:
			inline, card := p.picture(part)
			if inline != nil {
				words = append(words, *inline)
			}
			if card != nil {
				cards = append(cards, *card)
			}
		case *ast.RawHTML:
			raw := ""
			for i := range part.Segments.Len() {
				segment := part.Segments.At(i)
				raw += string(segment.Value(p.source))
			}
			if cellBreak.MatchString(raw) {
				flush()
				words = append(words, Node{Type: Break})
			} else {
				add(raw)
			}
		case *extast.TaskCheckBox:
		}
	}
	flush()
	return joined(words), cards
}

// opens says whether an address is one a link in a canvas may open.
func opens(address string) bool {
	scheme, _, found := strings.Cut(address, ":")
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return found
	}
	return false
}

// unescape takes the backslashes out of Markdown's escaped signs.
func unescape(source []byte) string {
	var words strings.Builder
	for i := 0; i < len(source); i++ {
		if source[i] == '\\' && i+1 < len(source) && strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", source[i+1]) >= 0 {
			i++
		}
		words.WriteByte(source[i])
	}
	return words.String()
}

// joined puts neighboring texts of the same formats together and drops a
// line's leading and trailing blanks.
func joined(words []Node) []Node {
	found := []Node{}
	for _, word := range words {
		if last := len(found) - 1; word.Type == Text && last >= 0 && found[last].Type == Text && sameFormats(found[last].Marks, word.Marks) {
			found[last].Text += word.Text
			continue
		}
		found = append(found, word)
	}
	return found
}

func sameFormats(a, b map[string]map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for name, settings := range a {
		other, ok := b[name]
		if !ok || fmt.Sprint(settings) != fmt.Sprint(other) {
			return false
		}
	}
	return true
}

var (
	mentionWords = regexp.MustCompile(`<@([UW][A-Z0-9]+)(?:\|[^>]*)?>|<#([CG][A-Z0-9]+)(?:\|[^>]*)?>|:([a-z0-9_+'-]+(?:::skin-tone-[2-6])?):`)
	dateWords    = regexp.MustCompile(`^slack_date:(\d{4}-\d{2}-\d{2})$`)
	userWords    = regexp.MustCompile(`^@([UW][A-Z0-9]+)$`)
	channelWords = regexp.MustCompile(`^#([CG][A-Z0-9]+)$`)
	messageWords = regexp.MustCompile(`^#([CGD][A-Z0-9]+)/(\d+\.\d+)$`)
	fileWords    = regexp.MustCompile(`^F[A-Z0-9]+$`)
)

// splitMentions finds the people, channels and emoji a text names; code
// keeps its text as it is.
func splitMentions(words string, code bool) []Node {
	if code {
		return plainText(words)
	}
	found := []Node{}
	for {
		at := mentionWords.FindStringSubmatchIndex(words)
		if at == nil {
			return append(found, plainText(words)...)
		}
		// A time (10:30:45) or an address's port isn't an emoji.
		if at[6] >= 0 && at[0] > 0 && isWord(words[at[0]-1]) {
			found = append(found, plainText(words[:at[7]])...)
			words = words[at[7]:]
			continue
		}
		found = append(found, plainText(words[:at[0]])...)
		switch {
		case at[2] >= 0:
			found = append(found, Node{Type: User, Attrs: map[string]any{"user": words[at[2]:at[3]]}})
		case at[4] >= 0:
			found = append(found, Node{Type: Channel, Attrs: map[string]any{"channel": words[at[4]:at[5]]}})
		default:
			found = append(found, Node{Type: Emoji, Attrs: map[string]any{"name": words[at[6]:at[7]]}})
		}
		words = words[at[1]:]
	}
}

func isWord(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// picture reads ![words](address): a person, a channel, a day, a file or
// canvas of this server, a message, a web page (no words) or a picture. What
// may stand in a line is answered as inline, what stands on its own as card;
// a person both ways (the line's kept when they aren't alone in it).
func (p *page) picture(part *ast.Image) (inline, card *Node) {
	address := string(part.Destination)
	label := ""
	for child := part.FirstChild(); child != nil; child = child.NextSibling() {
		if words, ok := child.(*ast.Text); ok {
			label += string(words.Segment.Value(p.source))
		}
	}
	if found := userWords.FindStringSubmatch(address); found != nil {
		if alone(part) {
			return nil, &Node{Type: UserCard, Attrs: map[string]any{"user": found[1]}}
		}
		return &Node{Type: User, Attrs: map[string]any{"user": found[1]}}, nil
	}
	if found := channelWords.FindStringSubmatch(address); found != nil {
		return &Node{Type: Channel, Attrs: map[string]any{"channel": found[1]}}, nil
	}
	if found := messageWords.FindStringSubmatch(address); found != nil {
		return nil, &Node{Type: Message, Attrs: map[string]any{"channel": found[1], "ts": found[2]}}
	}
	if found := dateWords.FindStringSubmatch(address); found != nil {
		return &Node{Type: Date, Attrs: map[string]any{"date": found[1]}}, nil
	}
	file := ""
	if fileWords.MatchString(address) {
		file = address
	} else if p.places.File != nil {
		file = p.places.File(address)
	}
	if file != "" {
		if label != "" {
			return nil, &Node{Type: Image, Attrs: map[string]any{"file": file, "alt": label}}
		}
		return nil, &Node{Type: File, Attrs: map[string]any{"file": file}}
	}
	if p.places.Message != nil {
		if channel, ts := p.places.Message(address); channel != "" {
			return nil, &Node{Type: Message, Attrs: map[string]any{"channel": channel, "ts": ts}}
		}
	}
	if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
		return &Node{Type: Text, Text: label + " (" + address + ")"}, nil
	}
	if label == "" && !looksLikePicture(address) {
		return nil, &Node{Type: Bookmark, Attrs: map[string]any{"url": address}}
	}
	return nil, &Node{Type: Image, Attrs: map[string]any{"src": address, "alt": label}}
}

// alone says whether a part is its paragraph's only one, in a block of its
// own rather than a list's or a heading's line.
func alone(part ast.Node) bool {
	for side := part.PreviousSibling(); side != nil; side = side.PreviousSibling() {
		if words, ok := side.(*ast.Text); !ok || words.Segment.Len() > 0 {
			return false
		}
	}
	if part.NextSibling() != nil {
		return false
	}
	_, paragraph := part.Parent().(*ast.Paragraph)
	_, page := part.Parent().Parent().(*ast.Document)
	return paragraph && page
}

var pictureEnd = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|webp|svg|avif)(\?.*)?$`)

func looksLikePicture(address string) bool { return pictureEnd.MatchString(address) }

// ErrNoSection is an edit that names a section the canvas hasn't.
var ErrNoSection = errors.New("canvasdoc: no such section")

// level is a heading's level, however it was kept.
func level(node Node) int {
	switch kept := node.Attrs["level"].(type) {
	case int:
		return kept
	case int64:
		return int(kept)
	case float64:
		return int(kept)
	case string:
		at, _ := strconv.Atoi(kept)
		return at
	}
	return 1
}
