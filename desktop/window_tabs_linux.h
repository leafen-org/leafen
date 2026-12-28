//go:build linux && !android

#ifndef LEAFEN_WINDOW_TABS_LINUX_H
#define LEAFEN_WINDOW_TABS_LINUX_H

#include "web_view_linux.h"

// The row's web view among the tabs' (tabRow, window_tabs.go).
#define leafenRowTab "row"

// How tall the row is (tabRowHeight), and the world of the app's own, which a
// page's scripts don't reach, with the way out of it of the same name.
enum { leafenTabRowHeight = 41 };
#define leafenTabsWorld "leafenTab"

// LeafenTab is a tab's web view, or the row's, and what the app keeps of it.
typedef struct {
	char *id;
	WebKitWebView *view;
	bool row;
	// A page is there, and one is on its way in its place: sent on by the
	// server it asked, or refused its place (leafenTabRefuses).
	bool began, going, redirected, refused;
	// The server it was opened on, or the app's own pages' place; and whether
	// the window's ground is under its page, as till one of those has loaded.
	char *home;
	bool ground;
	// Where a script last had its page, or a frame in it, go.
	char *script;
	// The script its first page alone runs, till that page is there.
	WebKitUserScript *first;
} LeafenTab;

// LeafenTabs is a window laid out for its tabs: the row and the window's own
// buttons in its title bar, and under it the window's own page (`page`), each
// tab's, and nothing but the window's ground (`ground`), one of them seen.
typedef struct {
	GtkWindow *window;
	GtkWidget *bar, *row, *stack, *ground;
	WebKitWebView *page;
	GHashTable *tabs;
	char *shown;
	GtkCssProvider *colors;
	GdkRGBA color;
	// The right Alt is down: what is pressed with it isn't the tabs'.
	bool rightAlt;
	// The page that had the keys as Ctrl+Tab went down (leafenKeysAgain).
	GtkWidget *tabbing;
	// The keys the window let the page have, till the page lets them by.
	GQueue keys;
} LeafenTabs;

LeafenTabs *leafenTabsOf(void *window);
LeafenTab *leafenTabNamed(void *window, const char *id);

// What is under a tab's page where the page paints nothing: the window's
// ground, or the canvas its colors ask for, as in a browser.
void leafenGroundTab(LeafenTab *tab, bool ground);

// The desktop's name for the window: its shown page's.
void leafenNameWindow(LeafenTabs *tabs);

// What a tab's web view says (window_tabs_linux_pages.c).
void leafenFollowTab(LeafenTab *tab);

// The stores of a server's other accounts (window_tabs_linux_stores.c).
WebKitNetworkSession *leafenStoreSession(const char *store);
char *leafenStoreFolder(const char *store);
void leafenLetStoreGo(const char *store);

// The tabs' keys (window_tabs_linux_keys.c).
void leafenHearTabKeys(LeafenTabs *tabs);

#endif
