package webcopy

import (
	"math"
	"path"
	"strconv"
	"strings"
)

// A Hangul document's cropped pictures are cut as an office file's are
// (crop.go). A picture says what of its image shows — its clip, in the units
// its image's size is given in — before it names the image, so a section is
// read for its cropped pictures first. One cut names an image made of what
// shows, kept as a part of its own, and says its clip and size anew.

// hangulClip is a picture of a section that crops its image: where in the
// section its clip is said, the image's item, the clip's sides and the
// image's size.
type hangulClip struct {
	at                       int64
	item                     string
	left, right, top, bottom float64
	wide, high               float64
}

// hangulCut is a picture being copied, with the image it is drawn from
// instead where its own is cut.
type hangulCut struct {
	clip *hangulClip
	made *pictureCut
	item *hangulItem
}

// clipsIn reads a section for its pictures that crop their images, by where
// each says its clip.
func (file *hangul) clipsIn(name string) (map[int64]*hangulClip, error) {
	clips := map[int64]*hangulClip{}
	open := []*hangulClip{}
	number := func(found *element, name string) float64 {
		value, _ := strconv.ParseFloat(found.value(name), 64)
		return value
	}
	err := file.scan(name, cutRules{start: func(part *cut, found *element) verdict {
		if found.name == "pic" {
			open = append(open, &hangulClip{at: -1})
			return keep
		}
		if len(open) == 0 || part.within(1) != "pic" {
			return keep
		}
		one := open[len(open)-1]
		switch found.name {
		case "imgClip":
			one.at, one.left, one.right, one.top, one.bottom = part.at, number(found, "left"), number(found, "right"), number(found, "top"), number(found, "bottom")
		case "imgDim":
			one.wide, one.high = number(found, "dimwidth"), number(found, "dimheight")
		case "img":
			one.item = found.value("binaryItemIDRef")
		}
		return keep
	}, end: func(_ *cut, name string) {
		if name != "pic" || len(open) == 0 {
			return
		}
		one := open[len(open)-1]
		open = open[:len(open)-1]
		if one.at >= 0 && one.item != "" && one.wide > 0 && one.high > 0 && one.right > one.left && one.bottom > one.top {
			clips[one.at] = one
		}
	}})
	return clips, err
}

// clipping cuts the image of the picture being copied where its clip crops
// it, and says the picture's clip, its image's size and the image anew.
func (file *hangul) clipping(part *cut, found *element) {
	if found.name == "pic" {
		file.cutting = append(file.cutting, nil)
		return
	}
	if len(file.cutting) == 0 || part.within(1) != "pic" {
		return
	}
	now := &file.cutting[len(file.cutting)-1]
	if found.name == "imgClip" {
		*now = file.cutOf(file.clips[part.at])
	}
	if *now == nil {
		return
	}
	clip, made := (*now).clip, (*now).made
	perX, perY := clip.wide/float64(made.size.X), clip.high/float64(made.size.Y)
	whole := func(value float64) string { return strconv.FormatFloat(math.Round(value), 'f', 0, 64) }
	switch found.name {
	case "imgClip":
		fromX, fromY := float64(made.box.Min.X)*perX, float64(made.box.Min.Y)*perY
		found.set("left", whole(clip.left-fromX))
		found.set("right", whole(min(clip.right-fromX, float64(made.box.Dx())*perX)))
		found.set("top", whole(clip.top-fromY))
		found.set("bottom", whole(min(clip.bottom-fromY, float64(made.box.Dy())*perY)))
	case "imgDim":
		found.set("dimwidth", whole(float64(made.box.Dx())*perX))
		found.set("dimheight", whole(float64(made.box.Dy())*perY))
	case "img":
		found.set("binaryItemIDRef", (*now).item.id)
	}
}

// cutOf is the image a clip has its picture drawn from, nil for its own.
func (file *hangul) cutOf(clip *hangulClip) *hangulCut {
	if clip == nil {
		return nil
	}
	item := file.items[clip.item]
	if item == nil || !strings.HasPrefix(item.kind, "image/") {
		return nil
	}
	made := file.cutFor(item.name, crop{clip.left / clip.wide, clip.top / clip.high, 1 - clip.right/clip.wide, 1 - clip.bottom/clip.high})
	if made == nil {
		return nil
	}
	cut := file.cutItems[made.name]
	if cut == nil {
		id := strings.TrimSuffix(made.base, path.Ext(made.base))
		for file.items[id] != nil {
			id += "-1"
		}
		cut = &hangulItem{id: id, name: made.name, kind: item.kind, href: path.Join(path.Dir(item.href), made.base), cut: made}
		file.items[id], file.cutItems[made.name] = cut, cut
		file.order = append(file.order, id)
	}
	return &hangulCut{clip: clip, made: made, item: cut}
}

// clipped ends a picture being copied.
func (file *hangul) clipped(name string) {
	if name == "pic" && len(file.cutting) > 0 {
		file.cutting = file.cutting[:len(file.cutting)-1]
	}
}

// cutItemsListed writes, into the package's list of its parts, the images
// cut that the copy keeps, as the list names its own.
func (file *hangul) cutItemsListed(part *cut, prefix string) error {
	for _, id := range file.order {
		item := file.items[id]
		if item.cut == nil || !item.kept {
			continue
		}
		written := "<" + qualified(prefix, "item") + ` id="` + escaped(item.id) + `" href="` + escaped(item.href) + `" media-type="` + escaped(item.kind) + `" isEmbeded="1"/>`
		if err := part.write([]byte(written)); err != nil {
			return err
		}
	}
	return nil
}
