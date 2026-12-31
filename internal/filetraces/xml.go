package filetraces

import (
	"bufio"
	"bytes"
	"errors"
	"html"
	"io"
	"regexp"
	"strings"
)

// A part written as XML is written again with a few attributes and words
// changed and every other byte as it was: its program reads it as its own.

// xmlTagMost is the most one tag or one run of words changed is held of.
const xmlTagMost = 8 << 20

// xmlTag is an element's start, for a rule to look at and change.
type xmlTag struct {
	prefix, name string
	attributes   []xmlAttribute
	// drop leaves the element out with all inside it, and words gives the
	// words right inside it anew.
	drop  bool
	words func(string) string
}

type xmlAttribute struct {
	prefix, name, value string
	// from and to are where its value is in the tag, its quotes apart.
	from, to int
	changed  bool
}

func (tag *xmlTag) value(name string) string {
	for _, attribute := range tag.attributes {
		if attribute.name == name {
			return attribute.value
		}
	}
	return ""
}

// set changes an attribute the tag has.
func (tag *xmlTag) set(name, value string) {
	for index := range tag.attributes {
		if attribute := &tag.attributes[index]; attribute.name == name && attribute.value != value {
			attribute.value, attribute.changed = value, true
		}
	}
}

// editXML writes a part again by a rule asked of each element as it starts,
// and says whether anything changed. errUnread is a part this doesn't read:
// one in another encoding than UTF-8, or that isn't well formed.
func editXML(in io.Reader, out io.Writer, rule func(*xmlTag)) (bool, error) {
	editing := &xmlEdit{in: bufio.NewReaderSize(in, 64<<10), out: bufio.NewWriterSize(out, 64<<10), rule: rule}
	if head, _ := editing.in.Peek(2); len(head) == 2 && (head[0] == 0xff || head[0] == 0xfe) {
		return false, errUnread
	}
	for {
		more, err := editing.step()
		if err != nil {
			return false, err
		}
		if !more {
			if editing.depth != 0 {
				return false, errUnread
			}
			return editing.changed, editing.out.Flush()
		}
	}
}

type xmlEdit struct {
	in   *bufio.Reader
	out  *bufio.Writer
	rule func(*xmlTag)
	// words changes the words that come next, dropped is how deep below an
	// element left out this is, 0 for outside one.
	words          func(string) string
	depth, dropped int
	changed        bool
}

// step reads the words up to the next mark, and the mark.
func (editing *xmlEdit) step() (bool, error) {
	if ended, err := editing.text(); err != nil || ended {
		return false, err
	}
	next, err := editing.in.Peek(1)
	if err != nil {
		return false, unread(err)
	}
	switch next[0] {
	case '?':
		mark, err := editing.until("?>")
		if err == nil && bytes.HasPrefix(mark, []byte("?xml")) && !utf8Declared(mark) {
			err = errUnread
		}
		return true, errors.Join(err, editing.pass("<", mark))
	case '!':
		return true, editing.declared()
	case '/':
		mark, err := editing.until(">")
		if err != nil {
			return false, err
		}
		editing.words = nil
		if editing.depth--; editing.depth < 0 {
			return false, errUnread
		}
		if editing.dropped > 0 {
			editing.dropped--
			return true, nil
		}
		return true, editing.pass("<", mark)
	}
	return true, editing.start()
}

// text passes the words before the next mark, changed where they are to be.
func (editing *xmlEdit) text() (ended bool, err error) {
	held := []byte(nil)
	for {
		read, err := editing.in.ReadSlice('<')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return false, err
		}
		if err == nil {
			read = read[:len(read)-1]
		}
		if editing.words == nil {
			if editing.dropped == 0 {
				if _, err := editing.out.Write(read); err != nil {
					return false, err
				}
			}
		} else if held = append(held, read...); len(held) > xmlTagMost {
			return false, ErrTooLarge
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if editing.words != nil && len(held) > 0 {
			if err := editing.reword(string(held)); err != nil {
				return false, err
			}
		}
		return errors.Is(err, io.EOF), nil
	}
}

func (editing *xmlEdit) reword(raw string) error {
	was := xmlUnescaped(raw)
	if now := editing.words(was); now != was {
		editing.changed, raw = true, xmlEscaped(now)
	}
	_, err := editing.out.WriteString(raw)
	return err
}

// declared passes a comment or a run of words kept as they are; a document
// type, which could give names to anything, isn't read.
func (editing *xmlEdit) declared() error {
	head, _ := editing.in.Peek(8)
	switch {
	case bytes.HasPrefix(head, []byte("!--")):
		mark, err := editing.until("-->")
		return errors.Join(err, editing.pass("<", mark))
	case bytes.HasPrefix(head, []byte("![CDATA[")):
		mark, err := editing.until("]]>")
		if err != nil || editing.words == nil {
			return errors.Join(err, editing.pass("<", mark))
		}
		return editing.reword(xmlEscaped(string(mark[len("![CDATA[") : len(mark)-len("]]>")])))
	}
	return errUnread
}

func (editing *xmlEdit) pass(before string, mark []byte) error {
	if editing.dropped > 0 {
		return nil
	}
	_, err := editing.out.WriteString(before)
	if err == nil {
		_, err = editing.out.Write(mark)
	}
	return err
}

// until reads on to the end of a mark, and answers it with its end.
func (editing *xmlEdit) until(end string) ([]byte, error) {
	mark := []byte(nil)
	for {
		read, err := editing.in.ReadSlice(end[len(end)-1])
		mark = append(mark, read...)
		if len(mark) > xmlTagMost {
			return nil, ErrTooLarge
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return nil, unread(err)
		}
		if err == nil && bytes.HasSuffix(mark, []byte(end)) {
			return mark, nil
		}
	}
}

// start reads an element's start, and writes it as the rule leaves it.
func (editing *xmlEdit) start() error {
	mark, quote := []byte(nil), byte(0)
	for {
		one, err := editing.in.ReadByte()
		if err != nil {
			return unread(err)
		}
		if mark = append(mark, one); len(mark) > xmlTagMost {
			return ErrTooLarge
		}
		if quote != 0 {
			if one == quote {
				quote = 0
			}
		} else if one == '"' || one == '\'' {
			quote = one
		} else if one == '>' {
			break
		}
	}
	alone := len(mark) >= 2 && mark[len(mark)-2] == '/'
	editing.words = nil
	if !alone {
		editing.depth++
	}
	if editing.dropped > 0 {
		if !alone {
			editing.dropped++
		}
		return nil
	}
	tag, ok := readTag(mark)
	if !ok {
		return errUnread
	}
	editing.rule(tag)
	if tag.drop {
		editing.changed = true
		if !alone {
			editing.dropped = 1
		}
		return nil
	}
	if !alone {
		editing.words = tag.words
	}
	written, at := []byte{'<'}, 0
	for _, attribute := range tag.attributes {
		if attribute.changed {
			written = append(append(written, mark[at:attribute.from]...), xmlEscaped(attribute.value)...)
			at, editing.changed = attribute.to, true
		}
	}
	_, err := editing.out.Write(append(written, mark[at:]...))
	return err
}

func unread(err error) error {
	if errors.Is(err, io.EOF) {
		return errUnread
	}
	return err
}

var xmlEncoding = regexp.MustCompile(`encoding\s*=\s*["']([^"']*)["']`)

func utf8Declared(mark []byte) bool {
	said := xmlEncoding.FindSubmatch(mark)
	return said == nil || strings.EqualFold(string(said[1]), "utf-8") || strings.EqualFold(string(said[1]), "us-ascii")
}

const xmlSpace = " \t\r\n"

// readTag reads a start mark without its "<".
func readTag(mark []byte) (*xmlTag, bool) {
	end := bytes.IndexAny(mark, xmlSpace+"/>")
	if end <= 0 {
		return nil, false
	}
	tag := &xmlTag{}
	tag.prefix, tag.name = xmlName(string(mark[:end]))
	for at := end; ; {
		at += len(mark[at:]) - len(bytes.TrimLeft(mark[at:], xmlSpace))
		if at >= len(mark) || mark[at] == '>' || mark[at] == '/' {
			return tag, at < len(mark)
		}
		equals := bytes.IndexByte(mark[at:], '=')
		if equals <= 0 {
			return nil, false
		}
		attribute := xmlAttribute{}
		attribute.prefix, attribute.name = xmlName(strings.TrimRight(string(mark[at:at+equals]), xmlSpace))
		at += equals + 1
		at += len(mark[at:]) - len(bytes.TrimLeft(mark[at:], xmlSpace))
		if at >= len(mark) || mark[at] != '"' && mark[at] != '\'' {
			return nil, false
		}
		length := bytes.IndexByte(mark[at+1:], mark[at])
		if length < 0 {
			return nil, false
		}
		attribute.from, attribute.to = at+1, at+1+length
		attribute.value = xmlUnescaped(string(mark[attribute.from:attribute.to]))
		tag.attributes = append(tag.attributes, attribute)
		at = attribute.to + 1
	}
}

func xmlName(name string) (prefix, local string) {
	if prefix, local, named := strings.Cut(name, ":"); named {
		return prefix, local
	}
	return "", name
}

var xmlEscapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;", "\r", "&#13;")

func xmlEscaped(words string) string   { return xmlEscapes.Replace(words) }
func xmlUnescaped(words string) string { return html.UnescapeString(words) }
