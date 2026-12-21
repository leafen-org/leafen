package webcopy

import (
	"encoding/xml"
	"image"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A picture cropped where it is drawn is copied as what it shows. The file
// keeps the picture whole and says, where it draws it, how much is cut off
// each side; a reader of the copy would have the whole of it. So a use that
// crops a picture is drawn in the copy from a picture made of the part it
// shows — the pixels the crop leaves, the one that shows partly too — and
// says of that picture only the fraction of a pixel it still cuts off. A use
// that doesn't crop it is drawn from the picture as before; one no use
// draws whole isn't in the copy.
//
// Cut are PNG and JPEG pictures that stand as they are kept and are no
// larger than pixelsMost (crop_pixels.go). Any other picture a use crops —
// another kind, one drawn in its sharper SVG form or repeated as tiles — is
// copied whole, and counted (Made.Uncropped), so that the publisher hears of it.

// crop is what a use of a picture leaves out of it: the parts of its width
// and height cut off its left, top, right and bottom. Less than none is room
// added beside it, which leaves nothing out.
type crop [4]float64

func (cropped crop) cuts() bool {
	return cropped[0] > 0 || cropped[1] > 0 || cropped[2] > 0 || cropped[3] > 0
}

// pictureUse is a cropped use of a picture, as a part says it.
type pictureUse struct {
	cropped crop
	// whole is a use whose picture is copied whole however it is: a fill of
	// tiles, or a picture drawn in its SVG form.
	whole bool
}

// pictureCut is a picture made of what a crop of another shows.
type pictureCut struct {
	// name is its part in the copy, spelled as written; from is the part
	// it is cut from, of kind and size, and base its name in that folder.
	name, spelled, from, base string
	kind                      pictureKind
	size                      image.Point
	// box is what of that picture it is, in its pixels.
	box image.Rectangle
}

// left is what a crop of the picture cut from leaves out of this one.
func (made *pictureCut) left(cropped crop) crop {
	wide, high := float64(made.size.X), float64(made.size.Y)
	nowWide, nowHigh := float64(made.box.Dx()), float64(made.box.Dy())
	return crop{
		(cropped[0]*wide - float64(made.box.Min.X)) / nowWide, (cropped[1]*high - float64(made.box.Min.Y)) / nowHigh,
		(float64(made.box.Max.X) - (1-cropped[2])*wide) / nowWide, (float64(made.box.Max.Y) - (1-cropped[3])*high) / nowHigh,
	}
}

// sliver is the part of a pixel too little to be seen.
const sliver = 0.05

// cutFor is the picture a use cropping the part name is drawn from instead,
// nil where it is drawn from that part: the crop leaves out no whole pixel,
// or the picture isn't cut, and then it is counted.
func (file *office) cutFor(name string, cropped crop) *pictureCut {
	if !cropped.cuts() {
		return nil
	}
	facts := file.factsOf(name)
	if !facts.cuts {
		file.uncut(name)
		return nil
	}
	wide, high := float64(facts.size.X), float64(facts.size.Y)
	// The pixels that show, those that show in part among them; of one a
	// crop written in a coarser unit leaves the least sliver, none.
	box := image.Rect(int(math.Floor(max(cropped[0], 0)*wide+sliver)), int(math.Floor(max(cropped[1], 0)*high+sliver)),
		int(math.Ceil((1-max(cropped[2], 0))*wide-sliver)), int(math.Ceil((1-max(cropped[3], 0))*high-sliver))).Intersect(image.Rectangle{Max: facts.size})
	if box.Empty() || box == (image.Rectangle{Max: facts.size}) {
		return nil
	}
	key := name + "\n" + box.String()
	if made := file.cuts[key]; made != nil {
		return made
	}
	if file.cutPixels += int64(facts.size.X) * int64(facts.size.Y); file.cutPixels > cutPixelsMost {
		file.uncut(name)
		return nil
	}
	made := &pictureCut{from: name, kind: facts.kind, size: facts.size, box: box}
	made.name, made.spelled, made.base = file.freeName(name)
	file.cuts[key], file.made[made.name] = made, made
	return made
}

// uncut counts a picture copied whole though a use crops it.
func (file *office) uncut(name string) {
	if !file.whole[name] {
		file.whole[name] = true
		file.said.Uncropped++
	}
}

// plainName is a name a picture made is given its own of, one no reader
// needs to escape or unescape; another is named for what it is.
var plainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// freeName is a name beside the part name that no part of the file or the
// copy has: as it is kept, as it is spelled, and in its folder.
func (file *office) freeName(name string) (kept, spelled, base string) {
	spelledFrom := name
	if entry := file.parts[name]; entry != nil {
		spelledFrom = strings.TrimPrefix(strings.ReplaceAll(entry.Name, `\`, "/"), "/")
	}
	folder, ending := path.Dir(spelledFrom), path.Ext(spelledFrom)
	stem := strings.TrimSuffix(path.Base(spelledFrom), ending)
	if !plainName.MatchString(stem) {
		stem = "picture"
	}
	if !plainName.MatchString(strings.TrimPrefix(ending, ".")) {
		ending = ""
	}
	for count := 1; ; count++ {
		base = stem + "-" + strconv.Itoa(count) + ending
		spelled = path.Join(folder, base)
		if kept = strings.ToLower(spelled); file.parts[kept] == nil && file.made[kept] == nil {
			return kept, spelled, base
		}
	}
}

// cropping is what copying one part does to the pictures it crops.
type cropping struct {
	file *office
	// uses are the part's cropped uses of pictures, by where in the part
	// each is said: a DrawingML picture by its blip, a VML one by its own.
	uses map[int64]pictureUse
	// relations are the part's by their IDs, and comes says which of them
	// come along.
	relations map[string]relation
	comes     func(id string) bool
	// made are the relationships the part has in the copy to pictures cut,
	// by the parts they lead to, and how those are copied by their IDs.
	made map[string]relation
	how  map[string]part
	// cut is the picture the fill being copied is drawn from, and left what
	// the fill still crops of it.
	cut  *pictureCut
	left crop
}

// croppingIn reads a part for the pictures it crops; nil where it crops none.
func (file *office) croppingIn(name string, relations []relation, comes func(id string) bool) (*cropping, error) {
	pictures := false
	byID := map[string]relation{}
	for _, each := range relations {
		byID[each.id] = each
		pictures = pictures || each.kind == "image" && comes(each.id)
	}
	if !pictures {
		return nil, nil
	}
	uses := map[int64]pictureUse{}
	var at int64
	fill := pictureUse{}
	err := file.scan(name, cutRules{start: func(part *cut, found *element) verdict {
		switch {
		case found.name == "blipFill":
			at, fill = -1, pictureUse{}
		case found.name == "blip" && part.within(1) == "blipFill":
			at = part.at
		case found.name == "srcRect" && part.within(1) == "blipFill":
			fill.cropped = rectangleOf(found)
		case found.name == "tile" && part.within(1) == "blipFill", found.name == "svgBlip":
			fill.whole = true
		case found.name == "imagedata":
			if cropped, ok := vmlCrop(found); ok && cropped.cuts() {
				uses[part.at] = pictureUse{cropped: cropped}
			}
		}
		return keep
	}, end: func(_ *cut, name string) {
		if name == "blipFill" && at >= 0 && fill.cropped.cuts() {
			uses[at] = fill
		}
	}})
	if err != nil || len(uses) == 0 {
		return nil, err
	}
	return &cropping{file: file, uses: uses, relations: byID, comes: comes, made: map[string]relation{}, how: map[string]part{}}, nil
}

// around has rules copy the part with its cropped pictures cut.
func (crops *cropping) around(rules cutRules) cutRules {
	start, end := rules.start, rules.end
	rules.start = func(part *cut, found *element) verdict {
		said := keep
		if start != nil {
			said = start(part, found)
		}
		if said != drop {
			crops.change(part, found)
		}
		return said
	}
	rules.end = func(part *cut, name string) {
		if end != nil {
			end(part, name)
		}
		if name == "blipFill" {
			crops.cut = nil
		}
	}
	return rules
}

func (crops *cropping) change(part *cut, found *element) {
	switch {
	case found.name == "blipFill":
		crops.cut = nil
	case found.name == "blip" && part.within(1) == "blipFill":
		if use, ok := crops.uses[part.at]; ok {
			crops.cut = crops.swap(found, "embed", use)
			if crops.cut != nil {
				crops.left = crops.cut.left(use.cropped)
			}
		}
	case found.name == "srcRect" && part.within(1) == "blipFill" && crops.cut != nil:
		for at, side := range []string{"l", "t", "r", "b"} {
			found.put(side, fractionOf(crops.left[at], 100000, ""))
		}
	case found.name == "imagedata":
		if use, ok := crops.uses[part.at]; ok {
			if made := crops.swap(found, "id", use); made != nil {
				left := made.left(use.cropped)
				for at, side := range []string{"cropleft", "croptop", "cropright", "cropbottom"} {
					found.put(side, fractionOf(left[at], 65536, "f"))
				}
			}
		}
	}
}

// swap has an element that draws a cropped picture draw the picture cut of
// it instead, and answers that picture; nil where it draws the one it did.
func (crops *cropping) swap(found *element, pointer string, use pictureUse) *pictureCut {
	id := found.pointer(pointer)
	of, ok := crops.relations[id]
	if !ok || of.kind != "image" || of.outside || !crops.comes(id) {
		return nil
	}
	if use.whole {
		if use.cropped.cuts() {
			crops.file.uncut(of.target)
		}
		return nil
	}
	made := crops.file.cutFor(of.target, use.cropped)
	if made == nil {
		return nil
	}
	to, ok := crops.made[made.name]
	if !ok {
		to = relation{id: crops.freeID(), kind: of.kind, target: made.name, rawType: of.rawType, rawTarget: path.Join(path.Dir(of.rawTarget), made.base)}
		crops.made[made.name], crops.how[to.id] = to, part{photo: made.kind, cut: made}
	}
	found.setPointer(pointer, to.id)
	return made
}

// freeID is a relationship ID the part has none by.
func (crops *cropping) freeID() string {
	for count := len(crops.made) + 1; ; count++ {
		id := "rIdPicture" + strconv.Itoa(count)
		if _, taken := crops.relations[id]; !taken && crops.how[id].cut == nil {
			return id
		}
	}
}

// added are the relationships to pictures cut, and how those are copied.
func (crops *cropping) added() ([]relation, map[string]part) {
	if crops == nil {
		return nil, nil
	}
	added := make([]relation, 0, len(crops.made))
	for _, each := range crops.made {
		added = append(added, each)
	}
	return added, crops.how
}

// rectangleOf is the crop a DrawingML srcRect says, in thousandths of a percent.
func rectangleOf(found *element) crop {
	cropped := crop{}
	for at, side := range []string{"l", "t", "r", "b"} {
		if value, err := strconv.ParseFloat(found.value(side), 64); err == nil && !math.IsInf(value, 0) && !math.IsNaN(value) {
			cropped[at] = value / 100000
		}
	}
	return cropped
}

// vmlCrop is the crop a VML picture says: fractions, or sixty-five
// thousand five hundred and thirty-sixths written with an f.
func vmlCrop(found *element) (crop, bool) {
	cropped, said := crop{}, false
	for at, side := range []string{"cropleft", "croptop", "cropright", "cropbottom"} {
		words := strings.TrimSpace(found.value(side))
		if words == "" {
			continue
		}
		scale := 1.0
		if strings.HasSuffix(words, "f") {
			words, scale = strings.TrimSuffix(words, "f"), 65536
		}
		if value, err := strconv.ParseFloat(words, 64); err == nil && !math.IsInf(value, 0) && !math.IsNaN(value) {
			cropped[at], said = value/scale, true
		}
	}
	return cropped, said
}

// fractionOf writes a fraction in a unit, "" for none.
func fractionOf(fraction, unit float64, suffix string) string {
	if written := math.Round(fraction * unit); written != 0 {
		return strconv.FormatFloat(written, 'f', 0, 64) + suffix
	}
	return ""
}

// put gives an attribute with no prefix a value, adding it where the
// element hasn't it; "" leaves it out.
func (found *element) put(name, value string) {
	for at, attribute := range found.attributes {
		if attribute.Name.Space == "" && attribute.Name.Local == name {
			if value == "" {
				found.without(name)
			} else if attribute.Value != value {
				found.attributes = slices.Clone(found.attributes)
				found.attributes[at].Value, found.changed = value, true
			}
			return
		}
	}
	if value != "" {
		found.attributes = append(slices.Clip(found.attributes), xml.Attr{Name: xml.Name{Local: name}, Value: value})
		found.changed = true
	}
}

// setPointer gives the attribute a relationship is named by another ID.
func (found *element) setPointer(name, id string) {
	for at, attribute := range found.attributes {
		if attribute.Name.Local == name && attribute.Name.Space != "" && attribute.Name.Space != "xmlns" {
			found.attributes = slices.Clone(found.attributes)
			found.attributes[at].Value, found.changed = id, true
		}
	}
}
