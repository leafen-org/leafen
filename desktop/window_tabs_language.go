//go:build (darwin && !ios) || windows || (linux && !android)

package main

// The person has one language, the account's, which the server keeps. They
// choose it in the app's own pages or in a service's, or it is changed
// elsewhere — by their agent, on another device —, and each page reads it
// again as it hears that. In a browser the tabs on one address tell each
// other; the window's don't, the app's own pages at an address of their own
// and out of sight hearing nothing of the server's. So the app passes it on
// between them:
//
//   - the app's own pages chose or read another one (SetLanguage): each tab
//     that shows a server's page, in sight or not, is told, and reads the
//     account's again (shared-web/src/accountLanguage.ts);
//   - a server's page in a tab read another one than the window speaks: the
//     app's own pages are told, and read it again (web/src/lib/accountLanguageFollow.ts).
//
// What the app draws itself — the menu bar, the tray's menu, its messages —
// speaks what its own pages do, and the row of tabs reads what they keep. Told
// nothing, the start screen stayed in Korean, but for the names the server
// gives it, after English was chosen in the messenger.

// languageChosenScript says so in a server's page, and languageSpokenEvent in
// the app's own.
const (
	languageChosenScript = `window.dispatchEvent(new Event("leafen:language-chosen"))`
	languageSpokenEvent  = "leafen:language-spoken"
)

func tellTabsLanguage() {
	window := links.appWindow()
	if !windowHasTabs || window == nil {
		return
	}
	ids := []string{}
	tabs.mu.Lock()
	for id, tab := range tabs.open {
		if !tab.place.Own && !tab.unseen && !tab.away && !tab.failed && tab.leaving == nil {
			ids = append(ids, id)
		}
	}
	tabs.mu.Unlock()
	onMain(func() {
		for _, id := range ids {
			tabViewRun(window, id, languageChosenScript)
		}
	})
}

// spoke hears the language a tab's page read as its account's, as it comes and
// as that changes; one of the app's own pages has told the app itself.
func (t *windowTabs) spoke(id, language string) {
	t.mu.Lock()
	tab := t.open[id]
	speaks := tab != nil && !tab.place.Own && !tab.unseen && tab.language != language
	if speaks {
		tab.language = language
	}
	t.mu.Unlock()
	if speaks && language != desktopBackground.speaks() {
		tellPages(languageSpokenEvent, nil)
	}
}
