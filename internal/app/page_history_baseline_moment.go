package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageHistoryBaselineMoment is when a page's first version stands. A page's
// history begins with the change that first needs it, the version keeping
// the page as it stood before that change: a database page made through a
// view or a connection's graph change keeps none until a value, its icon or
// its body first changes. When that change comes more than
// pageHistoryMadeWithin after the page was made and nothing has written the
// page's record since its making, the page has stood as it was made all
// along, so the version stands at its making: the history shows the making
// and the change apart, each in its own entry — a row made and a value of
// it changed over a minute later show the making, its title and body on
// the tint, then the value alone, outlined, "1 / 1";
// and the page's changes list its making (withPageHistoryMaking). A page
// written since its making, or one whose history begins within the minute,
// keeps the moment of the change.
func pageHistoryBaselineMoment(app core.App, page *core.Record) int64 {
	now := pageHistoryMoment(app)
	created := page.GetDateTime("created").Time()
	if created.IsZero() || !page.GetDateTime("updated").Time().Equal(created) {
		return now
	}
	if time.UnixMilli(now).Sub(created) <= pageHistoryMadeWithin {
		return now
	}
	return created.UnixMilli()
}
