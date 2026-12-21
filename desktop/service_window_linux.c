//go:build linux && !android

#include "window_tabs_linux.h"

extern void leafenWindowKey(int key);

// The app window's own keys (service_window_linux.go), and what the desktop
// gives it: its dark style and the front.

enum { LeafenKeyReload, LeafenKeyReloadAll, LeafenKeyBack, LeafenKeyForward, LeafenKeyFullScreen,
	LeafenKeyZoomIn, LeafenKeyZoomOut, LeafenKeyZoomReset };

// leafenLatinKey is a key of a layout whose letters aren't Latin as the Latin
// letter on it in the computer's other layouts; any other as it is.
guint leafenLatinKey(guint key, guint code) {
	if (key <= 0xff || !gdk_keyval_to_unicode(key)) return key;
	GdkKeymapKey *keys = NULL;
	guint *values = NULL;
	int count = 0;
	if (gdk_display_map_keycode(gdk_display_get_default(), code, &keys, &values, &count)) {
		for (int each = 0; each < count; each++) {
			if (keys[each].level == 0 && values[each] >= 'a' && values[each] <= 'z') {
				key = values[each];
				break;
			}
		}
	}
	g_free(keys);
	g_free(values);
	return key;
}

// The window's keys a browser answers itself, before the page hears them.
static gboolean leafenKeyPressed(GtkEventControllerKey *controller, guint key, guint code, GdkModifierType state, gpointer unused) {
	state &= GDK_CONTROL_MASK | GDK_SHIFT_MASK | GDK_ALT_MASK | GDK_SUPER_MASK;
	bool ctrl = state & GDK_CONTROL_MASK, shift = state & GDK_SHIFT_MASK, alt = state & GDK_ALT_MASK;
	key = gdk_keyval_to_lower(ctrl ? leafenLatinKey(key, code) : key);
	int does = -1;
	if (state & GDK_SUPER_MASK) return FALSE;
	if (!alt && ((key == GDK_KEY_v && ctrl && !shift) || (key == GDK_KEY_Insert && shift && !ctrl))) {
		// Files and a picture on the clipboard are the app's to paste.
		GtkWidget *window = gtk_event_controller_get_widget(GTK_EVENT_CONTROLLER(controller));
		WebKitWebView *view = leafenWebView(window);
		return view && gtk_widget_has_focus(GTK_WIDGET(view)) && leafenPasteFiles(leafenWindowNumber(view));
	}
	if (key == GDK_KEY_F5 && !alt) does = ctrl || shift ? LeafenKeyReloadAll : LeafenKeyReload;
	else if (key == GDK_KEY_r && ctrl && !alt) does = shift ? LeafenKeyReloadAll : LeafenKeyReload;
	else if ((key == GDK_KEY_Left && alt && !ctrl && !shift) || key == GDK_KEY_Back) does = LeafenKeyBack;
	else if ((key == GDK_KEY_Right && alt && !ctrl && !shift) || key == GDK_KEY_Forward) does = LeafenKeyForward;
	else if (key == GDK_KEY_F11 && !state) does = LeafenKeyFullScreen;
	else if (!ctrl || alt) return FALSE;
	else if (key == GDK_KEY_equal || key == GDK_KEY_plus || key == GDK_KEY_KP_Add) does = LeafenKeyZoomIn;
	else if ((key == GDK_KEY_minus || key == GDK_KEY_KP_Subtract) && !shift) does = LeafenKeyZoomOut;
	else if ((key == GDK_KEY_0 || key == GDK_KEY_KP_0) && !shift) does = LeafenKeyZoomReset;
	if (does < 0) return FALSE;
	leafenWindowKey(does);
	return TRUE;
}

// leafenHearWindowKeys has a window's own keys heard.
void leafenHearWindowKeys(void *window) {
	GtkEventController *keys = gtk_event_controller_key_new();
	gtk_event_controller_set_propagation_phase(keys, GTK_PHASE_CAPTURE);
	g_signal_connect(keys, "key-pressed", G_CALLBACK(leafenKeyPressed), NULL);
	gtk_widget_add_controller(GTK_WIDGET(window), keys);
}

// leafenPageSteps takes the page the window shows back or forward.
void leafenPageSteps(void *window, bool forward) {
	WebKitWebView *view = leafenWebView(window);
	if (!view) return;
	if (forward) webkit_web_view_go_forward(view);
	else webkit_web_view_go_back(view);
}

// The zoom of the page the window shows: each tab has its own.
double leafenPageZoom(void *window) {
	WebKitWebView *view = leafenWebView(window);
	return view ? webkit_web_view_get_zoom_level(view) : 1;
}

void leafenZoomPage(void *window, double zoom) {
	WebKitWebView *view = leafenWebView(window);
	if (view) webkit_web_view_set_zoom_level(view, zoom);
}

// leafenSystemDark gives GTK, and by it WebKit, the desktop's dark style.
void leafenSystemDark(bool dark) {
	g_object_set(gtk_settings_get_default(), "gtk-application-prefer-dark-theme", (gboolean)dark, NULL);
}

// leafenFrontToken gives a window the desktop's token for the person's press,
// which its next showing brings it in front with.
void leafenFrontToken(void *window, const char *token) { gtk_window_set_startup_id(GTK_WINDOW(window), token); }
