//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"regexp"
	"sync/atomic"
)

// HomeGround tells the row the ground the window's own page has along its
// top, which home goes on into as a tab into its page: the page says it each
// time it changes (web/src/lib/windowTab.ts tellHomeGround), as a tab's page
// says its own (window_tab_hears.go). It is "r,g,b", or "" where none is known.
func (*Tabs) HomeGround(ctx context.Context, ground string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	if ground != "" && !homeGroundForm.MatchString(ground) {
		return errors.New("a ground is its red, green and blue")
	}
	homeGroundSaid.Store(ground)
	tellRow(homeGroundEvent, ground)
	return nil
}

// homeGroundSaid is the ground the window's own page said last, which the
// row starts from (TabsStart).
var homeGroundSaid atomic.Value

// homeGroundForm is a ground as a page says it.
var homeGroundForm = regexp.MustCompile(`^\d{1,3},\d{1,3},\d{1,3}$`)
