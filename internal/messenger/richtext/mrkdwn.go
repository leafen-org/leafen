package richtext

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/nameform"
)

// FromText is words in mrkdwn as the rich text elements a box holds them in —
// what a message or draft written as text alone says, kept as it says it:
// ```code blocks```, > quoted lines, `code`, *bold*, _italic_ and ~struck~
// words (opening after a space or the start, closing before a space, a stop or
// the end, as the screens draw text), people, groups and everyone called on,
// links, and emoji by their names. Nothing for words that are none.
func FromText(text string) []any {
	elements := []any{}
	if strings.TrimSpace(text) == "" {
		return elements
	}
	parts := strings.Split(text, "```")
	// An opening never closed is words, with those before it.
	if len(parts)%2 == 0 {
		parts = append(parts[:len(parts)-2], parts[len(parts)-2]+"```"+parts[len(parts)-1])
	}
	for at, part := range parts {
		if at%2 == 1 {
			elements = append(elements, map[string]any{"type": "rich_text_preformatted", "elements": []any{plain(strings.TrimPrefix(part, "\n"), nil)}})
			continue
		}
		// A code block is on lines of its own.
		if at > 0 {
			part = strings.TrimPrefix(part, "\n")
		}
		if at < len(parts)-1 {
			part = strings.TrimSuffix(part, "\n")
		}
		elements = append(elements, lines(part)...)
	}
	return elements
}

// FromTextBlocks is FromText as rich text blocks, "" for words that are none.
func FromTextBlocks(text string) string {
	elements := FromText(text)
	if len(elements) == 0 {
		return ""
	}
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": elements}})
	if err != nil {
		return ""
	}
	return string(blocks)
}

// lines are words outside code blocks: quoted lines (> or &gt;) together as
// a quote, the others together as a section.
func lines(part string) []any {
	if part == "" {
		return nil
	}
	out := []any{}
	run, quoted := []string{}, false
	flush := func() {
		if len(run) > 0 {
			kind := "rich_text_section"
			if quoted {
				kind = "rich_text_quote"
			}
			out = append(out, map[string]any{"type": kind, "elements": inline(strings.Join(run, "\n"), map[string]bool{})})
		}
		run = []string{}
	}
	for _, line := range strings.Split(part, "\n") {
		words, quote := unquoted(line)
		if quote != quoted {
			flush()
			quoted = quote
		}
		run = append(run, words)
	}
	flush()
	return out
}

func unquoted(line string) (string, bool) {
	for _, mark := range []string{"&gt;", ">"} {
		if rest, ok := strings.CutPrefix(line, mark); ok {
			return strings.TrimPrefix(rest, " "), true
		}
	}
	return line, false
}

// styleMarks are the marks around styled words and what each styles.
var styleMarks = map[byte]string{'`': "code", '*': "bold", '_': "italic", '~': "strike"}

// inline are a line's words: styled runs found as the screens find them,
// the rest read for people, links and emoji.
func inline(text string, style map[string]bool) []any {
	out := []any{}
	tokens := angled.FindAllStringIndex(text, -1)
	inToken := func(at int) bool {
		for _, token := range tokens {
			if at > token[0] && at < token[1]-1 {
				return true
			}
		}
		return false
	}
	last := 0
	for at := 0; at < len(text); at++ {
		kind, ok := styleMarks[text[at]]
		if !ok || inToken(at) || (at > 0 && !opensAfter(text[:at])) {
			continue
		}
		end := strings.IndexAny(text[at+1:], string(text[at])+"\n")
		if end <= 0 || text[at+1+end] != text[at] {
			continue
		}
		close := at + 1 + end
		if inToken(close) || !closesBefore(text[close+1:]) {
			continue
		}
		out = append(out, words(text[last:at], style)...)
		inner := text[at+1 : close]
		styled := map[string]bool{kind: true}
		for name := range style {
			styled[name] = true
		}
		if kind == "code" {
			out = append(out, plain(inner, styled))
		} else {
			out = append(out, inline(inner, styled)...)
		}
		last = close + 1
		at = close
	}
	return append(out, words(text[last:], style)...)
}

func opensAfter(before string) bool {
	r, _ := utf8.DecodeLastRuneInString(before)
	return unicode.IsSpace(r) || r == '('
}

func closesBefore(after string) bool {
	if after == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(after)
	return unicode.IsSpace(r) || strings.ContainsRune(".,!?:;)", r)
}

// angled is mrkdwn's <…> in text: <@U…>, <!here>, <!subteam^S…|name>,
// <#C…|name> and <address|label>.
var angled = regexp.MustCompile(`<([@#!])?([^<>|]+)(?:\|([^<>]*))?>`)

// shortcode is an emoji by its name, a skin tone after it maybe.
var shortcode = regexp.MustCompile(`:(` + nameform.Emoji + `)(?:::skin-tone-([2-6]))?:`)

// words are words with no styled runs in them.
func words(text string, style map[string]bool) []any {
	out := []any{}
	last := 0
	for _, found := range angled.FindAllStringSubmatchIndex(text, -1) {
		out = append(out, faces(text[last:found[0]], style)...)
		last = found[1]
		sigil, target, label := part(text, found, 2), part(text, found, 4), ""
		if found[6] >= 0 {
			label = text[found[6]:found[7]]
		}
		switch {
		case sigil == "@":
			out = append(out, map[string]any{"type": "user", "user_id": target})
		case sigil == "!" && strings.HasPrefix(target, "subteam^"):
			out = append(out, map[string]any{"type": "usergroup", "usergroup_id": strings.TrimPrefix(target, "subteam^")})
		case sigil == "!" && (target == "here" || target == "channel" || target == "everyone"):
			out = append(out, map[string]any{"type": "broadcast", "range": target})
		case sigil == "#":
			// A channel is its name in the box's words.
			out = append(out, plain("#"+firstOf(label, target), style))
		case sigil == "" && Opens(target):
			link := map[string]any{"type": "link", "url": unescape(target)}
			if label != "" {
				link["text"] = unescape(label)
			}
			if len(style) > 0 {
				link["style"] = styleOf(style)
			}
			out = append(out, link)
		default:
			out = append(out, plain(firstOf(label, text[found[0]:found[1]]), style))
		}
	}
	return append(out, faces(text[last:], style)...)
}

func part(text string, found []int, at int) string {
	if found[at] < 0 {
		return ""
	}
	return text[found[at]:found[at+1]]
}

func firstOf(one, other string) string {
	if one != "" {
		return one
	}
	return other
}

// faces are words with emoji named in them (:name:, standing apart from
// the letters and digits around it — 10:30:45 is a time).
func faces(text string, style map[string]bool) []any {
	out := []any{}
	last := 0
	for _, found := range shortcode.FindAllStringSubmatchIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:found[0]])
		after, _ := utf8.DecodeRuneInString(text[found[1]:])
		if found[0] > 0 && (unicode.IsLetter(before) || unicode.IsDigit(before)) || found[1] < len(text) && (unicode.IsLetter(after) || unicode.IsDigit(after)) {
			continue
		}
		if found[0] > last {
			out = append(out, plain(text[last:found[0]], style))
		}
		emoji := map[string]any{"type": "emoji", "name": text[found[2]:found[3]]}
		if found[4] >= 0 {
			tone, _ := strconv.Atoi(text[found[4]:found[5]])
			emoji["skin_tone"] = tone
		}
		out = append(out, emoji)
		last = found[1]
	}
	if last < len(text) {
		out = append(out, plain(text[last:], style))
	}
	return out
}

func plain(text string, style map[string]bool) map[string]any {
	element := map[string]any{"type": "text", "text": unescape(text)}
	if len(style) > 0 {
		element["style"] = styleOf(style)
	}
	return element
}

func styleOf(style map[string]bool) map[string]any {
	out := map[string]any{}
	for name := range style {
		out[name] = true
	}
	return out
}

func unescape(text string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(text)
}
