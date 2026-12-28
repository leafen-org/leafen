//go:build linux && !android

#include <stdio.h>
#include <string.h>
#include "window_tabs_linux.h"

// The app's window with tabs (window_tabs.go): its title bar is the row of
// tabs, a web view as tall as the bar, beside the window's own buttons, which
// are GTK's, where the desktop puts them. Under it are the window's own page
// and the tabs' in a stack, the one shown alone seen.

// Wails' own, which each of the app's own pages' web views is known by, and
// the answers to what such a page posts, asks to use and is pressed for.
extern void save_window_id(void *object, unsigned int number);
extern void save_webview_to_content_manager(void *manager, void *view);
extern void sendMessageToBackend(WebKitUserContentManager *manager, JSCValue *value, void *unused);
extern void handleButtonPressed(GtkGestureClick *gesture, int presses, double x, double y, uintptr_t window);
extern void handleButtonReleased(GtkGestureClick *gesture, int presses, double x, double y, uintptr_t window);

extern void leafenViewGone(char *name);

static const char *leafenTabsKey = "leafen-tabs";

LeafenTabs *leafenTabsOf(void *window) { return window ? g_object_get_data(G_OBJECT(window), leafenTabsKey) : NULL; }

LeafenTab *leafenTabNamed(void *window, const char *id) {
	LeafenTabs *tabs = leafenTabsOf(window);
	return tabs && id ? g_hash_table_lookup(tabs->tabs, id) : NULL;
}

// leafenWebView is the web view the person sees in a window: the tab's that
// is shown, else the window's own page's. What the app does for "the window's
// page" — its zoom, its edits, its printing, its files — is for this one.
WebKitWebView *leafenWebView(void *window) {
	LeafenTabs *tabs = leafenTabsOf(window);
	LeafenTab *shown = tabs ? g_hash_table_lookup(tabs->tabs, tabs->shown) : NULL;
	return shown ? shown->view : leafenWindowPage(window);
}

static void leafenFreeTab(gpointer data) {
	LeafenTab *tab = data;
	g_signal_handlers_disconnect_by_data(tab->view, tab);
	g_signal_handlers_disconnect_by_data(webkit_web_view_get_user_content_manager(tab->view), tab);
	g_clear_pointer(&tab->first, webkit_user_script_unref);
	g_object_unref(tab->view);
	leafenViewGone(tab->id);
	g_free(tab->home);
	g_free(tab->script);
	g_free(tab->id);
	g_free(tab);
}

static void leafenFreeTabs(gpointer data) {
	LeafenTabs *tabs = data;
	g_hash_table_unref(tabs->tabs);
	g_object_unref(tabs->colors);
	g_queue_clear_full(&tabs->keys, (GDestroyNotify)gdk_event_unref);
	g_clear_weak_pointer(&tabs->tabbing);
	g_free(tabs->shown);
	g_free(tabs);
}

// ---- The window ----

static GtkWidget *leafenButtons(GtkPackType side) {
	GtkWidget *buttons = gtk_window_controls_new(side);
	g_object_bind_property(buttons, "empty", buttons, "visible", G_BINDING_SYNC_CREATE | G_BINDING_INVERT_BOOLEAN);
	return buttons;
}

// leafenDressTabWindow gives a window its title bar for the row of tabs and
// the stack its pages are in, the window's own page first, before the window
// is first drawn; says whether it did, once.
bool leafenDressTabWindow(void *native) {
	GtkWindow *window = native;
	WebKitWebView *page = leafenWindowPage(window);
	if (!page || leafenTabsOf(window)) return false;
	LeafenTabs *tabs = g_new0(LeafenTabs, 1);
	tabs->window = window;
	tabs->page = page;
	tabs->tabs = g_hash_table_new_full(g_str_hash, g_str_equal, NULL, leafenFreeTab);
	tabs->shown = g_strdup("");
	tabs->colors = gtk_css_provider_new();
	gtk_style_context_add_provider_for_display(gtk_widget_get_display(GTK_WIDGET(window)), GTK_STYLE_PROVIDER(tabs->colors),
		GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);

	GtkWidget *holder = gtk_widget_get_parent(GTK_WIDGET(page));
	tabs->stack = gtk_stack_new();
	gtk_stack_set_hhomogeneous(GTK_STACK(tabs->stack), FALSE);
	gtk_stack_set_vhomogeneous(GTK_STACK(tabs->stack), FALSE);
	gtk_widget_add_css_class(tabs->stack, "leafen-tabs-ground");
	g_object_ref(page);
	gtk_box_remove(GTK_BOX(holder), GTK_WIDGET(page));
	gtk_stack_add_child(GTK_STACK(tabs->stack), GTK_WIDGET(page));
	g_object_unref(page);
	tabs->ground = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_stack_add_child(GTK_STACK(tabs->stack), tabs->ground);
	gtk_box_append(GTK_BOX(holder), tabs->stack);
	leafenTellReaders(page);

	// The bar moves the window by what of it isn't the row's page, as a title
	// bar does; the row's page says which of it does too.
	tabs->bar = gtk_window_handle_new();
	gtk_widget_add_css_class(tabs->bar, "leafen-tabs-bar");
	tabs->row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_box_append(GTK_BOX(tabs->row), leafenButtons(GTK_PACK_START));
	gtk_box_append(GTK_BOX(tabs->row), leafenButtons(GTK_PACK_END));
	gtk_window_handle_set_child(GTK_WINDOW_HANDLE(tabs->bar), tabs->row);
	gtk_window_set_titlebar(window, tabs->bar);
	// The window's corners are round, the web views in them too.
	gtk_widget_set_overflow(GTK_WIDGET(window), GTK_OVERFLOW_HIDDEN);

	g_object_set_data_full(G_OBJECT(window), leafenTabsKey, tabs, leafenFreeTabs);
	leafenHearTabKeys(tabs);
	return true;
}

// The row's ground and its words in light and dark, as its page draws them
// (web/src/components/windowTabs/TabStrip.module.css).
static const char *leafenRowGrounds[] = {"#cdccc3", "#42413e"}, *leafenRowWords[] = {"#3f463f", "#d2cfc9"};

// leafenCanvas is the script that says the canvas a page stands on where it
// paints no ground of its own (pageCanvas, window_tab_hears.go).
static char *leafenCanvas;

void leafenKnowCanvas(const char *script) {
	if (!leafenCanvas) leafenCanvas = g_strdup(script);
}

// leafenCanvasSaid stands a page on the canvas it said, where its tab's web
// view is still on its own ground: WebKitGTK paints the one it is given, not
// a dark one a page's colors ask for, under whose light words white would be.
static void leafenCanvasSaid(GObject *view, GAsyncResult *result, gpointer unused) {
	JSCValue *said = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(view), result, NULL);
	char *text = said && jsc_value_is_string(said) ? jsc_value_to_string(said) : NULL;
	unsigned int red, green, blue;
	LeafenTabs *tabs = leafenTabsOf(gtk_widget_get_root(GTK_WIDGET(view)));
	GHashTableIter each;
	gpointer id, data;
	LeafenTab *tab = NULL;
	if (tabs) {
		g_hash_table_iter_init(&each, tabs->tabs);
		while (!tab && g_hash_table_iter_next(&each, &id, &data)) {
			if (((LeafenTab *)data)->view == WEBKIT_WEB_VIEW(view)) tab = data;
		}
	}
	if (tab && !tab->ground && text && sscanf(text, "%u,%u,%u", &red, &green, &blue) == 3 && red < 256 && green < 256 && blue < 256) {
		GdkRGBA canvas = {red / 255.0, green / 255.0, blue / 255.0, 1};
		webkit_web_view_set_background_color(tab->view, &canvas);
	}
	g_free(text);
	g_clear_object(&said);
}

// leafenGroundTab has the window's ground under a tab's page while a screen of
// Leafen's loads, so that none flashes white in a dark window; then white, as
// a page that paints no ground of its own — a sign-in of another site's — is
// written for, its words dark, till the page is whole and says the canvas its
// colors ask for: dark, where they are dark ones, as a plain file's are in a
// dark window.
void leafenGroundTab(LeafenTab *tab, bool ground) {
	static const GdkRGBA white = {1, 1, 1, 1};
	LeafenTabs *tabs = leafenTabsOf(gtk_widget_get_root(GTK_WIDGET(tab->view)));
	tab->ground = ground;
	if (tabs) webkit_web_view_set_background_color(tab->view, ground ? &tabs->color : &white);
	if (!ground && leafenCanvas) webkit_web_view_evaluate_javascript(tab->view, leafenCanvas, -1, leafenTabsWorld, NULL, NULL, leafenCanvasSaid, NULL);
}

// A page's own ground follows the window's; one on its canvas asks it again,
// as a page's colors go light or dark with the window's.
static void leafenGroundAgain(gpointer id, gpointer data, gpointer unused) {
	LeafenTab *tab = data;
	if (tab->row) return;
	if (tab->ground) leafenGroundTab(tab, true);
	else if (leafenCanvas) webkit_web_view_evaluate_javascript(tab->view, leafenCanvas, -1, leafenTabsWorld, NULL, NULL, leafenCanvasSaid, NULL);
}

// leafenTabsTheme draws the window light or dark, its ground (0xrrggbb) the
// pages': what is seen till a page draws.
void leafenTabsTheme(void *window, bool dark, unsigned int ground) {
	LeafenTabs *tabs = leafenTabsOf(window);
	if (!tabs) return;
	char *css = g_strdup_printf(
		".leafen-tabs-bar { background: %s; color: %s; border: none; box-shadow: none; padding: 0; min-height: 0; }"
		".leafen-tabs-bar windowcontrols { color: inherit; margin: 0 6px; }"
		".leafen-tabs-ground { background: #%06x; }"
		"popover.leafen-all-tabs > contents { padding: 0; }",
		leafenRowGrounds[dark], leafenRowWords[dark], ground & 0xffffff);
	gtk_css_provider_load_from_string(tabs->colors, css);
	g_free(css);
	tabs->color = (GdkRGBA){((ground >> 16) & 0xff) / 255.0, ((ground >> 8) & 0xff) / 255.0, (ground & 0xff) / 255.0, 1};
	g_hash_table_foreach(tabs->tabs, leafenGroundAgain, NULL);
	LeafenTab *row = leafenTabNamed(window, leafenRowTab);
	GdkRGBA color;
	if (row && gdk_rgba_parse(&color, leafenRowGrounds[dark])) webkit_web_view_set_background_color(row->view, &color);
}


// leafenTabsButtonsAtStart says whether the desktop puts the window's close
// button at the row's start.
bool leafenTabsButtonsAtStart(void *window) {
	LeafenTabs *tabs = leafenTabsOf(window);
	return tabs && !gtk_window_controls_get_empty(GTK_WINDOW_CONTROLS(gtk_widget_get_first_child(tabs->row))) &&
		gtk_window_controls_get_empty(GTK_WINDOW_CONTROLS(gtk_widget_get_last_child(tabs->row)));
}

// ---- The web views ----

static void leafenStartScript(WebKitUserContentManager *pages, const char *source, bool frames, const char *world) {
	WebKitUserContentInjectedFrames in = frames ? WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES : WEBKIT_USER_CONTENT_INJECT_TOP_FRAME;
	WebKitUserScript *script = world
		? webkit_user_script_new_for_world(source, in, WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, world, NULL, NULL)
		: webkit_user_script_new(source, in, WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
	webkit_user_content_manager_add_script(pages, script);
	webkit_user_script_unref(script);
}

// leafenMakeTab makes a tab's web view, hidden till it is shown, or the
// row's, and has it load its address; on the main thread. Its settings are
// the window's own page's, and so is what its pages keep, but where another
// account's `store` is named (window_tabs_linux_stores.c). A page of the
// app's own also has its way to the app, as Wails gives the window's own page
// (`own`, scripts ended by NULL: its runtime in the page's top frame first,
// then what each of its frames has); a server's has none, and its requests
// name no window.
// `watch` runs in every page in a world of the app's own (tabWatchScript),
// NULL for the row; `first` in the first page alone, before any of its own.
// An `empty` one asks its address for nothing: its page is an empty one, as if
// it had come from there.
bool leafenMakeTab(void *window, unsigned int number, const char *id, const char *address, const char **own, const char *watch, const char *first,
	const char *store, bool empty) {
	LeafenTabs *tabs = leafenTabsOf(window);
	if (!tabs || leafenTabNamed(window, id)) return false;
	WebKitUserContentManager *pages = webkit_user_content_manager_new();
	LeafenTab *tab = g_new0(LeafenTab, 1);
	tab->id = g_strdup(id);
	tab->row = !strcmp(id, leafenRowTab);
	if (*first) {
		tab->first = webkit_user_script_new(first, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME, WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
		webkit_user_content_manager_add_script(pages, tab->first);
	}
	tab->view = g_object_ref_sink(g_object_new(WEBKIT_TYPE_WEB_VIEW, "user-content-manager", pages,
		"settings", webkit_web_view_get_settings(tabs->page), "network-session", leafenStoreSession(store), NULL));
	leafenNumberWebView(tab->view, number);
	if (own) {
		for (int each = 0; own[each]; each++) leafenStartScript(pages, own[each], each > 0, NULL);
		save_window_id(tab->view, number);
		save_window_id(pages, number);
		save_webview_to_content_manager(pages, tab->view);
		webkit_user_content_manager_register_script_message_handler(pages, "external", NULL);
		g_signal_connect(pages, "script-message-received::external", G_CALLBACK(sendMessageToBackend), NULL);
	}
	if (watch) {
		leafenStartScript(pages, watch, false, leafenTabsWorld);
		webkit_user_content_manager_register_script_message_handler(pages, leafenTabsWorld, leafenTabsWorld);
	}
	if (tab->row) {
		// A press on the row leaves the keys in the page under it.
		gtk_widget_set_can_focus(GTK_WIDGET(tab->view), FALSE);
		gtk_widget_set_hexpand(GTK_WIDGET(tab->view), TRUE);
		gtk_widget_set_size_request(GTK_WIDGET(tab->view), -1, leafenTabRowHeight);
		GtkGesture *press = gtk_gesture_click_new();
		g_signal_connect(press, "pressed", G_CALLBACK(handleButtonPressed), GUINT_TO_POINTER(number));
		g_signal_connect(press, "released", G_CALLBACK(handleButtonReleased), GUINT_TO_POINTER(number));
		gtk_widget_add_controller(GTK_WIDGET(tab->view), GTK_EVENT_CONTROLLER(press));
		gtk_box_insert_child_after(GTK_BOX(tabs->row), GTK_WIDGET(tab->view), gtk_widget_get_first_child(tabs->row));
	} else {
		const char *path = strstr(address, "://");
		path = path ? strchr(path + 3, '/') : NULL;
		tab->home = path ? g_strndup(address, path - address + 1) : g_strdup(address);
		gtk_stack_add_child(GTK_STACK(tabs->stack), GTK_WIDGET(tab->view));
		leafenGroundTab(tab, true);
	}
	leafenTellReaders(tab->view);
	g_hash_table_insert(tabs->tabs, tab->id, tab);
	leafenFollowTab(tab);
	g_object_unref(pages);
	if (empty) webkit_web_view_load_html(tab->view, "<!doctype html><title></title>", address);
	else webkit_web_view_load_uri(tab->view, address);
	return true;
}

// leafenShowTab shows a tab's web view with the keys; "" shows the window's
// own page, and one not made yet the window's ground alone.
void leafenShowTab(void *window, const char *id) {
	LeafenTabs *tabs = leafenTabsOf(window);
	if (!tabs) return;
	g_free(tabs->shown);
	tabs->shown = g_strdup(id);
	LeafenTab *tab = leafenTabNamed(window, id);
	GtkWidget *shown = tab ? GTK_WIDGET(tab->view) : *id ? tabs->ground : GTK_WIDGET(tabs->page);
	gtk_stack_set_visible_child(GTK_STACK(tabs->stack), shown);
	if (shown != tabs->ground) gtk_widget_grab_focus(shown);
	leafenNameWindow(tabs);
}

// leafenNameWindow has the desktop call the window by the page it shows.
void leafenNameWindow(LeafenTabs *tabs) {
	LeafenTab *tab = leafenTabNamed(tabs->window, tabs->shown);
	const char *title = tab ? webkit_web_view_get_title(tab->view) : NULL;
	gtk_window_set_title(tabs->window, title && *title ? title : "Leafen");
}

// leafenRemoveTab lets go of a tab's web view, and of its process.
void leafenRemoveTab(void *window, const char *id) {
	LeafenTabs *tabs = leafenTabsOf(window);
	LeafenTab *tab = leafenTabNamed(window, id);
	if (!tab) return;
	GtkWidget *view = GTK_WIDGET(tab->view);
	if (!tab->row && gtk_stack_get_visible_child(GTK_STACK(tabs->stack)) == view) {
		gtk_stack_set_visible_child(GTK_STACK(tabs->stack), tabs->ground);
	}
	g_object_ref(view);
	g_hash_table_remove(tabs->tabs, id);
	if (gtk_widget_get_parent(view) == tabs->row) gtk_box_remove(GTK_BOX(tabs->row), view);
	else gtk_stack_remove(GTK_STACK(tabs->stack), view);
	leafenEndProcess(WEBKIT_WEB_VIEW(view));
	g_object_unref(view);
}

void leafenTabGo(void *window, const char *id, const char *address) {
	LeafenTab *tab = leafenTabNamed(window, id);
	if (tab) webkit_web_view_load_uri(tab->view, address);
}

void leafenTabRun(void *window, const char *id, const char *script) {
	LeafenTab *tab = leafenTabNamed(window, id);
	if (tab) webkit_web_view_evaluate_javascript(tab->view, script, -1, NULL, NULL, NULL, NULL, NULL);
}

// leafenEndComposing ends text being composed in a tab, or in the page shown
// for "", as it stands.
void leafenEndComposing(void *window, const char *id) {
	LeafenTab *tab = leafenTabNamed(window, id);
	WebKitWebView *view = *id ? (tab ? tab->view : NULL) : leafenWebView(window);
	WebKitInputMethodContext *typing = view ? webkit_web_view_get_input_method_context(view) : NULL;
	if (typing) webkit_input_method_context_reset(typing);
}
