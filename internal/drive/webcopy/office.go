package webcopy

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
)

// office is an Office Open XML file being copied: its parts by name, and the
// copy as it is written. Parts are found by the relationships that lead to
// them and are named in the copy as they were.
type office struct {
	allowed *allowance
	parts   map[string]*zip.File
	types   map[string]string
	endings map[string]string
	out     *zip.Writer
	// kind is the file's, by its main part: xlsx, pptx or docx.
	kind, main string
	// written are the parts in the copy by name, with their types.
	written map[string]string
	order   []string
	said    Made
	// Of the pictures cropped (crop.go): what each is, the pictures cut of
	// them by what of which, the names those have, the pictures copied whole
	// and how many pixels were read to cut them.
	facts     map[string]*pictureFacts
	cuts      map[string]*pictureCut
	made      map[string]*pictureCut
	whole     map[string]bool
	cutPixels int64
}

// relation is one part's to another, or to an address outside the file.
type relation struct {
	id, kind, target string
	outside          bool
	// raw are its type and target as the file says them.
	rawType, rawTarget string
}

// mains are the kinds of files copied, by the type of their main part. A
// file with macros is copied without them, as one that has none.
var mains = []struct{ ending, kind, plain string }{
	{"spreadsheetml.sheet.main+xml", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"},
	{"ms-excel.sheet.macroEnabled.main+xml", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"},
	{"spreadsheetml.template.main+xml", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"},
	{"wordprocessingml.document.main+xml", "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"},
	{"wordprocessingml.template.main+xml", "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"},
	{"ms-word.document.macroEnabled.main+xml", "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"},
	{"presentationml.presentation.main+xml", "pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"},
	{"presentationml.slideshow.main+xml", "pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"},
	{"presentationml.template.main+xml", "pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"},
	{"ms-powerpoint.presentation.macroEnabled.main+xml", "pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"},
}

// partsOf are an archive's parts by their names, as one whatever their case.
func partsOf(archive *zip.Reader) (map[string]*zip.File, error) {
	if len(archive.File) > entriesMost {
		return nil, ErrTooLarge
	}
	parts := map[string]*zip.File{}
	for _, entry := range archive.File {
		name := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(entry.Name, `\`, "/"), "/"))
		if strings.HasSuffix(name, "/") {
			continue
		}
		// Two parts of one name would be read as one by some and as the other by others.
		if parts[name] != nil {
			return nil, fmt.Errorf("%w: two parts are named %s", ErrUnsupported, name)
		}
		parts[name] = entry
	}
	return parts, nil
}

func openOffice(allowed *allowance, parts map[string]*zip.File, out io.Writer) (*office, error) {
	file := newOffice(allowed, parts)
	err := file.scan("[content_types].xml", cutRules{start: func(_ *cut, found *element) verdict {
		switch found.name {
		case "Default":
			file.endings[strings.ToLower(found.value("Extension"))] = found.value("ContentType")
		case "Override":
			file.types[strings.ToLower(strings.TrimPrefix(found.value("PartName"), "/"))] = found.value("ContentType")
		}
		return keep
	}})
	if err != nil {
		return nil, err
	}
	relations, err := file.relations("")
	if err != nil {
		return nil, err
	}
	for _, each := range relations {
		if each.kind == "officeDocument" && !each.outside {
			file.main = each.target
		}
	}
	for _, main := range mains {
		if strings.HasSuffix(file.typeOf(file.main), main.ending) {
			file.kind, file.types[file.main] = main.kind, main.plain
		}
	}
	if file.kind == "" {
		return nil, ErrUnsupported
	}
	file.out = zip.NewWriter(out)
	file.out.RegisterCompressor(zip.Deflate, func(into io.Writer) (io.WriteCloser, error) { return flate.NewWriter(into, flate.BestSpeed) })
	return file, nil
}

func newOffice(allowed *allowance, parts map[string]*zip.File) *office {
	return &office{allowed: allowed, parts: parts, types: map[string]string{}, endings: map[string]string{}, written: map[string]string{},
		facts: map[string]*pictureFacts{}, cuts: map[string]*pictureCut{}, made: map[string]*pictureCut{}, whole: map[string]bool{}}
}

// typeOf is a part's content type, "" for one the file doesn't say.
func (file *office) typeOf(name string) string {
	if said, ok := file.types[name]; ok {
		return said
	}
	return file.endings[strings.TrimPrefix(path.Ext(name), ".")]
}

// open reads a part, ErrUnsupported where the file has none by the name.
func (file *office) open(name string) (io.ReadCloser, error) {
	entry := file.parts[name]
	if entry == nil {
		return nil, fmt.Errorf("%w: it has no %s", ErrUnsupported, name)
	}
	content, err := entry.Open()
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{file.allowed.reader(content), content}, nil
}

func (file *office) scan(name string, rules cutRules) error {
	content, err := file.open(name)
	if err != nil {
		return err
	}
	defer content.Close()
	return scanPart(content, rules)
}

// relationsName is the part that holds a part's relationships, the file's
// own for "".
func relationsName(name string) string {
	folder, last := path.Split(name)
	return folder + "_rels/" + last + ".rels"
}

// relations are a part's, none where it has no part of them.
func (file *office) relations(name string) ([]relation, error) {
	if file.parts[relationsName(name)] == nil {
		return nil, nil
	}
	found := []relation{}
	err := file.scan(relationsName(name), cutRules{start: func(_ *cut, each *element) verdict {
		if each.name != "Relationship" {
			return keep
		}
		one := relation{id: each.value("Id"), rawType: each.value("Type"), rawTarget: each.value("Target"), outside: strings.EqualFold(each.value("TargetMode"), "External")}
		one.kind = one.rawType[strings.LastIndex(one.rawType, "/")+1:]
		if !one.outside {
			target, err := url.PathUnescape(one.rawTarget)
			if err != nil {
				target = one.rawTarget
			}
			if !strings.HasPrefix(target, "/") {
				target = "/" + path.Dir(name) + "/" + target
			}
			one.target = strings.ToLower(strings.TrimPrefix(path.Clean(target), "/"))
		}
		found = append(found, one)
		return keep
	}})
	return found, err
}

// part is how one part is copied.
type part struct {
	rules cutRules
	// follows says how the parts it points to are copied, by the kind of
	// the relationship; one of a kind not here is left behind. Those of a
	// kind in always come though nothing in the part names them.
	follows map[string]follow
	always  []string
	// named hears, once the part is copied, all that what stayed of it points to.
	named func(pointers map[string]bool)
	// asIs copies it untouched: a font. photo copies a picture as what it
	// shows (photo.go), cut as what a crop of one shows (crop.go), and media
	// a film or a sound as it plays (media.go).
	asIs  bool
	photo pictureKind
	cut   *pictureCut
	media bool
	// told hears, before the part is copied, what it points to and which of
	// them may come.
	told func(relations []relation, comes func(id string) bool)
}

// follow says how the part a relationship leads to is copied, or that it
// stays behind.
type follow func(relation) (how part, comes bool)

// copy writes a part into the copy, then those it points to.
func (file *office) copy(name string, how part) error {
	if _, done := file.written[name]; done {
		return nil
	}
	if how.cut != nil {
		return file.copyCut(name, how.cut)
	}
	relations, err := file.relations(name)
	if err != nil {
		return err
	}
	comes := map[string]part{}
	for _, each := range relations {
		if follow := how.follows[each.kind]; follow != nil && (each.outside && safeAddress(each.rawTarget) || !each.outside && file.parts[each.target] != nil) {
			if next, ok := follow(each); ok {
				comes[each.id] = next
			}
		}
	}
	told := func(id string) bool { _, ok := comes[id]; return ok }
	if how.told != nil {
		how.told(relations, told)
	}
	rules := how.rules
	crops, err := file.croppingIn(name, relations, told)
	if err != nil {
		return err
	}
	if crops != nil {
		rules = crops.around(rules)
	}
	content, err := file.open(name)
	if err != nil {
		return err
	}
	defer content.Close()
	if how.photo != notPicture {
		return file.copyPhoto(name, how.photo, content)
	}
	if how.media {
		return file.copyMedia(name, content)
	}
	into, err := file.create(name, file.typeOf(name))
	if err != nil {
		return err
	}
	if how.asIs {
		_, err = io.Copy(into, content)
		return err
	}
	pointers, err := cutPart(content, into, rules)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	cutRelations, cutHow := crops.added()
	relations = append(relations, cutRelations...)
	for id, next := range cutHow {
		comes[id] = next
	}
	named := map[string]bool{}
	for _, pointer := range pointers {
		named[pointer] = true
	}
	if how.named != nil {
		how.named(named)
	}
	stay := []relation{}
	for _, each := range relations {
		if _, ok := comes[each.id]; ok && (named[each.id] || slices.Contains(how.always, each.kind)) {
			stay = append(stay, each)
		}
	}
	if err := file.writeRelations(name, stay); err != nil {
		return err
	}
	for _, each := range stay {
		if each.outside {
			continue
		}
		if err := file.copy(each.target, comes[each.id]); err != nil {
			return err
		}
	}
	return nil
}

// safeAddress says whether an address outside the file is one for the web,
// and not a place on its writer's computer or in the file itself, which is
// said otherwise where it may be.
func safeAddress(address string) bool {
	scheme, _, found := strings.Cut(strings.ToLower(strings.TrimSpace(address)), ":")
	return found && (scheme == "http" || scheme == "https" || scheme == "mailto")
}

// create begins a part of the copy, packed. Its entry says nothing but its
// name.
func (file *office) create(name, kind string) (io.Writer, error) {
	file.written[name] = kind
	file.order = append(file.order, file.spelling(name))
	return file.out.CreateHeader(&zip.FileHeader{Name: file.spelling(name), Method: zip.Deflate})
}

// spelling is how a part is named in the copy: as the file spells it, or, of
// one made for the copy, as that was named.
func (file *office) spelling(name string) string {
	if entry := file.parts[name]; entry != nil {
		return strings.TrimPrefix(strings.ReplaceAll(entry.Name, `\`, "/"), "/")
	}
	if made := file.made[name]; made != nil {
		return made.spelled
	}
	return name
}

// writeWhole writes a part of which all is at hand: stored as it is, where
// it is packed already, else packed.
func (file *office) writeWhole(name, kind string, content []byte, stored bool) error {
	if !stored {
		into, err := file.create(name, kind)
		if err == nil {
			_, err = into.Write(content)
		}
		return err
	}
	file.written[name] = kind
	file.order = append(file.order, file.spelling(name))
	return storeWhole(file.out, file.spelling(name), content)
}

// storeWhole writes an entry stored as it is, its size and sum said before
// it: a reader that reads an archive from its start reads no stored entry
// whose size follows it.
func storeWhole(out *zip.Writer, name string, content []byte) error {
	into, err := out.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CRC32: crc32.ChecksumIEEE(content),
		CompressedSize64: uint64(len(content)), UncompressedSize64: uint64(len(content))})
	if err == nil {
		_, err = into.Write(content)
	}
	return err
}

const declaration = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

func (file *office) writeRelations(name string, relations []relation) error {
	if len(relations) == 0 {
		return nil
	}
	of := name
	if entry := file.parts[name]; entry != nil {
		of = strings.TrimPrefix(strings.ReplaceAll(entry.Name, `\`, "/"), "/")
	}
	written := strings.Builder{}
	written.WriteString(declaration + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, each := range relations {
		written.WriteString(`<Relationship Id="` + escaped(each.id) + `" Type="` + escaped(each.rawType) + `" Target="` + escaped(each.rawTarget) + `"`)
		if each.outside {
			written.WriteString(` TargetMode="External"`)
		}
		written.WriteString("/>")
	}
	written.WriteString("</Relationships>")
	into, err := file.out.CreateHeader(&zip.FileHeader{Name: relationsName(of), Method: zip.Deflate})
	if err == nil {
		_, err = io.WriteString(into, written.String())
	}
	return err
}

// close ends the copy: where its main part is, and what each part is.
func (file *office) close() error {
	main := file.parts[file.main].Name
	err := file.writeRelations("", []relation{{id: "rId1", rawTarget: strings.TrimPrefix(strings.ReplaceAll(main, `\`, "/"), "/"),
		rawType: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"}})
	if err != nil {
		return err
	}
	written, overrides := strings.Builder{}, strings.Builder{}
	written.WriteString(declaration + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`)
	// A part the file typed by its ending is typed so here too: some readers
	// look no further for a picture's.
	ended := map[string]bool{"rels": true, "xml": true}
	for _, name := range file.order {
		kind, ending := file.written[strings.ToLower(name)], strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
		switch {
		case kind == "":
		case file.types[strings.ToLower(name)] == "" && file.endings[ending] == kind && !ended[ending]:
			ended[ending] = true
			written.WriteString(`<Default Extension="` + escaped(ending) + `" ContentType="` + escaped(kind) + `"/>`)
		case file.types[strings.ToLower(name)] != "" || file.endings[ending] != kind || ending == "rels" || ending == "xml":
			overrides.WriteString(`<Override PartName="/` + escaped(name) + `" ContentType="` + escaped(kind) + `"/>`)
		}
	}
	written.WriteString(overrides.String() + "</Types>")
	into, err := file.out.CreateHeader(&zip.FileHeader{Name: "[Content_Types].xml", Method: zip.Deflate})
	if err == nil {
		_, err = io.WriteString(into, written.String())
	}
	if err != nil {
		return err
	}
	return file.out.Close()
}

// picture copies a picture a part draws, and nothing that only says it is one.
func (file *office) picture(of relation) (part, bool) {
	if !strings.HasPrefix(file.typeOf(of.target), "image/") {
		return part{}, false
	}
	kind, err := file.pictureKind(of.target)
	return part{photo: kind}, err == nil
}

// pictureKind tells how a picture is copied by how it begins.
func (file *office) pictureKind(name string) (pictureKind, error) {
	content, err := file.open(name)
	if err != nil {
		return notPicture, err
	}
	defer content.Close()
	head := make([]byte, pictureHead)
	count, err := io.ReadFull(content, head)
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		err = nil
	}
	return kindOfPicture(head[:count]), err
}

// copyPhoto writes a picture as what it shows; one that can't be read, as
// an empty part.
func (file *office) copyPhoto(name string, kind pictureKind, content io.Reader) error {
	cleaned := heldPart{}
	if err := copyPicture(kind, content, &cleaned); errors.Is(err, errPicture) {
		cleaned.Reset()
	} else if err != nil {
		return err
	}
	// A picture packed already stays so.
	entry := file.parts[name]
	return file.writeWhole(name, file.typeOf(name), cleaned.Bytes(), entry != nil && entry.Method == zip.Store)
}

// copyCut writes a picture cut of another (crop.go); one that can't be
// read, as an empty part.
func (file *office) copyCut(name string, made *pictureCut) error {
	cleaned := heldPart{}
	if err := file.cutPicture(made, &cleaned); errors.Is(err, errPicture) {
		cleaned.Reset()
	} else if err != nil {
		return err
	}
	return file.writeWhole(name, file.typeOf(made.from), cleaned.Bytes(), true)
}

// plain copies a part that holds only how things look — a theme, a table's
// styles — without what its writer's program added of its own.
func plain(relation) (part, bool) { return part{rules: cutRules{start: dropExtensions}}, true }

func dropExtensions(_ *cut, found *element) verdict {
	if found.name == "extLst" {
		return drop
	}
	return keep
}

// link is a relationship to an address, which has no part to copy.
func link(of relation) (part, bool) { return part{}, of.outside }
