package signing

import "fmt"

// The trail's pages are A4.
const (
	paperWidth  = 595.28
	paperHeight = 841.89
	paperSide   = 56.0
	paperRoom   = paperWidth - 2*paperSide
	whenWidth   = 170.0
)

// trailPage is a page of the trail being written, and how far down it is.
type trailPage struct {
	sheet
	y float64
}

// Pages lays the trail out on as many pages as it takes.
func (trail Trail) Pages() []Page {
	var pages []*trailPage
	open := func() *trailPage {
		page := &trailPage{y: paperSide}
		pages = append(pages, page)
		return page
	}
	page := open()
	page.y += 20
	page.text(trail.Title, nil, paperSide, page.y, 20, paperRoom, &ink)
	page.y += 30
	for _, fact := range trail.Facts {
		page.text(fact.Name, nil, paperSide, page.y, 9, 90, &quiet)
		page.text(fact.Text, fact.Picture, paperSide+96, page.y, 10, paperRoom-96, &ink)
		page.y += 17
	}
	page.y += 6
	for _, step := range trail.Steps {
		if tall := 48 + 13*float64(len(step.More)); page.y+tall > paperHeight-paperSide-24 {
			page = open()
		}
		page.rule()
		page.y += 22
		page.text(step.What, nil, paperSide, page.y, 11, paperRoom-whenWidth, &ink)
		page.text(step.When, nil, paperWidth-paperSide-whenWidth, page.y, 9, whenWidth, &quiet)
		page.y += 16
		page.text(step.Who, step.Picture, paperSide, page.y, 10, paperRoom-whenWidth, &ink)
		for _, more := range step.More {
			page.y += 13
			page.text(more, nil, paperSide, page.y, 9, paperRoom-whenWidth, &quiet)
		}
		page.y += 10
	}
	laid := make([]Page, len(pages))
	for at, each := range pages {
		foot := trail.Foot
		if len(pages) > 1 {
			foot = fmt.Sprintf("%s   %d / %d", foot, at+1, len(pages))
		}
		each.text(foot, nil, paperSide, paperHeight-paperSide+12, 8, paperRoom, &quiet)
		laid[at] = Page{Size: Size{paperWidth, paperHeight}, Paths: each.paths, Pictures: each.pictures}
	}
	return laid
}

func (page *trailPage) rule() {
	line := Colour{0.85, 0.85, 0.87}
	page.paths = append(page.paths, Path{Steps: []Step{{Move: true, Spots: []Spot{{paperSide, page.y}}}, {Spots: []Spot{{paperWidth - paperSide, page.y}}}},
		Line: &line, Width: 0.6})
}
