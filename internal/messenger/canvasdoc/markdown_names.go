package canvasdoc

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"

	"leafen.org/leafen/internal/messenger/nameform"
)

// What Markdown names in a line or on its own — people, channels, emoji,
// days, files, messages, pages and pictures —, as a canvas's own nodes.

var (
	mentionWords = regexp.MustCompile(`<@([UW][A-Z0-9]+)(?:\|[^>]*)?>|<#([CG][A-Z0-9]+)(?:\|[^>]*)?>|:(` + nameform.Emoji + `(?:::skin-tone-[2-6])?):`)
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
// a file both ways: the line's is kept when it isn't alone in it.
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
	if found := variableWords.FindStringSubmatch(address); found != nil && label != "" {
		return &Node{Type: Variable, Attrs: map[string]any{"name": label, "kind": found[1]}}, nil
	}
	if found := placeholderWords.FindStringSubmatch(address); found != nil {
		return nil, &Node{Type: Placeholder, Attrs: map[string]any{"kind": found[1], "title": label}}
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
		return &Node{Type: Given, Attrs: map[string]any{"file": file}}, &Node{Type: File, Attrs: map[string]any{"file": file}}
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
