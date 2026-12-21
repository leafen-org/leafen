package webcopy

import (
	"archive/zip"
	"compress/flate"
	"fmt"
	"io"
	"path"
	"strings"
)

// hangul copies a Hangul document written as HWPX (KS X 6101): a zip whose
// package part names the others by their IDs — its head, the sections in
// their order, the master pages, charts and binary items. The copy holds
// the head and the sections as they read with their changes taken in, and
// what those name: no memos, hidden comments, tracked changes and who made
// them, index marks, bookmarks, a shape's description, what a field is made
// from, embedded objects and films, the document's own facts, its preview,
// scripts or history.
type hangul struct {
	*office
	// pack is the package part, items the parts it names by their IDs in its
	// order, and spine the IDs of the head and the sections.
	pack  string
	items map[string]*hangulItem
	order []string
	spine []string
	// deleting are the tracked deletions open where the copying is, and
	// fields the fields left out, by their IDs.
	deleting map[string]bool
	fields   map[string]bool
	// field is the kind of the field begun last, param the name of the
	// parameter being read, and linking whether it is where a link leads.
	field, param string
	linking      bool
	// changed says of each paragraph the copying is within whether
	// something in it was left out.
	changed []bool
	// clips are the cropped pictures of the section being copied, cutting
	// the pictures the copying is within, and cutItems the images cut by
	// their parts (hwpx_crop.go).
	clips    map[int64]*hangulClip
	cutting  []*hangulCut
	cutItems map[string]*hangulItem
}

// hangulItem is a part the package names.
type hangulItem struct {
	id, name, kind string
	// as is what kept content names it as — "section", "page", "chart",
	// "picture" or "font" — tried that it was copied as that, and kept
	// that it is in the copy.
	as          string
	tried, kept bool
	// href is where the package says it is; cut, of an image made of what a
	// crop of another shows, how.
	href string
	cut  *pictureCut
}

const (
	hangulType    = "application/hwp+zip"
	hangulPackage = "application/hwpml-package+xml"
)

// isHangul says whether a file's parts are an HWPX file's, by what its first
// part says it is.
func isHangul(allowed *allowance, parts map[string]*zip.File) bool {
	entry := parts["mimetype"]
	if entry == nil {
		return false
	}
	content, err := entry.Open()
	if err != nil {
		return false
	}
	defer content.Close()
	said, _ := io.ReadAll(io.LimitReader(allowed.reader(content), 64))
	return strings.TrimSpace(string(said)) == hangulType
}

func copyHangul(allowed *allowance, parts map[string]*zip.File, out io.Writer) (Made, error) {
	file := &hangul{office: newOffice(allowed, parts), items: map[string]*hangulItem{}, deleting: map[string]bool{}, fields: map[string]bool{},
		cutItems: map[string]*hangulItem{}}
	if err := file.readPackage(); err != nil {
		return Made{}, err
	}
	file.out = zip.NewWriter(out)
	file.out.RegisterCompressor(zip.Deflate, func(into io.Writer) (io.WriteCloser, error) { return flate.NewWriter(into, flate.BestSpeed) })
	// What it is comes first and as it is, as the format asks.
	err := storeWhole(file.out, "mimetype", []byte(hangulType))
	if err == nil && parts["version.xml"] != nil {
		err = file.cutInto("version.xml", cutRules{})
	}
	if err != nil {
		return Made{}, err
	}
	for _, id := range file.spine {
		if item := file.items[id]; item != nil && !item.tried {
			item.as = "section"
			if err := file.take(item); err != nil {
				return Made{}, err
			}
		}
	}
	// What the head and the sections name, and what that names in turn; a
	// deletion left open in the sections ends with them.
	file.deleting = map[string]bool{}
	for more := true; more; {
		more = false
		for _, id := range file.order {
			if item := file.items[id]; item.as != "" && !item.tried {
				more = true
				if err := file.take(item); err != nil {
					return Made{}, err
				}
			}
		}
	}
	if err := file.writePackage(); err != nil {
		return Made{}, err
	}
	return file.said, file.out.Close()
}

// readPackage reads what the package part names.
func (file *hangul) readPackage() error {
	file.pack = "contents/content.hpf"
	if file.parts["meta-inf/container.xml"] != nil {
		found := ""
		err := file.scan("meta-inf/container.xml", cutRules{start: func(_ *cut, each *element) verdict {
			if each.name == "rootfile" && found == "" && each.value("media-type") == hangulPackage {
				found = file.partName(each.value("full-path"), "")
			}
			return keep
		}})
		if err != nil {
			return err
		}
		if found != "" {
			file.pack = found
		}
	}
	if file.parts[file.pack] == nil {
		return fmt.Errorf("%w: it has no package part", ErrUnsupported)
	}
	return file.scan(file.pack, cutRules{start: func(_ *cut, each *element) verdict {
		switch each.name {
		case "item":
			id, name := each.value("id"), file.partName(each.value("href"), path.Dir(file.pack))
			// A part kept outside the file, where its writer had it, has no part here.
			if id != "" && name != "" && file.items[id] == nil {
				file.items[id] = &hangulItem{id: id, name: name, kind: each.value("media-type"), href: each.value("href")}
				file.order = append(file.order, id)
			}
		case "itemref":
			file.spine = append(file.spine, each.value("idref"))
		}
		return keep
	}})
}

// partName is the part an address names from the file's top, or else from
// folder; "" where the file has none by it.
func (file *hangul) partName(address, folder string) string {
	for _, each := range []string{address, path.Join(folder, address)} {
		name := strings.ToLower(path.Clean("/" + strings.ReplaceAll(each, `\`, "/")))[1:]
		if file.parts[name] != nil {
			return name
		}
	}
	return ""
}

// take copies a part kept content names, as what it is named as. A part in
// the copy already is named there again; what the copy itself is made of —
// what it is, its version, its package — is nothing else.
func (file *hangul) take(item *hangulItem) error {
	item.tried = true
	if _, done := file.written[item.name]; done {
		item.kept = true
		return nil
	}
	if item.name == file.pack || item.name == "mimetype" || item.name == "version.xml" || item.name == "meta-inf/container.xml" {
		return nil
	}
	switch item.as {
	case "section", "page":
		file.changed, file.cutting = nil, nil
		clips, err := file.clipsIn(item.name)
		if err != nil {
			return err
		}
		file.clips, item.kept = clips, true
		return file.cutInto(item.name, cutRules{start: file.start, text: file.text, end: file.end})
	case "chart":
		rules, err := file.chartRules(item.name, func(string) (bool, func(int) bool) { return false, func(int) bool { return false } })
		if err == nil {
			item.kept = true
			err = file.cutInto(item.name, rules)
		}
		return err
	case "font":
		content, err := file.open(item.name)
		if err != nil {
			return err
		}
		defer content.Close()
		into, err := file.create(item.name, "")
		if err == nil {
			item.kept = true
			_, err = io.Copy(into, content)
		}
		return err
	case "picture":
		if item.cut != nil {
			item.kept = true
			return file.copyCut(item.name, item.cut)
		}
		kind, err := file.pictureKind(item.name)
		if err != nil || !strings.HasPrefix(item.kind, "image/") {
			return err
		}
		content, err := file.open(item.name)
		if err != nil {
			return err
		}
		defer content.Close()
		item.kept = true
		return file.copyPhoto(item.name, kind, content)
	}
	return nil
}

// cutInto copies a part by rules under its own name.
func (file *hangul) cutInto(name string, rules cutRules) error {
	content, err := file.open(name)
	if err != nil {
		return err
	}
	defer content.Close()
	into, err := file.create(name, "")
	if err != nil {
		return err
	}
	if _, err := cutPart(content, into, rules); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// names notes that kept content names an item as something.
func (file *hangul) names(id, as string) {
	if item := file.items[id]; item != nil && item.as == "" {
		item.as = as
	}
}

// writePackage writes the package part anew: the parts in the copy, and of
// what the document says of itself its language alone.
func (file *hangul) writePackage() error {
	listed := map[string]bool{}
	kept := func(id string) bool { item := file.items[id]; return item != nil && item.kept && item.cut == nil }
	listing := ""
	err := file.cutInto(file.pack, cutRules{start: func(part *cut, found *element) verdict {
		if found.name == "manifest" {
			listing = found.prefix
		}
		switch {
		case len(part.path) == 2 && found.name != "metadata" && found.name != "manifest" && found.name != "spine",
			part.within(1) == "metadata" && found.name != "language" && found.name != "title":
			return drop
		case found.name == "item":
			if id := found.value("id"); !kept(id) || listed[id] {
				return drop
			}
			listed[found.value("id")] = true
			found.only("id", "href", "media-type", "isEmbeded")
		case found.name == "itemref":
			if !kept(found.value("idref")) {
				return drop
			}
		}
		return keep
	}, text: func(part *cut, words string) string {
		if part.within(0) == "title" {
			return ""
		}
		return words
	}, end: func(part *cut, name string) {
		if name != "manifest" {
			return
		}
		if err := file.cutItemsListed(part, listing); err != nil {
			part.refuse(err)
		}
	}})
	if err != nil || file.parts["meta-inf/container.xml"] == nil {
		return err
	}
	return file.cutInto("meta-inf/container.xml", cutRules{start: func(_ *cut, found *element) verdict {
		if found.name == "rootfile" && file.partName(found.value("full-path"), "") != file.pack {
			return drop
		}
		return keep
	}})
}
