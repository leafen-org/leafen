package platform

import (
	"context"
	"slices"
	"strings"
)

// offByAgent marks an access an agent's install leaves off, which the agent may be told to open.
const offByAgent = "leftOff"

// askedSaid is what a package asks in words, for the question an
// administrator's agent puts to them, of the install as the agent says it: the
// lines of what it opens, what it leaves off of the accesses in one line, and
// where what the app reads could then go. A way out that reaches anyone keeps a
// line of its own whether it opens or not, as only they turn it on.
func (service *Service) askedSaid(ctx context.Context, pack Package, from source, language string, answers installAnswers) []string {
	said := []string{}
	lines, boxes, next := service.askedLines(ctx, pack, from, language, answers)
	off := slices.DeleteFunc(slices.Clone(boxes), func(box askedBox) bool { return box.Kind != boxAccess || box.Ticked })
	app, held := service.app(pack.Manifest.Slug)
	opens := next
	opens.Manifest = service.opensAlone(pack.Manifest, app, boxes)
	opens.uses = service.uses(ctx, opens.Manifest, language)
	for _, line := range lines {
		if len(off) > 0 {
			line.Items = line.opened(opens, off)
		}
		if len(line.Items) > 0 {
			said = append(said, line.words(next)...)
		}
	}
	if names := namesOff(off, next); len(names) > 0 {
		said = append(said, worded{"Left off: %s", "꺼 둠: %s"}.with(language, strings.Join(names, " · ")))
	}
	if len(off) > 0 {
		said = append(said, worded{"To turn on what is left off, tell your agent to, or do it in Server admin → Apps",
			"꺼 둔 것은 에이전트에게 켜라고 하거나 서버 관리 → 앱에서 켭니다"}.in(language))
	}
	if could := opens.couldSend(held && service.guestsOn(ctx, app)); could != "" && !from.Reviewed {
		said = append(said, could)
	}
	return said
}

// opened are a line's items as an install opens them, but for the accesses it leaves off: one opened to read alone says so.
func (line askedLine) opened(opens askedFrom, off []askedBox) []askedItem {
	if line.Kind == askedCarries {
		// Told by what is opened, once all of it is said (couldSend).
		return nil
	}
	left, items := askedRows[slices.IndexFunc(askedRows, func(row askedRow) bool { return row.kind == line.Kind })].asks(opens), []askedItem{}
	for _, item := range line.Items {
		at := slices.IndexFunc(left, func(each askedItem) bool { return each.Key == item.Key })
		shut := slices.ContainsFunc(off, func(box askedBox) bool {
			return slices.ContainsFunc(box.Lines, func(of askedLine) bool {
				return of.Kind == line.Kind && slices.ContainsFunc(of.Items, func(each askedItem) bool { return each.Key == item.Key })
			})
		})
		switch {
		case shut && at >= 0 && line.Kind == askedUses:
			item.Name, item.Does, item.Stands = left[at].Name, left[at].Does, ""
		case shut && line.Kind == askedUses, at < 0 && line.Kind == askedStandsOpen:
			// Named together (namesOff).
			continue
		case shut:
			item.Stands = offByAgent
		}
		items = append(items, item)
	}
	return items
}

// namesOff name the accesses left off that the review's boxes have names for; the others are marked in the lines that tell of them.
func namesOff(off []askedBox, from askedFrom) []string {
	names := []string{}
	for _, box := range off {
		if name, named := from.accessName(box.Door, from.language); named {
			names = append(names, name)
		}
	}
	return names
}
