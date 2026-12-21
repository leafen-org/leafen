package webcopy

import (
	"math"
	"strconv"
	"strings"
)

// deck copies a presentation: the slides its show has, and the layouts and
// masters those are drawn on, for their looks and what stands on every slide.
// Notes, comments, custom shows and hidden slides are never followed.
type deck struct {
	*office
	// shown are the parts that come along by their names: slides, layouts
	// and masters.
	shown      map[string]bool
	wide, high float64
	// x and y are where the shape being copied stands, and turned says that
	// it is turned.
	x, y   float64
	turned bool
}

func (file *office) deck() error {
	made := &deck{office: file, shown: map[string]bool{}}
	relations, err := file.relations(file.main)
	if err != nil {
		return err
	}
	slides := map[string]string{}
	for _, each := range relations {
		if each.kind == "slide" && !each.outside && file.parts[each.target] != nil {
			slides[each.id] = each.target
		}
	}
	listed := []string{}
	err = file.scan(file.main, cutRules{start: func(_ *cut, found *element) verdict {
		switch found.name {
		case "sldId":
			if target := slides[found.pointer("id")]; target != "" {
				listed = append(listed, target)
			}
		case "sldSz":
			made.wide, _ = strconv.ParseFloat(found.value("cx"), 64)
			made.high, _ = strconv.ParseFloat(found.value("cy"), 64)
		}
		return keep
	}})
	if err != nil {
		return err
	}
	for _, slide := range listed {
		hidden := false
		err := file.scan(slide, cutRules{start: func(part *cut, found *element) verdict {
			if len(part.path) == 1 {
				show := found.value("show")
				hidden = show == "0" || show == "false"
			}
			return drop
		}})
		if err != nil {
			return err
		}
		if hidden {
			continue
		}
		made.shown[slide] = true
		if err := made.under(slide, "slideLayout", "slideMaster"); err != nil {
			return err
		}
	}
	if len(made.shown) == 0 {
		return ErrNothing
	}
	var comes func(string) bool
	return file.copy(file.main, part{
		told: func(_ []relation, told func(string) bool) { comes = told },
		rules: cutRules{start: func(part *cut, found *element) verdict {
			switch {
			case len(part.path) == 1:
				found.only("firstSlideNum", "rtl", "showSpecialPlsOnTitleSld", "Ignorable")
			case len(part.path) == 2 && !presentationParts[found.name], found.name == "extLst":
				return drop
			case found.name == "sldId", found.name == "sldMasterId":
				if !comes(found.pointer("id")) {
					return drop
				}
			}
			return keep
		}},
		follows: map[string]follow{"slide": made.slide, "slideMaster": made.slide, "theme": made.theme, "tableStyles": plain, "font": func(relation) (part, bool) { return part{asIs: true}, true }},
		always:  []string{"theme", "tableStyles"},
	})
}

// presentationParts are what a presentation's own part keeps.
var presentationParts = map[string]bool{"sldMasterIdLst": true, "sldIdLst": true, "sldSz": true, "notesSz": true, "embeddedFontLst": true, "defaultTextStyle": true}

// under notes what a part is drawn on as coming along, and what that is.
func (made *deck) under(name, kind string, then ...string) error {
	relations, err := made.relations(name)
	if err != nil {
		return err
	}
	for _, each := range relations {
		if each.kind != kind || each.outside || made.parts[each.target] == nil || made.shown[each.target] {
			continue
		}
		made.shown[each.target] = true
		if len(then) > 0 {
			return made.under(each.target, then[0], then[1:]...)
		}
	}
	return nil
}

func (made *deck) theme(relation) (part, bool) {
	themed, _ := plain(relation{})
	themed.follows = map[string]follow{"image": made.picture}
	return themed, true
}

// slideParts are what a slide, a layout or a master keeps: what stands on it
// and its colours, and a master's layouts and text styles. How a slide comes
// in and what moves on it isn't drawn.
var slideParts = map[string]bool{"cSld": true, "clrMapOvr": true, "clrMap": true, "sldLayoutIdLst": true, "txStyles": true}

// slide copies a slide, a layout or a master that comes along.
func (made *deck) slide(of relation) (part, bool) {
	if !made.shown[of.target] {
		return part{}, false
	}
	var comes func(string) bool
	// A layout's and a master's placeholders show where a slide's words go and
	// how they look: the words in them are on no slide.
	drawnOn := of.kind != "slide"
	placeholder, covered, shape := false, false, 0
	// Of a thing given in two forms, the one the page draws (deck_choices.go).
	forms := &choices{}
	rules := cutRules{start: func(part *cut, found *element) verdict {
		switch {
		case len(part.path) == 1:
			found.only("showMasterSp", "Ignorable", "type")
		case len(part.path) == 2 && !slideParts[found.name]:
			return drop
		}
		if said, is := forms.start(part, found); is {
			return said
		}
		switch found.name {
		case "cSld":
			found.without("name")
		case "controls", "contentPart", "snd":
			return drop
		case "sldLayoutId":
			if !comes(found.pointer("id")) {
				return drop
			}
		case "ext":
			if found.value("cx") != "" && shape > 0 && len(part.path) <= shape+3 {
				made.place(part, found)
			}
		case "off":
			made.x, _ = strconv.ParseFloat(found.value("x"), 64)
			made.y, _ = strconv.ParseFloat(found.value("y"), 64)
		case "xfrm":
			made.turned = found.value("rot") != "" && found.value("rot") != "0"
		case "sp", "pic", "graphicFrame", "cxnSp", "grpSp":
			placeholder = false
			if shape == 0 {
				shape = len(part.path)
			}
			return hold
		case "ph":
			placeholder = drawnOn
		case "tc":
			covered = found.on("hMerge") || found.on("vMerge")
		case "oleObj":
			found.only("imgW", "imgH", "showAsIcon")
		case "embed", "link":
			if part.within(1) == "oleObj" {
				return drop
			}
		}
		if said, is := extension(part, found); is {
			return said
		}
		return dropHidden(part, found, comes)
	}, text: func(part *cut, words string) string {
		if part.within(0) == "t" && (placeholder || covered) || forms.wordsLeft(part) {
			return ""
		}
		return words
	}, end: func(part *cut, name string) {
		forms.end(part, name)
		switch {
		case name == "tc":
			covered = false
		case shape == len(part.path):
			shape, placeholder = 0, false
		}
	}}
	// A film or a sound plays as it is, without what was written of it (media.go).
	pictures := func(kind string) follow {
		return func(of relation) (part, bool) {
			return part{media: true}, of.outside || strings.HasPrefix(made.typeOf(of.target), kind+"/")
		}
	}
	return part{
		rules: rules, told: func(_ []relation, told func(string) bool) { comes = told },
		follows: map[string]follow{
			"image": made.picture, "video": pictures("video"), "audio": pictures("audio"), "hyperlink": link,
			"media": func(of relation) (part, bool) {
				kind := made.typeOf(of.target)
				return part{media: true}, strings.HasPrefix(kind, "video/") || strings.HasPrefix(kind, "audio/")
			},
			"slide":       func(of relation) (part, bool) { return made.slide(relation{kind: "slide", target: of.target}) },
			"slideLayout": made.slide, "slideMaster": made.slide, "theme": made.theme, "themeOverride": plain,
			"chart": func(of relation) (part, bool) {
				return made.chart(of, func(string) (bool, func(int) bool) { return false, func(int) bool { return false } })
			},
			"diagramDrawing": made.diagram, "diagramLayout": plain,
			// A diagram's own data is named for its drawing to be found by; what it holds is drawn there.
			"diagramData": func(relation) (part, bool) {
				return part{rules: cutRules{start: func(*cut, *element) verdict { return bare }}}, true
			},
		},
		always: []string{"slideLayout", "slideMaster", "theme", "diagramDrawing"},
	}, true
}

// diagram copies a diagram as it is drawn.
func (made *deck) diagram(relation) (part, bool) {
	var comes func(string) bool
	return part{told: func(_ []relation, told func(string) bool) { comes = told }, rules: cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "extLst":
			return drop
		case "sp":
			return hold
		}
		return dropHidden(part, found, comes)
	}}, follows: map[string]follow{"image": made.picture, "hyperlink": link}}, true
}

// place lets go of what stands wholly outside the slide: no one who is shown
// the slide sees it.
func (made *deck) place(part *cut, size *element) {
	wide, _ := strconv.ParseFloat(size.value("cx"), 64)
	high, _ := strconv.ParseFloat(size.value("cy"), 64)
	if made.wide <= 0 || made.high <= 0 {
		return
	}
	left, top, right, bottom := made.x, made.y, made.x+wide, made.y+high
	if made.turned {
		// Turned about its middle, it reaches no further than its corners.
		reach := math.Hypot(wide, high) / 2
		left, right = made.x+wide/2-reach, made.x+wide/2+reach
		top, bottom = made.y+high/2-reach, made.y+high/2+reach
	}
	if right < 0 || bottom < 0 || left > made.wide || top > made.high {
		part.letGo(true)
	}
}
