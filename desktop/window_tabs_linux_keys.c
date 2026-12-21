//go:build linux && !android

#include <string.h>
#include "window_tabs_linux.h"

extern int leafenTabKey(char *key, int control, int alt, int shift, int pageLetBy);

// The tabs' keys (window_tab_keys.go): those that are the tabs' before the
// page hears them, heard as a key comes to the window, and those that are
// theirs only where the page let them by: WebKit gives the window a key its
// page did nothing with once more, the same event, and one that came while no
// page had the keys gets to the window's end. Ctrl+Tab never would: GTK moves
// the keys by it on the way.

// The digits of the keyboard's top row by where they are, which writes
// another character on some layouts; the number pad's aren't among them, nor
// what it is with Num Lock off.
enum { LeafenFirstDigit = 10, LeafenLastDigit = 18 };

// The most keys remembered as on their way through the page.
enum { LeafenKeysOut = 64 };

// leafenKeyName is a key as the table writes it ("B", "1", "PageUp"), "" for
// one of no name there.
static void leafenKeyName(guint key, guint code, char name[16]) {
	static const struct { guint key; const char *name; } named[] = {{GDK_KEY_Page_Up, "PageUp"}, {GDK_KEY_Page_Down, "PageDown"},
		{GDK_KEY_Tab, "Tab"}, {GDK_KEY_ISO_Left_Tab, "Tab"}, {GDK_KEY_F4, "F4"}};
	name[0] = 0;
	if (code >= LeafenFirstDigit && code <= LeafenLastDigit) {
		g_snprintf(name, 16, "%u", code - LeafenFirstDigit + 1);
		return;
	}
	key = gdk_keyval_to_upper(leafenLatinKey(key, code));
	if (key >= GDK_KEY_A && key <= GDK_KEY_Z) g_snprintf(name, 16, "%c", (char)key);
	for (guint each = 0; !name[0] && each < G_N_ELEMENTS(named); each++) {
		if (named[each].key == key) g_strlcpy(name, named[each].name, 16);
	}
}

// leafenKeyComesBack says whether a key the window sees is one it let the
// page have, which the page let by. WebKit answers for each in its turn, and
// a busy page late: the next keys are on their way to it by then — a key
// pressed with Alt before the Alt itself is back.
static bool leafenKeyComesBack(LeafenTabs *tabs, GdkEvent *event) {
	GList *known = g_queue_find(&tabs->keys, event);
	if (!known) {
		g_queue_push_tail(&tabs->keys, gdk_event_ref(event));
		if (g_queue_get_length(&tabs->keys) > LeafenKeysOut) gdk_event_unref(g_queue_pop_head(&tabs->keys));
		return false;
	}
	// Those before it the page took for itself.
	for (GdkEvent *each = NULL; each != event;) {
		each = g_queue_pop_head(&tabs->keys);
		gdk_event_unref(each);
	}
	return true;
}

// leafenKeysAgain gives the page the keys back after Ctrl+Tab: a text view
// WebKitGTK keeps inside itself takes them then, the page having taken the
// key for itself, as the messenger and the Word editor do, or not, and what
// was typed next was lost. A defect of WebKitGTK's own (2.52.6, in a bare
// window too): this goes once it is mended there. A page the key left for
// another tab is out of sight, and stays without them. The keys go to no
// widget first: taken straight back from that text view, the page has the
// keys but not its input method, and a Korean syllable typed next comes as
// Latin letters till the page is left and shown again (ibus-hangul, also in
// a bare window).
static gboolean leafenKeysAgain(gpointer window) {
	LeafenTabs *tabs = leafenTabsOf(window);
	GtkWidget *page = tabs ? tabs->tabbing : NULL;
	if (!page) return G_SOURCE_REMOVE;
	g_clear_weak_pointer(&tabs->tabbing);
	if (!gtk_widget_get_mapped(page)) return G_SOURCE_REMOVE;
	gtk_window_set_focus(GTK_WINDOW(window), NULL);
	gtk_widget_grab_focus(page);
	return G_SOURCE_REMOVE;
}

// leafenPrintShown prints the page shown, as a browser's Ctrl+P does: WebKitGTK
// has no key of its own for printing, so Ctrl+P on a page that doesn't print
// by itself — a list of files — did nothing. A page that does takes the key
// before it comes back here. The page's own print runs, so the sheet it
// prints on and what it does after are as when it prints itself.
static gboolean leafenPrintShown(LeafenTabs *tabs) {
	WebKitWebView *page = leafenWebView(tabs->window);
	if (page) webkit_web_view_evaluate_javascript(page, "window.print()", -1, NULL, NULL, NULL, NULL, NULL);
	return page != NULL;
}

static gboolean leafenTabKeyDown(GtkEventControllerKey *controller, guint key, guint code, GdkModifierType state, gpointer data) {
	LeafenTabs *tabs = data;
	bool last = gtk_event_controller_get_propagation_phase(GTK_EVENT_CONTROLLER(controller)) == GTK_PHASE_BUBBLE;
	GdkEvent *event = gtk_event_controller_get_current_event(GTK_EVENT_CONTROLLER(controller));
	if (!last && event) last = leafenKeyComesBack(tabs, event);
	// One that comes back may have been let go of since.
	if (!last && (key == GDK_KEY_Alt_R || key == GDK_KEY_ISO_Level3_Shift)) tabs->rightAlt = true;
	bool control = state & GDK_CONTROL_MASK, alt = state & GDK_ALT_MASK;
	if (control && (key == GDK_KEY_Tab || key == GDK_KEY_ISO_Left_Tab)) {
		GtkWidget *focus = gtk_window_get_focus(GTK_WINDOW(tabs->window));
		if (focus && WEBKIT_IS_WEB_VIEW(focus)) g_set_weak_pointer(&tabs->tabbing, focus);
	}
	if ((!control && !alt) || (state & GDK_SUPER_MASK) || (alt && tabs->rightAlt)) return FALSE;
	char name[16];
	leafenKeyName(key, code, name);
	if (last && control && !alt && !(state & GDK_SHIFT_MASK) && !strcmp(name, "P")) return leafenPrintShown(tabs);
	return name[0] && leafenTabKey(name, control, alt, (state & GDK_SHIFT_MASK) != 0, last);
}

static void leafenTabKeyUp(GtkEventControllerKey *controller, guint key, guint code, GdkModifierType state, gpointer data) {
	LeafenTabs *tabs = data;
	if (key == GDK_KEY_Alt_R || key == GDK_KEY_ISO_Level3_Shift) tabs->rightAlt = false;
	if (!tabs->tabbing || (key != GDK_KEY_Tab && key != GDK_KEY_ISO_Left_Tab)) return;
	g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, leafenKeysAgain, g_object_ref(tabs->window), g_object_unref);
}

// The window without the keys hears no key let go.
static void leafenTabKeysLeave(GObject *window, GParamSpec *property, gpointer data) {
	((LeafenTabs *)data)->rightAlt = false;
	leafenKeysAgain(window);
}

void leafenHearTabKeys(LeafenTabs *tabs) {
	GtkPropagationPhase phases[] = {GTK_PHASE_CAPTURE, GTK_PHASE_BUBBLE};
	for (int each = 0; each < 2; each++) {
		GtkEventController *keys = gtk_event_controller_key_new();
		gtk_event_controller_set_propagation_phase(keys, phases[each]);
		g_signal_connect(keys, "key-pressed", G_CALLBACK(leafenTabKeyDown), tabs);
		if (each == 0) g_signal_connect(keys, "key-released", G_CALLBACK(leafenTabKeyUp), tabs);
		gtk_widget_add_controller(GTK_WIDGET(tabs->window), keys);
	}
	g_signal_connect(tabs->window, "notify::is-active", G_CALLBACK(leafenTabKeysLeave), tabs);
}
