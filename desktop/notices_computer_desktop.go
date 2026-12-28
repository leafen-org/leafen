//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// What the menu bar tells the servers of this computer. While it asks with
// the app's mark for this computer, a server leaves this computer's browsers
// the notices the menu bar shows (notices_watch_desktop.go), and a minute
// after it stops asking pushes them again. Just before the computer sleeps
// (the Mac's sleep notice, a Windows suspend: computer_sleep_darwin.go,
// login_launch_windows.go) the app tells each server it asked so that this
// computer goes to sleep, and asks no more till it wakes: the server keeps
// those browsers left out while it sleeps, so what came meanwhile shows once,
// as the app wakes and asks, not also from the browsers' push service. As
// the app ends, or once an account's notices are no longer shown here (the
// system stopped letting the app show them, or the account signed out or was
// turned off here), it tells that server the app is away, and the browsers
// are pushed again at once. A server from before these words answers them
// not found, and goes by the minute.

const (
	computerAsleepState = "asleep"
	computerAwayState   = "away"
	// computerEndTellWait is the most the app's end waits on its telling.
	computerEndTellWait = 2 * time.Second
	// computerSleepHold is how long on the clock the menu bar holds its asks
	// after telling that the computer goes to sleep, should it hear no wake.
	computerSleepHold = 30 * time.Second
	computerStatePath = "/api/leafen/v1/account/desktop-notices/computer"
)

// markedAsk is an account the menu bar last asked with the app's mark: where
// and as whom to tell what this computer does.
type markedAsk struct {
	origin, identity, token, computer string
}

type computerTells struct {
	mu sync.Mutex
	// marked are the accounts asked with the mark, by profile and account.
	marked map[string]markedAsk
	// asleepAt is when, on the clock, the servers were told the computer
	// goes to sleep; zero while it is awake.
	asleepAt time.Time
	ending   bool
	// asking is how many of the menu bar's asks are under way, by turns
	// (startTurn), letGo ends them, and settled is closed as the last ends,
	// for one waiting on them.
	asking  int
	turns   context.Context
	letGo   context.CancelFunc
	settled chan struct{}
	endOnce sync.Once
	ended   chan struct{}
}

var menuBarComputer = &computerTells{marked: map[string]markedAsk{}, ended: make(chan struct{})}

// wallNow is the time on the clock, which goes on while the computer sleeps.
func wallNow() time.Time { return time.Now().Round(0) }

// startTurn says whether the menu bar asks now: not while the computer goes
// to sleep, nor as the app ends. One that starts ends with endTurn, and with
// the context given: a server may hold an ask, which is let go of then.
func (tells *computerTells) startTurn() (context.Context, bool) {
	tells.mu.Lock()
	defer tells.mu.Unlock()
	if tells.ending || !tells.asleepAt.IsZero() && wallNow().Sub(tells.asleepAt) < computerSleepHold {
		return nil, false
	}
	tells.asleepAt = time.Time{}
	tells.asking++
	if tells.turns == nil {
		tells.turns, tells.letGo = context.WithCancel(context.Background())
	}
	return tells.turns, true
}

// endTurns lets go of the asks under way; held under mu.
func (tells *computerTells) endTurns() {
	if tells.turns != nil {
		tells.letGo()
		tells.turns, tells.letGo = nil, nil
	}
}

func (tells *computerTells) endTurn() {
	tells.mu.Lock()
	defer tells.mu.Unlock()
	if tells.asking--; tells.asking == 0 && tells.settled != nil {
		close(tells.settled)
		tells.settled = nil
	}
}

// asked keeps how an account was asked: with the mark, or without, as the
// app can't show notifications, which tells its server the app is away.
func (tells *computerTells) asked(key string, ask markedAsk) {
	if ask.computer != "" {
		tells.mu.Lock()
		tells.marked[key] = ask
		tells.mu.Unlock()
		return
	}
	tells.gone(key)
}

// gone tells the server of an account no longer asked with the mark that
// the app is away.
func (tells *computerTells) gone(key string) {
	tells.mu.Lock()
	ask, marked := tells.marked[key]
	delete(tells.marked, key)
	tells.mu.Unlock()
	if marked {
		go tellComputers([]markedAsk{ask}, computerAwayState, menuBarAskWait)
	}
}

// sleeps tells every server asked with the mark that the computer goes to
// sleep, once the turn under way has ended, holding the menu bar's asks till
// it wakes; within wait in all. Told once a sleep.
func (tells *computerTells) sleeps(wait time.Duration) {
	deadline := time.Now().Add(wait)
	tells.mu.Lock()
	if tells.ending || !tells.asleepAt.IsZero() && wallNow().Sub(tells.asleepAt) < computerSleepHold {
		tells.mu.Unlock()
		return
	}
	tells.asleepAt = wallNow()
	tells.endTurns()
	asks := make([]markedAsk, 0, len(tells.marked))
	for _, ask := range tells.marked {
		asks = append(asks, ask)
	}
	var settled chan struct{}
	if tells.asking > 0 {
		if tells.settled == nil {
			tells.settled = make(chan struct{})
		}
		settled = tells.settled
	}
	tells.mu.Unlock()
	// An ask that reached its server after the telling would wake it again.
	if settled != nil {
		select {
		case <-settled:
		case <-time.After(time.Until(deadline) / 2):
		}
	}
	tellComputers(asks, computerAsleepState, time.Until(deadline))
}

// wakes lets the menu bar ask again at once, the computer awake.
func (tells *computerTells) wakes() {
	tells.mu.Lock()
	tells.asleepAt = time.Time{}
	tells.mu.Unlock()
	menuBarSignIns.poke()
}

// ends tells every server asked with the mark that the app is away, once,
// the menu bar asking no more, and waits for that within wait.
func (tells *computerTells) ends(wait time.Duration) {
	tells.endOnce.Do(func() {
		tells.mu.Lock()
		tells.ending = true
		tells.endTurns()
		asks := make([]markedAsk, 0, len(tells.marked))
		for _, ask := range tells.marked {
			asks = append(asks, ask)
		}
		tells.marked = map[string]markedAsk{}
		tells.mu.Unlock()
		go func() {
			tellComputers(asks, computerAwayState, computerEndTellWait)
			close(tells.ended)
		}()
	})
	select {
	case <-tells.ended:
	case <-time.After(wait):
	}
}

// tellComputers tells each server what this computer does, at once, and
// waits for their answers within wait.
func tellComputers(asks []markedAsk, state string, wait time.Duration) {
	if len(asks) == 0 || wait <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	done := make(chan struct{})
	var told sync.WaitGroup
	for _, ask := range asks {
		told.Add(1)
		go func() {
			defer told.Done()
			tellComputer(ctx, ask, state)
		}()
	}
	go func() {
		told.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// tellComputer tells one server; what it answers changes nothing here.
func tellComputer(ctx context.Context, ask markedAsk, state string) {
	body, err := json.Marshal(map[string]string{"computer": ask.computer, "state": state})
	if err != nil {
		return
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, ask.origin+computerStatePath, bytes.NewReader(body))
	if err != nil {
		return
	}
	request.Header.Set("Authorization", "Bearer "+ask.token)
	request.Header.Set("Content-Type", "application/json")
	if response, err := askServer(ask.origin, ask.identity, request); err == nil {
		response.Body.Close()
	}
}
