package webcopy

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
)

// cut copies an XML part, element by element, as rules say. What stays is
// written as the file had it, byte for byte; comments and instructions are
// left out, and a part that declares a document type, or isn't well formed,
// is refused: nothing outside the part is ever read for it.
type cut struct {
	rules   cutRules
	source  *rememberingReader
	decoder *xml.Decoder
	// path is the names of the elements open, the innermost last.
	path []string
	// frames are the part, then each element held until its end.
	frames []*frame
	// skipping is how many elements deep an element left out is, and empty
	// whether the element begun last was written as one tag.
	skipping int
	empty    bool
	// refused is why the rules refuse the part.
	refused error
	// at is where in the part the token being taken ends: the same of an
	// element however often the part is read.
	at int64
}

// cutRules say what becomes of a part's elements. Either may be nil.
type cutRules struct {
	// start is asked of each element as it begins, and may change its
	// attributes.
	start func(part *cut, found *element) verdict
	// text is asked of the words straight within an element, and answers
	// those written in their place.
	text func(part *cut, words string) string
	// end is told as an element that stayed ends, before it is closed.
	end func(part *cut, name string)
}

type verdict int

const (
	// keep writes the element and asks of what is in it.
	keep verdict = iota
	// drop leaves it out with all that is in it.
	drop
	// hold keeps it back until it ends, when it is written unless the rules
	// let go of it meanwhile (letGo).
	hold
	// await is hold, let go of unless something held in it stays or the
	// rules take that back: an element that is nothing without what is in it.
	await
	// bare writes it without anything in it.
	bare
)

// frame is what is written of the part, or of an element held.
type frame struct {
	written bytes.Buffer
	into    io.Writer
	depth   int
	gone    bool
	awaits  bool
	// pointers are the things elsewhere that what is written points to:
	// relationships by their IDs, notes by "note:" and theirs.
	pointers []string
}

// element is one as it begins.
type element struct {
	name       string
	prefix     string
	attributes []xml.Attr
	changed    bool
}

// value is an attribute's by its name, whatever its prefix.
func (found *element) value(name string) string {
	for _, attribute := range found.attributes {
		if attribute.Name.Local == name && attribute.Name.Space != "xmlns" {
			return attribute.Value
		}
	}
	return ""
}

// pointer is a relationship's ID by its attribute's name, which has a prefix
// where the element has an ID of its own beside it.
func (found *element) pointer(name string) string {
	for _, attribute := range found.attributes {
		if attribute.Name.Local == name && attribute.Name.Space != "" && attribute.Name.Space != "xmlns" {
			return attribute.Value
		}
	}
	return ""
}

// set gives an attribute another value, where the element has it.
func (found *element) set(name, value string) {
	for at, attribute := range found.attributes {
		if attribute.Name.Local == name && attribute.Name.Space != "xmlns" && attribute.Value != value {
			found.attributes = slices.Clone(found.attributes)
			found.attributes[at].Value, found.changed = value, true
		}
	}
}

// on says whether an on/off attribute is on.
func (found *element) on(name string) bool { return isOn(found.value(name)) }

func isOn(value string) bool { return value == "1" || value == "true" || value == "on" || value == "t" }

// without leaves attributes out.
func (found *element) without(names ...string) {
	kept := slices.DeleteFunc(slices.Clone(found.attributes), func(attribute xml.Attr) bool {
		return attribute.Name.Space != "xmlns" && slices.Contains(names, attribute.Name.Local)
	})
	if len(kept) != len(found.attributes) {
		found.attributes, found.changed = kept, true
	}
}

// only leaves out every attribute but these and the names of spaces.
func (found *element) only(names ...string) {
	kept := slices.DeleteFunc(slices.Clone(found.attributes), func(attribute xml.Attr) bool {
		space := attribute.Name.Space == "xmlns" || attribute.Name.Space == "" && attribute.Name.Local == "xmlns"
		return !space && !slices.Contains(names, attribute.Name.Local)
	})
	if len(kept) != len(found.attributes) {
		found.attributes, found.changed = kept, true
	}
}

// cutPart copies the part read from source into out by the rules, and
// answers what it points to.
func cutPart(source io.Reader, out io.Writer, rules cutRules) ([]string, error) {
	remembered := &rememberingReader{source: bufio.NewReaderSize(source, 64<<10)}
	part := &cut{rules: rules, source: remembered, decoder: xml.NewDecoder(remembered), frames: []*frame{{into: out}}}
	for {
		token, err := part.decoder.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("webcopy: a part can't be read: %w", err)
		}
		part.at = part.decoder.InputOffset()
		if err := part.take(token, remembered.upTo(part.at)); err != nil {
			return nil, err
		}
	}
	if len(part.path) > 0 {
		return nil, fmt.Errorf("%w: a part ends within %s", ErrUnsupported, part.path[len(part.path)-1])
	}
	return part.frames[0].pointers, nil
}

// scanPart reads a part for what start and text find in it, writing nothing.
func scanPart(source io.Reader, rules cutRules) error {
	_, err := cutPart(source, io.Discard, rules)
	return err
}

func (part *cut) take(token xml.Token, raw []byte) error {
	switch token := token.(type) {
	case xml.StartElement:
		if err := part.begin(token, raw); err != nil {
			return err
		}
		return part.refused
	case xml.EndElement:
		return part.finish(token, raw)
	case xml.CharData:
		if part.skipping > 0 || len(part.path) == 0 {
			return nil
		}
		if part.rules.text != nil {
			was := string(token)
			if now := part.rules.text(part, was); now != was {
				raw = []byte(escaped(now))
			}
		}
		return part.write(raw)
	case xml.ProcInst:
		if token.Target == "xml" && len(part.path) == 0 {
			return part.write(raw)
		}
	case xml.Directive:
		return fmt.Errorf("%w: a part declares a document type", ErrUnsupported)
	}
	return nil
}

func (part *cut) begin(token xml.StartElement, raw []byte) error {
	part.path = append(part.path, token.Name.Local)
	part.empty = bytes.HasSuffix(raw, []byte("/>"))
	if part.skipping > 0 {
		part.skipping++
		return nil
	}
	found := &element{name: token.Name.Local, prefix: token.Name.Space, attributes: token.Attr}
	said := keep
	if part.rules.start != nil {
		said = part.rules.start(part, found)
	}
	switch said {
	case drop:
		part.skipping = 1
		return nil
	case hold, await:
		part.frames = append(part.frames, &frame{depth: len(part.path), gone: said == await, awaits: said == await})
	}
	if found.changed {
		raw = found.tag(part.empty)
	}
	if err := part.write(raw); err != nil {
		return err
	}
	top := part.top()
	for _, attribute := range found.attributes {
		// Relationships are named by attributes with a prefix (r:id, r:embed).
		if attribute.Name.Space != "" && attribute.Name.Space != "xmlns" {
			top.pointers = append(top.pointers, attribute.Value)
		}
	}
	if said == bare && !part.empty {
		// Closed here, and all in it passed over to its own end.
		part.skipping = 1
		return part.write([]byte("</" + qualified(found.prefix, found.name) + ">"))
	}
	if said == bare {
		part.skipping = 1
	}
	return nil
}

func (part *cut) finish(token xml.EndElement, raw []byte) error {
	if len(part.path) == 0 || part.path[len(part.path)-1] != token.Name.Local {
		return fmt.Errorf("%w: a part closes %s, which isn't open", ErrUnsupported, token.Name.Local)
	}
	defer func() { part.path = part.path[:len(part.path)-1] }()
	if part.skipping > 0 {
		part.skipping--
		return nil
	}
	if part.rules.end != nil {
		part.rules.end(part, token.Name.Local)
	}
	if err := part.write(raw); err != nil {
		return err
	}
	if top := part.top(); len(part.frames) > 1 && top.depth == len(part.path) {
		part.frames = part.frames[:len(part.frames)-1]
		if top.gone {
			return nil
		}
		under := part.top()
		under.pointers = append(under.pointers, top.pointers...)
		under.gone = under.gone && !under.awaits
		return part.write(top.written.Bytes())
	}
	return nil
}

func (part *cut) top() *frame { return part.frames[len(part.frames)-1] }

// letGo leaves out the innermost element held, or takes that back.
func (part *cut) letGo(gone bool) { part.top().gone = gone && len(part.frames) > 1 }

// refuse has the whole file refused.
func (part *cut) refuse(err error) { part.refused = err }

// points notes something elsewhere that what is being written points to.
func (part *cut) points(to string) { part.top().pointers = append(part.top().pointers, to) }

// within is the name of the element the innermost one is in, up from it by
// so many.
func (part *cut) within(up int) string {
	if at := len(part.path) - 1 - up; at >= 0 {
		return part.path[at]
	}
	return ""
}

func (part *cut) write(raw []byte) error {
	top := part.top()
	if top.into != nil {
		_, err := top.into.Write(raw)
		return err
	}
	if top.written.Len()+len(raw) > heldMost {
		return ErrTooLarge
	}
	top.written.Write(raw)
	return nil
}

// tag is the element's beginning written anew.
func (found *element) tag(empty bool) []byte {
	written := strings.Builder{}
	written.WriteString("<" + qualified(found.prefix, found.name))
	for _, attribute := range found.attributes {
		written.WriteString(" " + qualified(attribute.Name.Space, attribute.Name.Local) + `="` + escaped(attribute.Value) + `"`)
	}
	if empty {
		written.WriteByte('/')
	}
	written.WriteByte('>')
	return []byte(written.String())
}

func qualified(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + ":" + name
}

func escaped(words string) string {
	written := strings.Builder{}
	_ = xml.EscapeText(&written, []byte(words))
	return written.String()
}

// rememberingReader gives the decoder its bytes one by one and keeps those
// of the token being read, so that a token is written as the file had it.
type rememberingReader struct {
	source *bufio.Reader
	kept   []byte
	from   int64
	used   int
}

func (reader *rememberingReader) ReadByte() (byte, error) {
	one, err := reader.source.ReadByte()
	if err == nil {
		if len(reader.kept) >= heldMost {
			return 0, ErrTooLarge
		}
		reader.kept = append(reader.kept, one)
	}
	return one, err
}

// Read is here for the decoder's sake, which asks for bytes one by one.
func (reader *rememberingReader) Read(into []byte) (int, error) {
	if len(into) == 0 {
		return 0, nil
	}
	one, err := reader.ReadByte()
	if err != nil {
		return 0, err
	}
	into[0] = one
	return 1, nil
}

// upTo is the bytes read since it was asked last, up to offset of the part;
// they stay as they are until the decoder reads on.
func (reader *rememberingReader) upTo(offset int64) []byte {
	if reader.used > 0 {
		left := copy(reader.kept, reader.kept[reader.used:])
		reader.kept, reader.used = reader.kept[:left], 0
	}
	count := int(offset - reader.from)
	reader.from, reader.used = offset, count
	return reader.kept[:count]
}
