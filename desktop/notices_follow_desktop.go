//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"sync"
	"time"
)

// When the menu bar asks (notices_watch_desktop.go). Each account is asked for
// on its own, so one server's answer waits for no other's: over and over, by a
// server that holds an ask till something came for the person or was read, on
// whatever device (internal/app/desktop_notice_hold.go), so the count on the
// app's icon goes with what the services' own screens say, whether the app
// has a window open or none; and every twenty seconds from an earlier server,
// which answers at once. A held ask is answered after twenty seconds with
// nothing new, so while nothing happens a server is asked as often as before.
// All are asked again as a sign-in changes, as a tab says that something was
// read or came, and as the computer wakes.

const (
	// menuBarRest is how long after a held ask is answered the next goes: what
	// comes one after another is told together.
	menuBarRest = time.Second
	// menuBarHeldLeast is how long an ask has had to be answered in before it
	// is taken as held, and let go of to ask again.
	menuBarHeldLeast = time.Second
)

// menuBarFollow is an account being asked for.
type menuBarFollow struct {
	account *menuBarAccount
	stop    context.CancelFunc
	ended   chan struct{}
}

// menuBarFollows are all of them, run's alone but for what mu guards: the
// count each has, and the one shown.
type menuBarFollows struct {
	notices *DesktopNotices
	follows map[string]*menuBarFollow

	mu     sync.Mutex
	unread map[string]int
	shown  int
	// again is over as all are asked again, and there is a next one.
	again      context.Context
	askedAgain context.CancelFunc
}

func newMenuBarFollows(n *DesktopNotices) *menuBarFollows {
	follows := &menuBarFollows{notices: n, follows: map[string]*menuBarFollow{}, unread: map[string]int{}, shown: -1}
	follows.again, follows.askedAgain = context.WithCancel(context.Background())
	return follows
}

// run follows the accounts there are, till ctx is over.
func (follows *menuBarFollows) run(ctx context.Context) {
	ticker := time.NewTicker(menuBarNoticesEvery)
	defer ticker.Stop()
	for {
		follows.look(ctx)
		follows.show()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-menuBarSignIns.changed:
			follows.askAgain()
		}
	}
}

// look starts asking for the accounts signed in now, goes on with a new
// sign-in of the same one from where the last ask got to, its workspaces read
// again, and lets go of those that left.
func (follows *menuBarFollows) look(ctx context.Context) {
	seen := map[string]bool{}
	for _, profile := range menuBarSignIns.profiles() {
		for _, kept := range keptAccounts(menuBarSignIns.secret(profile)) {
			key := quietKey(profile, kept.User.ID)
			if seen[key] || menuBarSignIns.quiet(profile, kept.User.ID) {
				continue
			}
			seen[key] = true
			account := &menuBarAccount{profile: profile, userID: kept.User.ID, token: kept.Token}
			if follow := follows.follows[key]; follow != nil {
				if follow.account.token == kept.Token {
					continue
				}
				follow.end()
				account = follow.account
				account.token, account.workspacesAt, account.walk = kept.Token, time.Time{}, workspaceWalk{}
			}
			asking, stop := context.WithCancel(ctx)
			follow := &menuBarFollow{account: account, stop: stop, ended: make(chan struct{})}
			follows.follows[key] = follow
			go func() {
				defer close(follow.ended)
				follows.follow(asking, key, account)
			}()
		}
	}
	for key, follow := range follows.follows {
		if !seen[key] {
			follow.end()
			delete(follows.follows, key)
			follows.mu.Lock()
			delete(follows.unread, key)
			follows.mu.Unlock()
			menuBarComputer.gone(key)
		}
	}
}

// end lets go of the account's ask and waits till it is.
func (follow *menuBarFollow) end() {
	follow.stop()
	<-follow.ended
}

// follow asks for an account over and over, till ctx is over.
func (follows *menuBarFollows) follow(ctx context.Context, key string, account *menuBarAccount) {
	for ctx.Err() == nil {
		asked, again := time.Now(), follows.nextAgain()
		// Not while the computer goes to sleep, nor as the app ends.
		if turn, asks := menuBarComputer.startTurn(); asks {
			follows.ask(ctx, turn, again, asked, account)
			menuBarComputer.endTurn()
			follows.mu.Lock()
			follows.unread[key] = account.unread
			follows.mu.Unlock()
			follows.show()
		}
		rest := time.Until(asked.Add(menuBarNoticesEvery))
		if account.holds {
			rest = menuBarRest
		}
		next := time.NewTimer(rest)
		select {
		case <-ctx.Done():
		case <-again.Done():
		case <-next.C:
		}
		next.Stop()
	}
}

// ask asks once: let go of as the turn is over, and, held by its server, as
// all are asked again.
func (follows *menuBarFollows) ask(ctx, turn, again context.Context, asked time.Time, account *menuBarAccount) {
	asking, letGo := context.WithCancel(ctx)
	defer letGo()
	defer context.AfterFunc(turn, letGo)()
	defer context.AfterFunc(again, func() { time.AfterFunc(time.Until(asked.Add(menuBarHeldLeast)), letGo) })()
	follows.notices.allowOnce()
	follows.notices.askAccount(asking, account, follows.notices.showsHere())
}

// nextAgain is over as all are asked again.
func (follows *menuBarFollows) nextAgain() context.Context {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	return follows.again
}

func (follows *menuBarFollows) askAgain() {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	follows.askedAgain()
	follows.again, follows.askedAgain = context.WithCancel(context.Background())
}

// show puts the count of them all on the app's icon where it changed.
func (follows *menuBarFollows) show() {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	total := 0
	for _, unread := range follows.unread {
		total += unread
	}
	if total != follows.shown && follows.notices.SetUnread(total) == nil {
		follows.shown = total
	}
}
