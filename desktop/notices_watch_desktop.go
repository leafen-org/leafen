//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The menu bar's notices. The app may show no pages, so no window asks for the
// person's notices: while the app runs, with a window open or none, the menu
// bar asks every server the app keeps a sign-in for — the app's own and
// those beside it, each account signed in there — what came since it last
// asked (notices_fetch.go), the pages' and every other service's — a
// messenger's direct message, a drive's share, an installed app's notice —
// alike, every twenty seconds and as soon as a sign-in
// changes, shows each as the system's notification and keeps the unread
// count of them all on the app's icon. Its first ask of an account only
// learns where to start: what came before the app started stays in the
// inbox. While the app can show them — the system lets it, and its last
// notification went up — each ask names the app's mark for this computer on
// that server, so the server sends this computer's browsers no push of what
// the menu bar shows (notices_sign_ins_desktop.go); while it can't, it asks
// without the mark, and the browsers' pushes come as ever (a notification
// turned off for the app had left that computer with none anywhere).

const (
	menuBarNoticesEvery = 20 * time.Second
	// The person's workspaces on a server are read again this often.
	menuBarWorkspacesEvery = 10 * time.Minute
	menuBarAskWait         = 25 * time.Second
)

// menuBarAccount is one account on one server the menu bar asks for.
type menuBarAccount struct {
	profile, userID, token string
	workspaces             []string
	// services says the server gives the other services' notices too.
	services     bool
	workspacesAt time.Time
	// walk is where a read of an earlier server's start for the workspaces
	// got to (bootstrapWorkspaces).
	walk workspaceWalk
	// through is where the next ask goes on from; 0 before the first.
	through int64
	unread  int
}

// keptAccount is a sign-in as the window keeps it (authSessionStore.ts):
// the account used last, with the others signed in there beside it.
type keptAccount struct {
	Token string `json:"token"`
	User  struct {
		ID string `json:"id"`
	} `json:"user"`
	OtherSessions []keptAccount `json:"otherSessions"`
}

func keptAccounts(secret string) []keptAccount {
	kept := keptAccount{}
	if json.Unmarshal([]byte(secret), &kept) != nil {
		return nil
	}
	accounts := []keptAccount{}
	for _, one := range append([]keptAccount{kept}, kept.OtherSessions...) {
		if one.Token != "" && one.User.ID != "" {
			accounts = append(accounts, one)
		}
	}
	return accounts
}

// ServiceStartup starts the menu bar's asking once the app runs, when the
// system's notification and badge services are up, and has it hear the
// computer sleep and wake (notices_computer_desktop.go).
func (n *DesktopNotices) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	application.Get().Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		n.startOnce.Do(func() {
			n.showUnreadOnWindows()
			watchComputerSleep()
			go n.askFromMenuBar(ctx)
		})
	})
	application.Get().Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) {
		menuBarComputer.wakes()
	})
	return nil
}

// ServiceShutdown tells the servers the menu bar asked that the app is away
// as it ends, so this computer's browsers are pushed again at once.
func (n *DesktopNotices) ServiceShutdown() error {
	menuBarComputer.ends(computerEndTellWait)
	return nil
}

func (n *DesktopNotices) askFromMenuBar(ctx context.Context) {
	accounts := map[string]*menuBarAccount{}
	ticker := time.NewTicker(menuBarNoticesEvery)
	defer ticker.Stop()
	shownUnread := -1
	for {
		// Not while the computer goes to sleep, nor as the app ends.
		if menuBarComputer.startTurn() {
			total := n.menuBarTurn(ctx, accounts)
			menuBarComputer.endTurn()
			if total != shownUnread {
				if n.SetUnread(total) == nil {
					shownUnread = total
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-menuBarSignIns.changed:
		}
	}
}

// menuBarTurn asks every account at once and answers their unread count.
func (n *DesktopNotices) menuBarTurn(ctx context.Context, accounts map[string]*menuBarAccount) int {
	seen := map[string]bool{}
	turn := []*menuBarAccount{}
	for _, profile := range menuBarSignIns.profiles() {
		for _, kept := range keptAccounts(menuBarSignIns.secret(profile)) {
			key := profile + " " + kept.User.ID
			if seen[key] || menuBarSignIns.quiet(profile, kept.User.ID) {
				continue
			}
			seen[key] = true
			account := accounts[key]
			if account == nil {
				account = &menuBarAccount{profile: profile, userID: kept.User.ID}
				accounts[key] = account
			}
			// A new sign-in of the same account goes on from where the last
			// ask got to, its workspaces read again.
			if account.token != kept.Token {
				account.token, account.workspacesAt, account.walk = kept.Token, time.Time{}, workspaceWalk{}
			}
			turn = append(turn, account)
		}
	}
	for key := range accounts {
		if !seen[key] {
			delete(accounts, key)
			menuBarComputer.gone(key)
		}
	}
	showsHere := false
	if len(turn) > 0 {
		n.allowOnce()
		showsHere = n.showsHere()
	}
	var wait sync.WaitGroup
	for _, account := range turn {
		wait.Add(1)
		go func() {
			defer wait.Done()
			n.askAccount(ctx, account, showsHere)
		}()
	}
	wait.Wait()
	total := 0
	for _, account := range turn {
		total += account.unread
	}
	return total
}

// allowOnce asks the system once in the app's run to let it show
// notifications: macOS asks the person the first time only.
func (n *DesktopNotices) allowOnce() {
	n.allowAsked.Do(func() {
		if allowed, _ := n.Allowed(); !allowed {
			_, _ = n.Allow()
		}
	})
}

// menuBarOrigin is where a profile's server is asked: where the window says it
// is reached now (server_addresses_desktop.go), the app's own at its address
// here while it runs.
func menuBarOrigin(profile string) string {
	if profile != localProfile {
		origin, err := profileOrigin(profile)
		if err != nil {
			return ""
		}
		return menuBarSignIns.addresses(origin).Now
	}
	desktopBackground.mu.Lock()
	local := desktopBackground.local
	desktopBackground.mu.Unlock()
	if local == nil {
		return ""
	}
	ready, err, address, _ := local.current()
	select {
	case <-ready:
	default:
		return ""
	}
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(address, "/")
}

// showsHere says whether the app shows notifications on this computer now:
// the system lets it (read each turn, as the person may change it any time)
// and the last one it sent went up.
func (n *DesktopNotices) showsHere() bool {
	allowed, err := n.Allowed()
	return err == nil && allowed && systemShowsAppNotices() && !n.showFailing.Load()
}

// askAccount asks an account's server for what is new; showsHere names the
// app's mark for this computer with it. The person's workspaces are read
// again now and then, in a wait of their own: a read that doesn't get
// through leaves the account the list it had, which its notices are still
// asked for.
func (n *DesktopNotices) askAccount(ctx context.Context, account *menuBarAccount, showsHere bool) {
	origin := menuBarOrigin(account.profile)
	if origin == "" {
		return
	}
	identity := menuBarSignIns.identity(origin)
	if len(account.workspaces) == 0 || time.Since(account.workspacesAt) > menuBarWorkspacesEvery {
		reading, cancel := context.WithTimeout(ctx, menuBarAskWait)
		workspaces, services, err := personWorkspaces(reading, origin, identity, account)
		cancel()
		if errors.Is(err, errSignedOut) || errors.Is(err, errServerMoved) {
			tellServerGoesOn(ctx, account.profile, origin, identity)
			return
		}
		if err == nil {
			account.workspaces, account.services, account.workspacesAt = workspaces, services, time.Now()
		}
	}
	if len(account.workspaces) == 0 && !account.services {
		account.unread = 0
		return
	}
	ctx, cancel := context.WithTimeout(ctx, menuBarAskWait)
	defer cancel()
	computer := ""
	if showsHere {
		computer = menuBarSignIns.computerMark(account.profile)
	}
	menuBarComputer.asked(quietKey(account.profile, account.userID), markedAsk{
		origin: origin, identity: identity, token: account.token, computer: computer,
	})
	answer, err := fetchNotices(ctx, noticeWatch{
		Profile: origin, Workspaces: account.workspaces, Through: account.through, Identity: identity, Computer: computer,
		Services: account.services,
	}, account.token)
	if err != nil {
		if unreached := (*url.Error)(nil); !errors.As(err, &unreached) {
			tellServerGoesOn(ctx, account.profile, origin, identity)
		}
		return
	}
	starting := account.through == 0
	account.through, account.unread = answer.Through, answer.UnreadCount
	if starting {
		return
	}
	for _, notice := range answer.Notices {
		_ = n.show(notice, account.profile, account.userID, origin+notice.URL)
	}
}

// personWorkspaces are the person's workspaces on a server, the ones they
// are a guest in too, as the server lists them for the menu bar: by ID alone,
// no page read, whether or not it shares its lists with other servers; and
// whether it gives the other services' notices too. A server from before
// that list is read as its workspace switcher lists them, or, where its
// administrator turned those lists off, as the app's start reads it
// (bootstrapWorkspaces), the pages' notices alone. A list read only in part
// is no answer: the account keeps the list it had.
func personWorkspaces(ctx context.Context, origin, identity string, account *menuBarAccount) ([]string, bool, error) {
	listed := struct {
		Workspaces []string `json:"workspaces"`
		Services   bool     `json:"services"`
	}{}
	err := askJSON(ctx, origin, identity, account.token, "/api/leafen/v1/account/desktop-notices/workspaces", &listed)
	if err == nil {
		workspaces := []string{}
		for _, id := range listed.Workspaces {
			if id != "" {
				workspaces = append(workspaces, id)
			}
		}
		return workspaces, listed.Services, nil
	}
	if answered := errAnswered(0); !errors.As(err, &answered) || answered != http.StatusNotFound {
		return nil, false, err
	}
	answer := struct {
		Workspaces []struct {
			ID string `json:"id"`
		} `json:"workspaces"`
	}{}
	err = askJSON(ctx, origin, identity, account.token, "/api/leafen/v1/switcher/list", &answer)
	if err != nil && !errors.Is(err, errSignedOut) && !errors.Is(err, errServerMoved) {
		workspaces, err := bootstrapWorkspaces(ctx, origin, identity, account.token, &account.walk)
		return workspaces, false, err
	}
	if err != nil {
		return nil, false, err
	}
	workspaces := []string{}
	for _, workspace := range answer.Workspaces {
		if workspace.ID != "" {
			workspaces = append(workspaces, workspace.ID)
		}
	}
	return workspaces, false, nil
}

// bootstrapPagesPerAsk is how many pages each read of /bootstrap goes
// through on its way: its workspaces come in windows first, the person's
// pages next, then the ones shared with them with the workspaces they are a
// guest in.
const bootstrapPagesPerAsk = 500

// workspaceWalk is where a walk of /bootstrap got to and what it found.
type workspaceWalk struct {
	cursor string
	seen   map[string]bool
	found  []string
}

// bootstrapWorkspaces reads the person's workspaces as the app's start does:
// /bootstrap window after window to its end, as its first window holds a
// hundred workspaces and none the person is a guest in (the count on the
// icon had left those out without a word). That start goes through every
// page the person sees on its way, which may take longer than an ask's
// wait: a walk cut short there keeps its place, and the next turn goes on
// from it rather than from the start. One the server turned away starts
// again.
func bootstrapWorkspaces(ctx context.Context, origin, identity, token string, walk *workspaceWalk) ([]string, error) {
	if walk.seen == nil {
		*walk = workspaceWalk{seen: map[string]bool{}, found: []string{}}
	}
	for {
		path := "/api/leafen/v1/bootstrap?workspaceLimit=100&pageLimit=" + strconv.Itoa(bootstrapPagesPerAsk)
		if walk.cursor != "" {
			path += "&cursor=" + url.QueryEscape(walk.cursor)
		}
		answer := struct {
			Workspaces []struct {
				ID string `json:"id"`
			} `json:"workspaces"`
			NextCursor *string `json:"nextCursor"`
			HasMore    bool    `json:"hasMore"`
		}{}
		if err := askJSON(ctx, origin, identity, token, path, &answer); err != nil {
			if answered := errAnswered(0); errors.As(err, &answered) {
				*walk = workspaceWalk{}
			}
			return nil, err
		}
		for _, workspace := range answer.Workspaces {
			if workspace.ID != "" && !walk.seen[workspace.ID] {
				walk.seen[workspace.ID] = true
				walk.found = append(walk.found, workspace.ID)
			}
		}
		if !answer.HasMore || answer.NextCursor == nil || *answer.NextCursor == "" || *answer.NextCursor == walk.cursor {
			workspaces := walk.found
			*walk = workspaceWalk{}
			return workspaces, nil
		}
		walk.cursor = *answer.NextCursor
	}
}

// errAnswered is a server's answer other than OK or a sign-in it no longer takes.
type errAnswered int

func (status errAnswered) Error() string {
	return "the server answered " + strconv.Itoa(int(status)) + " " + http.StatusText(int(status))
}

func askJSON(ctx context.Context, origin, identity, token, path string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := askServer(origin, identity, request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if sentOnTo(response, origin) != "" {
		return errServerMoved
	}
	if response.StatusCode == http.StatusUnauthorized {
		return errSignedOut
	}
	if response.StatusCode != http.StatusOK {
		return errAnswered(response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(into)
}

// noticePageAddress is a notice's page on its server with the app's mark
// for this computer, so the browser it opens in leaves the notices the
// menu bar shows to it.
func noticePageAddress(profile, address string) string {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	if mark := menuBarSignIns.computerMark(profile); mark != "" {
		query := parsed.Query()
		query.Set("leafenComputer", mark)
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}
