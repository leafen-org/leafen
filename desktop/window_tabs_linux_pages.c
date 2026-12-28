//go:build linux && !android

#include <string.h>
#include "window_tabs_linux.h"

extern int leafenTabGoes(char *tab, char *address, int link, int newTab, int redirected, int script);
extern int leafenTabAsksWindow(char *tab, char *address, int pressed);
extern void leafenTabHeard(char *tab, char *text);
extern void leafenViewCame(char *name, char *address);
extern void leafenViewDrawn(void);
extern void leafenTabWent(char *tab, char *address);
extern void leafenTabLoaded(char *tab, char *address);
extern void leafenTabDied(char *tab);
extern void leafenTabFailed(char *tab);
extern void leafenTabOnlySaved(char *tab);
extern void leafenRowDark(int dark);

// What a tab's web view tells the app (window_tab_hears.go) and asks it
// (window_tab_goes.go), and what its page may use: the answers are the ones
// the window's own page's web view has (web_view_linux.c), where the page
// goes but by the tabs' rule.

// A page asks for a window of its own: a tab, which the row opens, or a plain
// window the page fills itself.
static GtkWidget *leafenTabNewWindow(WebKitWebView *opener, WebKitNavigationAction *action, gpointer data) {
	LeafenTab *tab = data;
	WebKitURIRequest *request = webkit_navigation_action_get_request(action);
	const char *address = request ? webkit_uri_request_get_uri(request) : NULL;
	int pressed = webkit_navigation_action_is_user_gesture(action);
	return leafenTabAsksWindow(tab->id, (char *)(address ? address : ""), pressed) ? NULL : leafenPopup(opener);
}

// leafenTabRefuses judges where a tab's whole page goes (window_tab_goes.go),
// as the answer comes and before any of it is shown. WebKit asks of every
// navigation, a frame's too, and doesn't say whose it is; and as the whole
// page's starts, the web view's address is still the page's it leaves where
// the page went by itself. The answer says both, after any redirect. What is
// refused has been asked of its server once by then.
static bool leafenTabRefuses(LeafenTab *tab, WebKitPolicyDecision *decision) {
	const char *address = leafenAnswersTo(decision);
	int script = address && g_strcmp0(address, tab->script) == 0;
	if (!address || leafenTabGoes(tab->id, (char *)address, 0, 0, tab->redirected, script)) return false;
	tab->refused = true;
	webkit_policy_decision_ignore(decision);
	return true;
}

// A link pressed for a new tab is the person's ask wherever it is.
static gboolean leafenTabDecides(WebKitWebView *view, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer data) {
	LeafenTab *tab = data;
	if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) return leafenTabRefuses(tab, decision) || leafenDecideResponse(decision);
	if (type != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) return FALSE;
	WebKitNavigationAction *action =
		webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
	const char *address = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
	// No page goes to a file: one let go over the window is this computer's.
	// And no server's goes to the app's own pages, nor any frame in it.
	if (!address || g_str_has_prefix(address, "file:") ||
		(tab->home && g_str_has_prefix(address, "wails:") && !g_str_has_prefix(tab->home, "wails:"))) {
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}
	// Neither a link nor a form, back, forward or anew: where a script goes, or a frame begins.
	if (webkit_navigation_action_get_navigation_type(action) == WEBKIT_NAVIGATION_TYPE_OTHER) {
		g_free(tab->script);
		tab->script = g_strdup(address);
	} else g_clear_pointer(&tab->script, g_free);
	bool newTab = webkit_navigation_action_get_navigation_type(action) == WEBKIT_NAVIGATION_TYPE_LINK_CLICKED &&
		(webkit_navigation_action_get_mouse_button(action) == GDK_BUTTON_MIDDLE ||
		(webkit_navigation_action_get_modifiers(action) & GDK_CONTROL_MASK));
	if (!newTab || leafenTabGoes(tab->id, (char *)address, 1, 1, 0, 0)) return FALSE;
	webkit_policy_decision_ignore(decision);
	return TRUE;
}

static void leafenTabLoads(WebKitWebView *view, WebKitLoadEvent event, gpointer data) {
	LeafenTab *tab = data;
	const char *address = webkit_web_view_get_uri(view);
	switch (event) {
	case WEBKIT_LOAD_STARTED:
		tab->going = true;
		tab->redirected = tab->refused = false;
		break;
	case WEBKIT_LOAD_REDIRECTED:
		tab->redirected = true;
		break;
	case WEBKIT_LOAD_COMMITTED:
		tab->began = true;
		tab->going = false;
		if (tab->first) {
			webkit_user_content_manager_remove_script(webkit_web_view_get_user_content_manager(view), tab->first);
			g_clear_pointer(&tab->first, webkit_user_script_unref);
		}
		if (!address) break;
		if (!tab->row) leafenGroundTab(tab, g_str_has_prefix(address, tab->home));
		leafenViewCame(tab->id, (char *)address);
		leafenTabWent(tab->id, (char *)address);
		break;
	case WEBKIT_LOAD_FINISHED:
		leafenViewDrawn();
		if (!tab->row) leafenGroundTab(tab, false);
		if (address) leafenTabLoaded(tab->id, (char *)address);
		break;
	}
}

// The page moved within itself: an address on its way in is told once its
// page is there.
static void leafenTabMoves(WebKitWebView *view, GParamSpec *property, gpointer data) {
	LeafenTab *tab = data;
	const char *address = webkit_web_view_get_uri(view);
	if (tab->began && !tab->going && address) leafenTabWent(tab->id, (char *)address);
}

// A page that couldn't be reached leaves the one the tab has, where WebKit
// would put an error page of its own; a tab with none says so. One the app
// stopped is no failure, and one that became a download leaves a tab opened
// for it alone with nothing to show.
static gboolean leafenTabLoadFails(WebKitWebView *view, WebKitLoadEvent event, char *address, GError *error, gpointer data) {
	LeafenTab *tab = data;
	tab->going = false;
	if (tab->refused || tab->began || g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED)) return TRUE;
	if (g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE)) leafenTabOnlySaved(tab->id);
	else leafenTabFailed(tab->id);
	return TRUE;
}

static void leafenTabEnds(WebKitWebView *view, WebKitWebProcessTerminationReason reason, gpointer data) {
	if (reason != WEBKIT_WEB_PROCESS_TERMINATED_BY_API) leafenTabDied(((LeafenTab *)data)->id);
}

static void leafenTabSays(WebKitUserContentManager *pages, JSCValue *value, gpointer data) {
	if (!jsc_value_is_string(value)) return;
	char *text = jsc_value_to_string(value);
	leafenTabHeard(((LeafenTab *)data)->id, text);
	g_free(text);
}

static void leafenTabTitled(WebKitWebView *view, GParamSpec *property, gpointer data) {
	LeafenTabs *tabs = leafenTabsOf(gtk_widget_get_root(GTK_WIDGET(view)));
	if (tabs) leafenNameWindow(tabs);
}

// ---- The row ----

// A right press on what of the row is no tab or button, which answer theirs
// themselves, opens the window's menu, as on any title bar.
static gboolean leafenRowMenu(WebKitWebView *view, WebKitContextMenu *menu, WebKitHitTestResult *under, gpointer unused) {
	GtkNative *native = gtk_widget_get_native(GTK_WIDGET(view));
	GdkEvent *event = webkit_context_menu_get_event(menu);
	GdkSurface *surface = native ? gtk_native_get_surface(native) : NULL;
	if (event && GDK_IS_TOPLEVEL(surface)) gdk_toplevel_show_window_menu(GDK_TOPLEVEL(surface), event);
	return TRUE;
}

static void leafenRowSays(WebKitUserContentManager *pages, JSCValue *value, gpointer data) {
	char *said = jsc_value_to_string(value);
	GtkWindow *window = GTK_WINDOW(gtk_widget_get_root(GTK_WIDGET(((LeafenTab *)data)->view)));
	if (strcmp(said, "twice")) leafenRowDark(!strcmp(said, "dark"));
	else if (gtk_window_is_maximized(window)) gtk_window_unmaximize(window);
	else gtk_window_maximize(window);
	g_free(said);
}

// Two presses there make the window as large as the screen, and back. The row
// is in sight whatever the window shows, so it says as well whether it is
// dark, for the window's buttons beside it: a page out of sight, as the
// window's own is under a tab's, says nothing till it is seen again.
static const char *leafenRowScript =
	"(() => { const say = (what) => webkit.messageHandlers.leafenRow.postMessage(what); let dark;"
	" addEventListener('dblclick', (event) => { if (event.button === 0 &&"
	" getComputedStyle(event.target).getPropertyValue('--wails-draggable').trim() === 'drag') say('twice'); });"
	" const look = () => { const now = document.documentElement?.dataset.theme === 'dark';"
	" if (now !== dark) say((dark = now) ? 'dark' : 'light'); };"
	" new MutationObserver(look).observe(document, { attributes: true, subtree: true, attributeFilter: ['data-theme'] });"
	" addEventListener('DOMContentLoaded', look); })();";

// leafenFollowTab has all this heard of a tab's web view, or the row's.
void leafenFollowTab(LeafenTab *tab) {
	WebKitWebView *view = tab->view;
	WebKitUserContentManager *pages = webkit_web_view_get_user_content_manager(view);
	g_signal_connect(view, "create", G_CALLBACK(leafenTabNewWindow), tab);
	g_signal_connect(view, "decide-policy", G_CALLBACK(leafenTabDecides), tab);
	g_signal_connect(view, "load-changed", G_CALLBACK(leafenTabLoads), tab);
	g_signal_connect(view, "load-failed", G_CALLBACK(leafenTabLoadFails), tab);
	g_signal_connect(view, "web-process-terminated", G_CALLBACK(leafenTabEnds), tab);
	if (tab->row) {
		WebKitUserScript *twice = webkit_user_script_new_for_world(leafenRowScript, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
			WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, "leafenRow", NULL, NULL);
		webkit_user_content_manager_add_script(pages, twice);
		webkit_user_script_unref(twice);
		webkit_user_content_manager_register_script_message_handler(pages, "leafenRow", "leafenRow");
		g_signal_connect(pages, "script-message-received::leafenRow", G_CALLBACK(leafenRowSays), tab);
		g_signal_connect(view, "context-menu", G_CALLBACK(leafenRowMenu), tab);
		return;
	}
	g_signal_connect(view, "notify::uri", G_CALLBACK(leafenTabMoves), tab);
	g_signal_connect(view, "notify::title", G_CALLBACK(leafenTabTitled), tab);
	g_signal_connect(pages, "script-message-received::leafenTab", G_CALLBACK(leafenTabSays), tab);
	leafenServePage(view);
}
