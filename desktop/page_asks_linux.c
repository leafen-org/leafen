//go:build linux && !android

#include <stdlib.h>
#include "web_view_linux.h"

extern int leafenPageAsks(int asks, char *address);
extern char *leafenPageAskWord(char *key, char *address);
extern void leafenAskLocation(void *request, char *address);
extern gboolean handlePermissionRequest(WebKitWebView *view, WebKitPermissionRequest *request, uintptr_t window);

// What a page in the app's windows may use is asked here alone, for every web
// view the app has — a window's own, a tab's —, and answered by the app's
// rule (page_asks.go): WebKitGTK shows no question of its own and
// refuses what no one answers, and Wails, which would answer the camera and
// the microphone, says yes to them unasked. The camera, the microphone and
// the screen go by the person's answer to a question over the window that
// names the page's site, as a browser's, and so does the location a server's
// page asks for (page_asks_location.go); the clipboard is read by the
// person's own Paste beside the press that asked for it, as WebKit's on a
// Mac — the paste keys and the right press's Paste read it with no such ask.

// What a page asks for, and the app's answers (page_asks.go).
enum { LeafenAskCapture, LeafenAskClipboard, LeafenAskLocation, LeafenAskOther };
enum { LeafenAskRefused, LeafenAskGiven, LeafenAskPerson, LeafenAskPaste };

// ---- The camera, the microphone and the screen ----

static void leafenCaptureAnswered(GObject *dialog, GAsyncResult *result, gpointer data) {
	WebKitPermissionRequest *request = data;
	if (gtk_alert_dialog_choose_finish(GTK_ALERT_DIALOG(dialog), result, NULL) == 1) webkit_permission_request_allow(request);
	else webkit_permission_request_deny(request);
	g_object_unref(request);
}

// leafenAskCapture asks the person over the page's window; Escape, and a
// window that closes meanwhile, refuse.
static void leafenAskCapture(WebKitWebView *view, WebKitPermissionRequest *request) {
	WebKitUserMediaPermissionRequest *media = WEBKIT_USER_MEDIA_PERMISSION_REQUEST(request);
	bool audio = webkit_user_media_permission_is_for_audio_device(media), video = webkit_user_media_permission_is_for_video_device(media);
	char *asks = webkit_user_media_permission_is_for_display_device(media) ? "page.shareScreen"
		: audio && video ? "page.useCameraAndMicrophone" : video ? "page.useCamera" : "page.useMicrophone";
	GtkRoot *window = gtk_widget_get_root(GTK_WIDGET(view));
	if (!GTK_IS_WINDOW(window)) {
		webkit_permission_request_deny(request);
		return;
	}
	char *address = (char *)(webkit_web_view_get_uri(view) ?: "");
	char *question = leafenPageAskWord(asks, address), *yes = leafenPageAskWord("page.allow", address),
		*no = leafenPageAskWord("page.dontAllow", address);
	GtkAlertDialog *dialog = gtk_alert_dialog_new("%s", question);
	gtk_alert_dialog_set_buttons(dialog, (const char *const[]){no, yes, NULL});
	gtk_alert_dialog_set_cancel_button(dialog, 0);
	gtk_alert_dialog_set_default_button(dialog, 1);
	gtk_alert_dialog_set_modal(dialog, TRUE);
	gtk_alert_dialog_choose(dialog, GTK_WINDOW(window), NULL, leafenCaptureAnswered, g_object_ref(request));
	g_object_unref(dialog);
	free(question);
	free(yes);
	free(no);
}

// ---- The clipboard ----

// Where the pointer is over a web view, for the Paste beside the press there.
static const char *leafenPointerKey = "leafen-pointer";

typedef struct {
	bool over;
	double x, y;
} LeafenPointer;

static void leafenPointerMoves(GtkEventControllerMotion *motion, double x, double y, gpointer data) {
	*(LeafenPointer *)data = (LeafenPointer){true, x, y};
}

static void leafenPointerLeaves(GtkEventControllerMotion *motion, gpointer data) { ((LeafenPointer *)data)->over = false; }

// LeafenPasteAsk is a Paste shown now, for a page's ask to read the clipboard.
typedef struct {
	WebKitPermissionRequest *request;
	WebKitWebView *view;
	GtkWidget *popover;
	bool answered, ending;
} LeafenPasteAsk;

// The Paste gone, pressed or not: what wasn't pressed is refused.
static gboolean leafenPasteEnds(gpointer data) {
	LeafenPasteAsk *ask = data;
	if (!ask->answered) webkit_permission_request_deny(ask->request);
	if (gtk_widget_get_parent(ask->popover)) gtk_widget_unparent(ask->popover);
	g_object_unref(ask->popover);
	g_object_unref(ask->request);
	g_object_unref(ask->view);
	g_free(ask);
	return G_SOURCE_REMOVE;
}

static void leafenPasteCloses(GtkPopover *popover, gpointer data) {
	LeafenPasteAsk *ask = data;
	if (ask->ending) return;
	ask->ending = true;
	g_idle_add(leafenPasteEnds, ask);
}

static void leafenPastePressed(GtkButton *button, gpointer data) {
	LeafenPasteAsk *ask = data;
	if (ask->answered) return;
	ask->answered = true;
	webkit_permission_request_allow(ask->request);
	gtk_popover_popdown(GTK_POPOVER(ask->popover));
}

// leafenAskPaste shows a Paste where the pointer is over the page, else at
// the top of its middle; a press anywhere else, and Escape, refuse.
static void leafenAskPaste(WebKitWebView *view, WebKitPermissionRequest *request) {
	if (!gtk_widget_get_mapped(GTK_WIDGET(view))) {
		webkit_permission_request_deny(request);
		return;
	}
	LeafenPasteAsk *ask = g_new0(LeafenPasteAsk, 1);
	ask->request = g_object_ref(request);
	ask->view = g_object_ref(view);
	char *words = leafenPageAskWord("menu.edit.paste", (char *)(webkit_web_view_get_uri(view) ?: ""));
	GtkWidget *paste = gtk_button_new_with_label(words);
	free(words);
	gtk_widget_add_css_class(paste, "flat");
	g_signal_connect(paste, "clicked", G_CALLBACK(leafenPastePressed), ask);
	ask->popover = gtk_popover_new();
	gtk_popover_set_child(GTK_POPOVER(ask->popover), paste);
	gtk_popover_set_default_widget(GTK_POPOVER(ask->popover), paste);
	gtk_popover_set_has_arrow(GTK_POPOVER(ask->popover), FALSE);
	gtk_popover_set_position(GTK_POPOVER(ask->popover), GTK_POS_BOTTOM);
	gtk_widget_set_parent(ask->popover, GTK_WIDGET(view));
	g_object_ref(ask->popover);
	LeafenPointer *pointer = g_object_get_data(G_OBJECT(view), leafenPointerKey);
	GdkRectangle at = pointer && pointer->over ? (GdkRectangle){pointer->x, pointer->y, 1, 1}
		: (GdkRectangle){gtk_widget_get_width(GTK_WIDGET(view)) / 2, 0, 1, 1};
	gtk_popover_set_pointing_to(GTK_POPOVER(ask->popover), &at);
	g_signal_connect(ask->popover, "closed", G_CALLBACK(leafenPasteCloses), ask);
	gtk_popover_popup(GTK_POPOVER(ask->popover));
	gtk_widget_grab_focus(paste);
}

// ---- The location ----

// leafenLocationSaid gives what the person said of the location to the
// request held for it.
void leafenLocationSaid(void *held, bool yes) {
	WebKitPermissionRequest *request = held;
	if (yes) webkit_permission_request_allow(request);
	else webkit_permission_request_deny(request);
	g_object_unref(request);
}

// ---- Every ask ----

static gboolean leafenPermits(WebKitWebView *view, WebKitPermissionRequest *request, gpointer unused) {
	int asks = WEBKIT_IS_USER_MEDIA_PERMISSION_REQUEST(request) ? LeafenAskCapture
		: WEBKIT_IS_CLIPBOARD_PERMISSION_REQUEST(request) ? LeafenAskClipboard
		: WEBKIT_IS_GEOLOCATION_PERMISSION_REQUEST(request) ? LeafenAskLocation : LeafenAskOther;
	// The rest WebKit answers its own way.
	if (asks == LeafenAskOther) return FALSE;
	switch (leafenPageAsks(asks, (char *)(webkit_web_view_get_uri(view) ?: ""))) {
	case LeafenAskGiven:
		webkit_permission_request_allow(request);
		break;
	case LeafenAskPerson:
		if (asks == LeafenAskLocation) leafenAskLocation(g_object_ref(request), (char *)(webkit_web_view_get_uri(view) ?: ""));
		else leafenAskCapture(view, request);
		break;
	case LeafenAskPaste:
		leafenAskPaste(view, request);
		break;
	default:
		webkit_permission_request_deny(request);
	}
	return TRUE;
}

// leafenAnswerAsks has a web view's page ask the app alone for what it may
// use: an answer Wails hung on its own web view goes first.
void leafenAnswerAsks(WebKitWebView *view) {
	g_signal_handlers_disconnect_matched(view, G_SIGNAL_MATCH_FUNC, 0, 0, NULL, (gpointer)handlePermissionRequest, NULL);
	g_signal_connect(view, "permission-request", G_CALLBACK(leafenPermits), NULL);
	GtkEventController *motion = gtk_event_controller_motion_new();
	LeafenPointer *pointer = g_new0(LeafenPointer, 1);
	g_object_set_data_full(G_OBJECT(view), leafenPointerKey, pointer, g_free);
	gtk_event_controller_set_propagation_phase(motion, GTK_PHASE_CAPTURE);
	g_signal_connect(motion, "enter", G_CALLBACK(leafenPointerMoves), pointer);
	g_signal_connect(motion, "motion", G_CALLBACK(leafenPointerMoves), pointer);
	g_signal_connect(motion, "leave", G_CALLBACK(leafenPointerLeaves), pointer);
	gtk_widget_add_controller(GTK_WIDGET(view), motion);
}
