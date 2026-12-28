//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"sync"

	"leafen.org/leafen/internal/signinreturn"
)

// An app's login (app_logins.go) asked for from the app's own page, around a
// place an app has in a page of the documents (web/src/lib/appLoginByShell.ts).

// AppLoginAsked is such a login: the server the page has it from, whose
// account it shows there, and what the server has the app open and wait for.
type AppLoginAsked struct {
	Server  string `json:"server"`
	User    string `json:"user"`
	Start   string `json:"start"`
	Path    string `json:"path"`
	Host    string `json:"host"`
	Expects string `json:"expects"`
}

// AppLogins goes through apps' logins for the app's own page.
type AppLogins struct {
	mu    sync.Mutex
	under map[string]*pageAppLogin
}

type pageAppLogin struct {
	ends context.CancelFunc
	tell func(signinreturn.AppLoginCame)
}

func newAppLogins() *AppLogins { return &AppLogins{under: map[string]*pageAppLogin{}} }

// Goes goes through a login by the name the page gives it, and answers what it
// came back with, "" for nothing.
func (logins *AppLogins) Goes(id string, asked AppLoginAsked) (string, error) {
	if id == "" || !atAppServer(asked.Server) {
		return "", errors.New("only a server the app is at has it go through a login")
	}
	ctx, ends := context.WithCancel(context.Background())
	mine := &pageAppLogin{ends: ends}
	logins.mu.Lock()
	logins.under[id] = mine
	logins.mu.Unlock()
	query, tell := goThroughAppLogin(ctx, asked.Server, asked.User, signinreturn.AppLogin{Start: asked.Start, Path: asked.Path, Host: asked.Host, Expects: asked.Expects})
	logins.mu.Lock()
	defer logins.mu.Unlock()
	if mine.tell = tell; ctx.Err() != nil {
		return "", nil
	}
	return query, nil
}

// Came says what came of a login: whose account and which app, or neither, and
// whether another account is connected still.
func (logins *AppLogins) Came(id, account, app string, held bool) {
	logins.mu.Lock()
	mine := logins.under[id]
	delete(logins.under, id)
	logins.mu.Unlock()
	if mine != nil && mine.tell != nil {
		mine.tell(signinreturn.AppLoginCame{Connected: app != "", Held: held, Account: account, App: app})
	}
}

// Ends gives a login up.
func (logins *AppLogins) Ends(id string) {
	logins.mu.Lock()
	mine := logins.under[id]
	delete(logins.under, id)
	logins.mu.Unlock()
	if mine != nil {
		mine.ends()
	}
}
