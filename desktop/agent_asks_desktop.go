//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/app"
)

// An agent's request to connect to this computer's own Leafen is answered in
// the app's window. The pages of that server ask it themselves, over the
// screen they draw (web/src/components/mcp/LocalAgentRequests.tsx): home, and
// each of them in a tab. Over anything else the window shows — a service's
// page or an installed app's, which reach nothing of the app's, or another
// server's — the app asks it in the same words: nobody saw it there, while
// the agent's page in the browser sent them to this window for it. A request
// is asked about so once, and not once a page has shown it.

const (
	// agentLooksEvery is how often it is seen what the window shows while a request waits.
	agentLooksEvery = time.Second
	// agentAfterWriting is how long after the person wrote in the page shown the question waits, as the pages' own windows
	// do (web/src/lib/typingHold.ts): over someone writing, it would take their next keys.
	agentAfterWriting = 5 * time.Second
)

// agentAsked holds one question at a time.
var agentAsked sync.Mutex

// agentsWaiting are the requests that wait, and what came of each in the
// window: shown, a page has it on its screen; later, the person put it off,
// here or in a page.
var agentsWaiting = struct {
	mu    sync.Mutex
	stand map[string]*agentStands
}{stand: map[string]*agentStands{}}

type agentStands struct{ shown, later bool }

// agentsLaterEvent tells the pages which requests the person put off, each
// time one is: asked about in one tab, it isn't in the next
// (web/src/lib/windowTab.ts followAgentsLater).
const agentsLaterEvent = "leafen:agents-later"

// askAboutAgent asks the person about a request as it comes, till it is
// asked, answered or runs out.
func askAboutAgent(agent app.WaitingAgent) {
	agentsWaiting.mu.Lock()
	agentsWaiting.stand[agent.Request] = &agentStands{}
	agentsWaiting.mu.Unlock()
	go func() {
		for asked := false; agent.Waits(); time.Sleep(agentLooksEvery) {
			asked = asked || agentSeen(agent.Request) || askOverTab(agent)
		}
		agentsWaiting.mu.Lock()
		delete(agentsWaiting.stand, agent.Request)
		agentsWaiting.mu.Unlock()
	}()
}

func agentSeen(request string) bool {
	agentsWaiting.mu.Lock()
	defer agentsWaiting.mu.Unlock()
	stands := agentsWaiting.stand[request]
	return stands != nil && (stands.shown || stands.later)
}

// AgentShown hears that one of the pages shows a request.
func (*Tabs) AgentShown(ctx context.Context, request string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	agentsWaiting.mu.Lock()
	defer agentsWaiting.mu.Unlock()
	if stands := agentsWaiting.stand[request]; stands != nil {
		stands.shown = true
	}
	return nil
}

// AgentLater hears that the person put a request off in one of the pages.
func (*Tabs) AgentLater(ctx context.Context, request string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	agentLater(request)
	return nil
}

func agentLater(request string) {
	agentsWaiting.mu.Lock()
	if stands := agentsWaiting.stand[request]; stands != nil {
		stands.later = true
	}
	agentsWaiting.mu.Unlock()
	tellPages(agentsLaterEvent, agentsPutOff())
}

func agentsPutOff() []string {
	agentsWaiting.mu.Lock()
	defer agentsWaiting.mu.Unlock()
	requests := []string{}
	for request, stands := range agentsWaiting.stand {
		if stands.later {
			requests = append(requests, request)
		}
	}
	return requests
}

// AgentsLater gives a page that starts the requests put off before it.
func (*Tabs) AgentsLater(ctx context.Context) ([]string, error) {
	if _, err := tabsWindow(ctx); err != nil {
		return nil, err
	}
	return agentsPutOff(), nil
}

// askOverTab asks over the tab shown where its page doesn't, and says whether
// it did: yes opens the consent screen in a tab, and later leaves the request
// waiting, for the start screen to ask as the person next comes to it.
func askOverTab(agent app.WaitingAgent) bool {
	agentAsked.Lock()
	defer agentAsked.Unlock()
	window := links.appWindow()
	if window == nil || !window.IsVisible() || window.IsMinimised() || !tabs.leavesAgentsToApp() || !agent.Waits() || agentSeen(agent.Request) {
		return false
	}
	words, title, detail := currentWords(), "agent.title", "agent.body"
	if agent.Here {
		title, detail = "agent.titleHere", "agent.bodyHere"
	}
	if askOverWindow(window, TabAsk{Title: words.say(title, "client", agent.Client), Detail: words.say(detail),
		Yes: words.say("agent.open"), No: words.say("agent.later")}) {
		openAsTab(localProfile, "", menuBarOrigin(localProfile)+pagesEntrance+strings.TrimPrefix(agent.Consent, "/"))
	} else {
		agentLater(agent.Request)
	}
	return true
}

// leavesAgentsToApp says whether the page shown asks about no agent itself,
// and nobody writes in it now.
func (t *windowTabs) leavesAgentsToApp() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[t.shown]
	if tab == nil {
		return t.shown == "" && t.home != "" && t.home != localProfile
	}
	return !(tab.place.Own && tab.place.Profile == localProfile) && time.Since(tab.wroteAt) >= agentAfterWriting
}

// HomeOn hears which server the window's own page is on, by its profile, as
// the page starts.
func (*Tabs) HomeOn(ctx context.Context, profile string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	tabs.mu.Lock()
	tabs.home = profile
	tabs.mu.Unlock()
	return nil
}
