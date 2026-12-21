//go:build linux && !android

#include <string.h>
#include "window_tabs_linux.h"

extern int leafenNewWindowKind(char *address);
extern void leafenOpenNewWindow(char *address, unsigned int window);
extern int leafenPageLeaves(char *address);
extern void leafenPageCommitted(unsigned int window, char *address);
extern void leafenViewCame(char *name, char *address);
extern void leafenViewGone(char *name);
extern void leafenViewDrawn(void);
extern void leafenScriptAnswered(unsigned int asked, char *answer);

// The app's web views on Linux do what a browser does and Wails'
// WebKitWebView doesn't (v3.1.0): a page's new windows and the links that
// leave the app go by the app's rule (new_window.go), a page that couldn't be reached leaves the window where it was, misspelt words are underlined, a page may
// use the camera, the microphone, the clipboard and the location as the
// person answers (page_asks_linux.c), and a site in the window reaches
// nothing of the app's. Set on each window's web view
// as its first page starts loading, on the main thread.

static const char *leafenNumberKey = "leafen-window";
static const char *leafenStateKey = "leafen-web-view";
static const char *leafenOpenerKey = "leafen-opener";

// LeafenView is what the app keeps of a window's web view: the page gone
// into last, and the navigation WebKit asked about last, which it says only
// then was a pressed link's, and only as it starts loading was the whole
// page's: it is kept as that then (`starts`).
typedef struct {
	char *address;
	// A pressed link's; and one the app itself sends the window to.
	bool link, own;
} LeafenAsked;

typedef struct {
	unsigned int number;
	bool appWindow;
	// Its name among the app's web views (window_tabs_linux_memory.go).
	char *name;
	char *committed;
	LeafenAsked asked, starts;
	bool redirected;
} LeafenView;

static void leafenFreeView(gpointer data) {
	LeafenView *state = data;
	leafenViewGone(state->name);
	g_free(state->name);
	g_free(state->committed);
	g_free(state->asked.address);
	g_free(state->starts.address);
	g_free(state);
}

static LeafenView *leafenViewOf(WebKitWebView *view) {
	return g_object_get_data(G_OBJECT(view), leafenStateKey);
}

static WebKitWebView *leafenFindWebView(GtkWidget *widget) {
	if (WEBKIT_IS_WEB_VIEW(widget)) return WEBKIT_WEB_VIEW(widget);
	for (GtkWidget *child = gtk_widget_get_first_child(widget); child; child = gtk_widget_get_next_sibling(child)) {
		WebKitWebView *found = leafenFindWebView(child);
		if (found) return found;
	}
	return NULL;
}

WebKitWebView *leafenWindowPage(void *window) {
	LeafenTabs *tabs = leafenTabsOf(window);
	return tabs ? tabs->page : window ? leafenFindWebView(GTK_WIDGET(window)) : NULL;
}

unsigned int leafenWindowNumber(WebKitWebView *view) {
	return GPOINTER_TO_UINT(g_object_get_data(G_OBJECT(view), leafenNumberKey));
}

void leafenNumberWebView(WebKitWebView *view, unsigned int number) {
	g_object_set_data(G_OBJECT(view), leafenNumberKey, GUINT_TO_POINTER(number));
}

bool leafenOwnPage(const char *address) {
	return address && g_str_has_prefix(address, "wails://");
}

// ---- Windows a page opens ----

static GtkWidget *leafenNewWindow(WebKitWebView *opener, WebKitNavigationAction *action, gpointer unused);

// A window the page fills itself shows once WebKit says it is ready, as large
// as the page asked.
static void leafenPopupReady(WebKitWebView *view, gpointer window) {
	GdkRectangle asked = {0};
	webkit_window_properties_get_geometry(webkit_web_view_get_window_properties(view), &asked);
	gtk_window_set_default_size(GTK_WINDOW(window), asked.width > 0 ? MAX(asked.width, 320) : 960,
		asked.height > 0 ? MAX(asked.height, 240) : 720);
	gtk_window_present(GTK_WINDOW(window));
}

static void leafenPopupClose(WebKitWebView *view, gpointer window) {
	gtk_window_destroy(GTK_WINDOW(window));
}

// leafenAnswersTo is the address of the whole page's answer, NULL for a
// frame's: only as it comes does WebKit say whose a navigation is, and where
// a page that went by itself is going (leafenTabRefuses).
const char *leafenAnswersTo(WebKitPolicyDecision *decision) {
	WebKitResponsePolicyDecision *answer = WEBKIT_RESPONSE_POLICY_DECISION(decision);
	if (!webkit_response_policy_decision_is_main_frame_main_resource(answer)) return NULL;
	return webkit_uri_request_get_uri(webkit_response_policy_decision_get_request(answer));
}

static gboolean leafenPopupGoes(gpointer window) {
	gtk_window_destroy(GTK_WINDOW(window));
	return G_SOURCE_REMOVE;
}

// The server a page's own window was opened from, a tab's: its scheme, host and port.
static const char *leafenPopupServerKey = "leafen-popup-server";

// leafenOnServer says whether an address is on a web server's, by its scheme, host and port.
static bool leafenOnServer(const char *server, const char *address) {
	if (!server || !address) return false;
	GUri *from = g_uri_parse(server, G_URI_FLAGS_NONE, NULL), *to = g_uri_parse(address, G_URI_FLAGS_NONE, NULL);
	bool same = from && to && (!g_strcmp0(g_uri_get_scheme(from), "http") || !g_strcmp0(g_uri_get_scheme(from), "https")) &&
		!g_strcmp0(g_uri_get_scheme(from), g_uri_get_scheme(to)) && !g_ascii_strcasecmp(g_uri_get_host(from) ?: "", g_uri_get_host(to) ?: "") &&
		g_uri_get_port(from) == g_uri_get_port(to);
	if (from) g_uri_unref(from);
	if (to) g_uri_unref(to);
	return same;
}

// What a page's own window then goes to outside what the page made goes by
// the rule, and the window closes if it showed nothing yet; but it may go to
// the server of the page that opened it — a tab's, signed in there as the tab
// is: the office's presenter view beside its show, which stays full screen.
static gboolean leafenPopupDecides(WebKitWebView *view, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer unused) {
	if (type != WEBKIT_POLICY_DECISION_TYPE_RESPONSE) return FALSE;
	const char *address = leafenAnswersTo(decision);
	if (!address || leafenNewWindowKind((char *)address) == LeafenNewWindowPageMade ||
		leafenOnServer(g_object_get_data(G_OBJECT(view), leafenPopupServerKey), address)) return leafenDecideResponse(decision);
	leafenOpenNewWindow((char *)address, leafenWindowNumber(view));
	webkit_policy_decision_ignore(decision);
	const char *shown = webkit_web_view_get_uri(view);
	GtkWidget *window = GTK_WIDGET(gtk_widget_get_root(GTK_WIDGET(view)));
	if (!shown || !*shown || !strcmp(shown, "about:blank") || !gtk_widget_get_visible(window)) {
		g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, leafenPopupGoes, g_object_ref(window), g_object_unref);
	}
	return TRUE;
}

// A window the page fills itself: a plain window of the app, as a browser's
// pop-up, with the page's title, sharing the opener's web process and
// settings as WebKit asks.
GtkWidget *leafenPopup(WebKitWebView *opener) {
	GtkWidget *view = GTK_WIDGET(g_object_new(WEBKIT_TYPE_WEB_VIEW,
		"related-view", opener, "settings", webkit_web_view_get_settings(opener), NULL));
	GtkWidget *window = gtk_window_new();
	gtk_window_set_child(GTK_WINDOW(window), view);
	leafenTellReaders(WEBKIT_WEB_VIEW(view));
	GtkRoot *over = gtk_widget_get_root(GTK_WIDGET(opener));
	if (GTK_IS_WINDOW(over)) gtk_window_set_transient_for(GTK_WINDOW(window), GTK_WINDOW(over));
	g_object_bind_property(view, "title", window, "title", G_BINDING_DEFAULT);
	leafenNumberWebView(WEBKIT_WEB_VIEW(view), leafenWindowNumber(opener));
	gpointer first = g_object_get_data(G_OBJECT(opener), leafenOpenerKey);
	g_object_set_data(G_OBJECT(view), leafenOpenerKey, first ? first : opener);
	g_object_set_data_full(G_OBJECT(view), leafenPopupServerKey, g_strdup(webkit_web_view_get_uri(opener)), g_free);
	g_signal_connect(view, "create", G_CALLBACK(leafenNewWindow), NULL);
	g_signal_connect(view, "decide-policy", G_CALLBACK(leafenPopupDecides), NULL);
	g_signal_connect(view, "ready-to-show", G_CALLBACK(leafenPopupReady), window);
	g_signal_connect(view, "close", G_CALLBACK(leafenPopupClose), window);
	return view;
}

// leafenEndProcess ends the process that drew a web view's page, once that
// page has gone: WebKit would keep it a good while for another page, with all
// the memory it has. Where a window the page filled itself is still open, the
// process is that one's too, and stays.
void leafenEndProcess(WebKitWebView *view) {
	GListModel *windows = gtk_window_get_toplevels();
	bool shared = false;
	for (guint each = 0; each < g_list_model_get_n_items(windows); each++) {
		GtkWindow *window = g_list_model_get_item(windows, each);
		GtkWidget *page = gtk_window_get_child(window);
		shared = shared || (WEBKIT_IS_WEB_VIEW(page) && g_object_get_data(G_OBJECT(page), leafenOpenerKey) == view);
		g_object_unref(window);
	}
	if (!shared) webkit_web_view_terminate_web_process(view);
}

// The web view's answer to a request for a new window — a link meant for a
// new tab, window.open, in the page or any frame in it: the app's rule opens
// an address outside the app or one of its pages, and WebKit opens nothing; a
// window the page fills itself is a pop-up, and anything else opens nothing.
static GtkWidget *leafenNewWindow(WebKitWebView *opener, WebKitNavigationAction *action, gpointer unused) {
	// These ask for none but by a press: the tabs' pages alone may a while after it (window_tab_goes.go).
	if (!webkit_navigation_action_is_user_gesture(action)) return NULL;
	WebKitURIRequest *request = webkit_navigation_action_get_request(action);
	const char *address = request ? webkit_uri_request_get_uri(request) : "";
	if (leafenNewWindowKind((char *)(address ? address : "")) == LeafenNewWindowPageMade) return leafenPopup(opener);
	leafenOpenNewWindow((char *)address, leafenWindowNumber(opener));
	return NULL;
}

// ---- Where the window's page goes ----

// The window's page goes to an address, as its answer comes. One of the app's
// own pages going outside the app, and a link to the outside pressed in a page
// that isn't, open by the rule instead and the window keeps its page, which
// this says. A redirect and
// a page the app itself sends the window to go on, as everything else does.
static bool leafenRefuses(LeafenView *state, const char *address) {
	bool asked = !g_strcmp0(state->starts.address, address), link = asked && state->starts.link && !state->redirected;
	if (state->redirected || (asked && state->starts.own)) return false;
	if (leafenOwnPage(state->committed) ? !leafenPageLeaves((char *)address)
			: !link || !state->appWindow || leafenNewWindowKind((char *)address) != LeafenNewWindowOutside) return false;
	leafenOpenNewWindow((char *)address, state->number);
	return true;
}

// WebKit asks of every navigation, a frame's too, and doesn't say whose it
// is. A link pressed for a new tab (Ctrl, the middle button) is the person's
// own ask wherever it is, and goes by the rule at once; what else is asked is
// kept, and the whole page's is judged as its answer comes (leafenRefuses).
static gboolean leafenDecides(WebKitWebView *view, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer data) {
	LeafenView *state = data;
	if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) {
		const char *goes = leafenAnswersTo(decision);
		if (!goes || !leafenRefuses(state, goes)) return leafenDecideResponse(decision);
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}
	if (type != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) return FALSE;
	WebKitNavigationAction *action =
		webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
	const char *address = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
	// No page goes to a file: one WebKit would open is this computer's, let
	// go over the window.
	if (address && g_str_has_prefix(address, "file:")) {
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}
	bool link = webkit_navigation_action_get_navigation_type(action) == WEBKIT_NAVIGATION_TYPE_LINK_CLICKED;
	bool newTab = link && (webkit_navigation_action_get_mouse_button(action) == GDK_BUTTON_MIDDLE ||
		(webkit_navigation_action_get_modifiers(action) & GDK_CONTROL_MASK));
	if (newTab) {
		int kind = leafenNewWindowKind((char *)address);
		if (kind == LeafenNewWindowOutside || kind == LeafenNewWindowAppPage) {
			webkit_policy_decision_ignore(decision);
			leafenOpenNewWindow((char *)address, state->number);
			return TRUE;
		}
	}
	// A page the app itself sends the window to is the web view's address
	// already as WebKit asks; a page going elsewhere by itself isn't yet.
	g_free(state->asked.address);
	state->asked = (LeafenAsked){g_strdup(address), link,
		!g_strcmp0(address, webkit_web_view_get_uri(view)) && g_strcmp0(address, state->committed)};
	return FALSE;
}

static void leafenLoads(WebKitWebView *view, WebKitLoadEvent event, gpointer data) {
	LeafenView *state = data;
	switch (event) {
	case WEBKIT_LOAD_STARTED:
		state->redirected = false;
		g_free(state->starts.address);
		state->starts = state->asked;
		state->starts.address = g_strdup(state->asked.address);
		break;
	case WEBKIT_LOAD_REDIRECTED:
		state->redirected = true;
		break;
	case WEBKIT_LOAD_COMMITTED:
		g_free(state->committed);
		state->committed = g_strdup(webkit_web_view_get_uri(view));
		leafenViewCame(state->name, state->committed ? state->committed : "");
		leafenPageCommitted(state->number, state->committed ? state->committed : "");
		break;
	case WEBKIT_LOAD_FINISHED:
		leafenViewDrawn();
		break;
	default:
		break;
	}
}

// A page that couldn't be reached leaves the window's page where it was,
// where WebKit would put an error page of its own in its place.
static gboolean leafenLoadFails(WebKitWebView *view, WebKitLoadEvent event, char *address, GError *error, gpointer data) {
	LeafenView *state = data;
	if (g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED) ||
			g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE)) {
		return TRUE;
	}
	return state->committed ? TRUE : FALSE;
}

// leafenMarkScript gives each page the window's own web view loads the app
// window's mark on its root element from its start: the page under the row of
// tabs, its start screen's (shared-web/src/appWindow.ts).
static const char *leafenMarkScript =
	"(() => { if (window !== window.top) return;"
	" const mark = () => document.documentElement?.setAttribute('data-leafen-app-window', 'start');"
	" if (document.documentElement) return mark();"
	" new MutationObserver((_, watching) => { if (!document.documentElement) return; mark(); watching.disconnect(); })"
	".observe(document, { childList: true }); })();";

// leafenGuardScript leaves a page that isn't the app's own no way to post a
// message to the app (app_runtime_guard.go): Wails listens to the window's
// page whichever site it shows, and WebKit doesn't say which one posted.
// Before any script of the page's runs, its way to the app is replaced by
// one that says nothing.
static const char *leafenGuardScript =
	"(() => { if (location.protocol === 'wails:') return;"
	" const silent = Object.freeze({ messageHandlers: Object.freeze({ external: Object.freeze({ postMessage() {} }) }) });"
	" try { Object.defineProperty(window, 'webkit', { value: silent, writable: false, configurable: false, enumerable: true }); }"
	" catch { try { Object.defineProperty(window.webkit, 'messageHandlers', { value: silent.messageHandlers }); } catch { /* none to reach */ } } })();";

static void leafenAddScript(WebKitWebView *view, const char *source) {
	WebKitUserScript *script = webkit_user_script_new(source, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
		WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
	webkit_user_content_manager_add_script(webkit_web_view_get_user_content_manager(view), script);
	webkit_user_script_unref(script);
}

// leafenServePage has a web view's page — a window's own, a tab's — use what
// a browser's may: the camera, the microphone, the clipboard and the location
// as the person answers (page_asks_linux.c), the computer's files, its
// printer, the person's Downloads.
void leafenServePage(WebKitWebView *view) {
	static bool spelling = false;
	if (!spelling) {
		spelling = true;
		leafenCheckSpelling(true);
	}
	leafenAnswerAsks(view);
	leafenFollowDownloads(view);
	leafenTakeFiles(view);
	leafenFollowPrints(view);
}

// leafenTellReaders has the page of a web view in a window reach screen
// readers. WebKit hangs what its page says to them under the view as the
// page's process comes up, and GTK makes that known only if the view itself
// is known to them by then: else it stays hidden for good, and a reader finds
// nothing in the view. GTK makes a widget known as it says the widget takes
// the keys or not: said here of the view, and undone at once, as soon as it
// is in its window; what is hung under it already is hung there again.
void leafenTellReaders(WebKitWebView *view) {
	GtkWidget *widget = GTK_WIDGET(view);
	bool focusable = gtk_widget_get_focusable(widget);
	gtk_widget_set_focusable(widget, !focusable);
	gtk_widget_set_focusable(widget, focusable);
	GtkAccessible *page = gtk_accessible_get_first_accessible_child(GTK_ACCESSIBLE(view));
	if (page && !GTK_IS_WIDGET(page)) {
		GtkAccessible *next = gtk_accessible_get_next_accessible_sibling(page);
		gtk_accessible_set_accessible_parent(page, NULL, NULL);
		gtk_accessible_set_accessible_parent(page, GTK_ACCESSIBLE(view), next);
		g_clear_object(&next);
	}
	g_clear_object(&page);
}

// leafenFollowWebView sets all this on a window's web view, once.
void leafenFollowWebView(void *window, unsigned int number, bool appWindow) {
	WebKitWebView *view = leafenWindowPage(window);
	if (!view || leafenViewOf(view)) return;
	LeafenView *state = g_new0(LeafenView, 1);
	state->number = number;
	state->appWindow = appWindow;
	state->name = g_strdup_printf("window %u", number);
	leafenNumberWebView(view, number);
	g_object_set_data_full(G_OBJECT(view), leafenStateKey, state, leafenFreeView);
	WebKitSettings *settings = webkit_web_view_get_settings(view);
	webkit_settings_set_enable_developer_extras(settings, TRUE);
	// A page may open a tab a while after the press that asks for it, as the
	// drive does once the new file is made: WebKit's own rule lets one open
	// within a moment of a press alone, the app's a while after it
	// (tabAsksWindow).
	webkit_settings_set_javascript_can_open_windows_automatically(settings, TRUE);
	if (appWindow) leafenAddScript(view, leafenMarkScript);
	leafenAddScript(view, leafenGuardScript);
	g_signal_connect(view, "create", G_CALLBACK(leafenNewWindow), NULL);
	g_signal_connect(view, "decide-policy", G_CALLBACK(leafenDecides), state);
	g_signal_connect(view, "load-changed", G_CALLBACK(leafenLoads), state);
	g_signal_connect(view, "load-failed", G_CALLBACK(leafenLoadFails), state);
	leafenServePage(view);
	leafenTellReaders(view);
}

// ---- What the app asks of a page ----

static void leafenScriptRan(GObject *view, GAsyncResult *result, gpointer asked) {
	JSCValue *value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(view), result, NULL);
	char *answer = value ? jsc_value_to_json(value, 0) : NULL;
	leafenScriptAnswered(GPOINTER_TO_UINT(asked), answer ? answer : "");
	g_free(answer);
	if (value) g_object_unref(value);
}

// leafenRunScript runs a script in the window's page and hands its value, as
// JSON, to leafenScriptAnswered under the number asked; false where the
// window has no page.
bool leafenRunScript(void *window, const char *script, unsigned int asked) {
	WebKitWebView *view = leafenWebView(window);
	if (!view) return false;
	webkit_web_view_evaluate_javascript(view, script, -1, NULL, NULL, NULL, leafenScriptRan, GUINT_TO_POINTER(asked));
	return true;
}

// leafenPageAddress is the address of the window's page now; free it.
char *leafenPageAddress(void *window) {
	WebKitWebView *view = leafenWindowPage(window);
	return view ? g_strdup(webkit_web_view_get_uri(view)) : NULL;
}

// leafenLoadAgain loads the window's page again, past what is kept.
void leafenLoadAgain(void *window) {
	WebKitWebView *view = leafenWebView(window);
	if (view) webkit_web_view_reload_bypass_cache(view);
}

// leafenShowConsole opens the window's page in the web inspector, on its
// console.
void leafenShowConsole(void *window) {
	WebKitWebView *view = leafenWebView(window);
	if (view) webkit_web_inspector_show(webkit_web_view_get_inspector(view));
}

// leafenKeepCookies has the pages' cookies outlive the app, as a browser's
// do, in a file beside the other things the pages keep: WebKitGTK keeps them
// in memory alone.
void leafenKeepCookies(void) {
	char *folder = g_build_filename(g_get_user_data_dir(), g_get_prgname(), NULL);
	leafenKeepSessionCookies(webkit_network_session_get_default(), folder);
	g_free(folder);
}

// leafenKeepSessionCookies has a session's cookies outlive the app in a folder.
void leafenKeepSessionCookies(WebKitNetworkSession *session, const char *folder) {
	g_mkdir_with_parents(folder, 0700);
	char *file = g_build_filename(folder, "cookies.sqlite", NULL);
	webkit_cookie_manager_set_persistent_storage(webkit_network_session_get_cookie_manager(session), file,
		WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE);
	g_free(file);
}
