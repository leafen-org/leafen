//go:build linux && !android

#include <string.h>
#include "web_view_linux.h"

extern void leafenFilesOver(unsigned int window, char *addresses, double x, double y);
extern void leafenFilesLeave(unsigned int window);
extern void leafenFilesDropped(unsigned int window, char *addresses, double x, double y);
extern void leafenFilesPasted(unsigned int window, char *addresses);
extern void leafenPicturePasted(unsigned int window, char *type, void *bytes, size_t length, char *html);
extern void leafenFolderAsked(unsigned int window, void *request);
extern void leafenFolderPicked(unsigned int window, void *request, char *path);

// The files a person drops on the window, pastes into it and picks a folder
// of: GTK tells of them here, and page_files_linux.go gives them to the page.

static const char *leafenPageTarget = "leafen-page-drop-target";

// ---- Files dropped ----

// leafenDragsFiles says whether a drag from another app is of files on this
// computer, which a drag of a page's link or picture is not, though GTK
// calls that a list of files too.
static gboolean leafenDragsFiles(GdkDrop *drop) {
	if (gdk_drop_get_drag(drop)) return FALSE;
	GdkContentFormats *formats = gdk_drop_get_formats(drop);
	static const char *files[] = {"application/vnd.portal.filetransfer", "application/vnd.portal.files",
		"x-special/gnome-icon-list", "application/x-kde4-urilist", NULL};
	for (int each = 0; files[each]; each++) {
		if (gdk_content_formats_contain_mime_type(formats, files[each])) return TRUE;
	}
	static const char *pages[] = {"text/html", "text/x-moz-url", "_NETSCAPE_URL", NULL};
	for (int each = 0; pages[each]; each++) {
		if (gdk_content_formats_contain_mime_type(formats, pages[each])) return FALSE;
	}
	return gdk_content_formats_contain_mime_type(formats, "text/uri-list");
}

// leafenAddresses are a list's files' addresses, one a line; free them.
static char *leafenAddresses(const GValue *value) {
	GString *addresses = g_string_new(NULL);
	if (value && G_VALUE_HOLDS(value, GDK_TYPE_FILE_LIST)) {
		for (GSList *each = g_value_get_boxed(value); each; each = each->next) {
			char *address = g_file_get_uri(G_FILE(each->data));
			g_string_append_printf(addresses, "%s\n", address);
			g_free(address);
		}
	}
	return g_string_free(addresses, FALSE);
}

static unsigned int leafenWindowOf(GtkEventController *controller) {
	return leafenWindowNumber(WEBKIT_WEB_VIEW(gtk_event_controller_get_widget(controller)));
}

// A place in the web view as the page counts it.
static void leafenInPage(GtkEventController *controller, double *x, double *y) {
	double zoom = webkit_web_view_get_zoom_level(WEBKIT_WEB_VIEW(gtk_event_controller_get_widget(controller)));
	if (zoom <= 0) return;
	*x /= zoom;
	*y /= zoom;
}

static gboolean leafenFilesAccept(GtkDropTarget *target, GdkDrop *drop, gpointer unused) { return leafenDragsFiles(drop); }

static GdkDragAction leafenFilesMove(GtkDropTarget *target, double x, double y, gpointer unused) {
	const GValue *value = gtk_drop_target_get_value(target);
	if (value) {
		char *addresses = leafenAddresses(value);
		leafenInPage(GTK_EVENT_CONTROLLER(target), &x, &y);
		leafenFilesOver(leafenWindowOf(GTK_EVENT_CONTROLLER(target)), addresses, x, y);
		g_free(addresses);
	}
	return GDK_ACTION_COPY;
}

static void leafenFilesGo(GtkDropTarget *target, gpointer unused) {
	leafenFilesLeave(leafenWindowOf(GTK_EVENT_CONTROLLER(target)));
}

static gboolean leafenFilesDrop(GtkDropTarget *target, const GValue *value, double x, double y, gpointer unused) {
	char *addresses = leafenAddresses(value);
	leafenInPage(GTK_EVENT_CONTROLLER(target), &x, &y);
	leafenFilesDropped(leafenWindowOf(GTK_EVENT_CONTROLLER(target)), addresses, x, y);
	g_free(addresses);
	return TRUE;
}

// WebKit's own drop target is asked only about the drags that are not files:
// it takes a file nothing in the page takes for a page to go to.
static gboolean leafenPageAccepts(GtkDropTargetAsync *target, GdkDrop *drop, gpointer unused) {
	if (leafenDragsFiles(drop)) return FALSE;
	guint accept = g_signal_lookup("accept", GTK_TYPE_DROP_TARGET_ASYNC);
	gboolean accepts = FALSE;
	g_signal_handlers_block_by_func(target, leafenPageAccepts, NULL);
	gpointer webKit = g_object_get_data(G_OBJECT(target), leafenPageTarget);
	g_signal_handler_unblock(target, (gulong)GPOINTER_TO_SIZE(webKit));
	g_signal_emit(target, accept, 0, drop, &accepts);
	g_signal_handler_block(target, (gulong)GPOINTER_TO_SIZE(webKit));
	g_signal_handlers_unblock_by_func(target, leafenPageAccepts, NULL);
	return accepts;
}

static void leafenTakeDrops(WebKitWebView *view) {
	GListModel *controllers = gtk_widget_observe_controllers(GTK_WIDGET(view));
	guint accept = g_signal_lookup("accept", GTK_TYPE_DROP_TARGET_ASYNC);
	for (guint each = 0; each < g_list_model_get_n_items(controllers); each++) {
		GObject *controller = g_list_model_get_item(controllers, each);
		if (GTK_IS_DROP_TARGET_ASYNC(controller)) {
			gulong webKit = g_signal_handler_find(controller, G_SIGNAL_MATCH_ID, accept, 0, NULL, NULL, NULL);
			if (webKit) {
				g_object_set_data(controller, leafenPageTarget, GSIZE_TO_POINTER(webKit));
				g_signal_handler_block(controller, webKit);
				g_signal_connect(controller, "accept", G_CALLBACK(leafenPageAccepts), NULL);
			}
		}
		g_object_unref(controller);
	}
	g_object_unref(controllers);
	GtkDropTarget *target = gtk_drop_target_new(GDK_TYPE_FILE_LIST, GDK_ACTION_COPY);
	gtk_drop_target_set_preload(target, TRUE);
	gtk_event_controller_set_propagation_phase(GTK_EVENT_CONTROLLER(target), GTK_PHASE_CAPTURE);
	g_signal_connect(target, "accept", G_CALLBACK(leafenFilesAccept), NULL);
	g_signal_connect(target, "motion", G_CALLBACK(leafenFilesMove), NULL);
	g_signal_connect(target, "leave", G_CALLBACK(leafenFilesGo), NULL);
	g_signal_connect(target, "drop", G_CALLBACK(leafenFilesDrop), NULL);
	gtk_widget_add_controller(GTK_WIDGET(view), GTK_EVENT_CONTROLLER(target));
}

// ---- Files and pictures pasted ----

// LeafenPaste is a picture on its way from the clipboard, with the page it
// was copied from where it was copied from one.
typedef struct {
	unsigned int window;
	char *type;
	GBytes *picture;
} LeafenPaste;

static void leafenPictureRead(LeafenPaste *paste, char *html) {
	if (paste->picture) {
		gsize length = 0;
		gconstpointer bytes = g_bytes_get_data(paste->picture, &length);
		leafenPicturePasted(paste->window, paste->type, (void *)bytes, length, html ? html : "");
		g_bytes_unref(paste->picture);
	}
	g_free(paste->type);
	g_free(paste);
}

static void leafenHtmlRead(GObject *output, GAsyncResult *result, gpointer data) {
	char *html = NULL;
	if (g_output_stream_splice_finish(G_OUTPUT_STREAM(output), result, NULL) > 0) {
		GBytes *bytes = g_memory_output_stream_steal_as_bytes(G_MEMORY_OUTPUT_STREAM(output));
		gsize length = 0;
		gconstpointer text = g_bytes_get_data(bytes, &length);
		html = g_utf8_make_valid(text, length);
		g_bytes_unref(bytes);
	}
	leafenPictureRead(data, html);
	g_free(html);
}

static void leafenReadInto(GInputStream *input, GAsyncReadyCallback done, gpointer data) {
	GOutputStream *output = g_memory_output_stream_new_resizable();
	g_output_stream_splice_async(output, input, G_OUTPUT_STREAM_SPLICE_CLOSE_SOURCE | G_OUTPUT_STREAM_SPLICE_CLOSE_TARGET,
		G_PRIORITY_DEFAULT, NULL, done, data);
	g_object_unref(output);
	g_object_unref(input);
}

static void leafenHtmlComes(GObject *clipboard, GAsyncResult *result, gpointer data) {
	GInputStream *input = gdk_clipboard_read_finish(GDK_CLIPBOARD(clipboard), result, NULL, NULL);
	if (input) leafenReadInto(input, leafenHtmlRead, data);
	else leafenPictureRead(data, NULL);
}

// The picture is read: the page it came from is asked for too.
static void leafenThenHtml(LeafenPaste *paste) {
	GdkClipboard *clipboard = gdk_display_get_clipboard(gdk_display_get_default());
	if (paste->picture && gdk_content_formats_contain_mime_type(gdk_clipboard_get_formats(clipboard), "text/html")) {
		const char *types[] = {"text/html", NULL};
		gdk_clipboard_read_async(clipboard, types, G_PRIORITY_DEFAULT, NULL, leafenHtmlComes, paste);
		return;
	}
	leafenPictureRead(paste, NULL);
}

static void leafenPictureBytes(GObject *output, GAsyncResult *result, gpointer data) {
	LeafenPaste *paste = data;
	if (g_output_stream_splice_finish(G_OUTPUT_STREAM(output), result, NULL) > 0) {
		paste->picture = g_memory_output_stream_steal_as_bytes(G_MEMORY_OUTPUT_STREAM(output));
	}
	leafenThenHtml(paste);
}

static void leafenPictureComes(GObject *clipboard, GAsyncResult *result, gpointer data) {
	LeafenPaste *paste = data;
	const char *type = NULL;
	GInputStream *input = gdk_clipboard_read_finish(GDK_CLIPBOARD(clipboard), result, &type, NULL);
	if (!input) {
		leafenThenHtml(paste);
		return;
	}
	paste->type = g_strdup(type);
	leafenReadInto(input, leafenPictureBytes, paste);
}

static void leafenTextureComes(GObject *clipboard, GAsyncResult *result, gpointer data) {
	LeafenPaste *paste = data;
	GdkTexture *texture = gdk_clipboard_read_texture_finish(GDK_CLIPBOARD(clipboard), result, NULL);
	if (texture) {
		paste->type = g_strdup("image/png");
		paste->picture = gdk_texture_save_to_png_bytes(texture);
		g_object_unref(texture);
	}
	leafenThenHtml(paste);
}

static void leafenPastedFilesCome(GObject *clipboard, GAsyncResult *result, gpointer window) {
	char *addresses = leafenAddresses(gdk_clipboard_read_value_finish(GDK_CLIPBOARD(clipboard), result, NULL));
	leafenFilesPasted(GPOINTER_TO_UINT(window), addresses);
	g_free(addresses);
}

// leafenPasteFiles gives the window's page the files or the picture on the
// clipboard, and says whether there are any: text is WebKit's own to paste,
// with a picture of it beside it too, as a spreadsheet copies its cells.
bool leafenPasteFiles(unsigned int window) {
	GdkClipboard *clipboard = gdk_display_get_clipboard(gdk_display_get_default());
	GdkContentFormats *formats = gdk_clipboard_get_formats(clipboard);
	if (gdk_content_formats_contain_mime_type(formats, "x-special/gnome-copied-files") ||
		gdk_content_formats_contain_mime_type(formats, "application/vnd.portal.filetransfer") ||
		gdk_content_formats_contain_mime_type(formats, "application/x-kde4-urilist")) {
		gdk_clipboard_read_value_async(clipboard, GDK_TYPE_FILE_LIST, G_PRIORITY_DEFAULT, NULL, leafenPastedFilesCome, GUINT_TO_POINTER(window));
		return true;
	}
	if (gdk_content_formats_contain_mime_type(formats, "text/plain") ||
		gdk_content_formats_contain_mime_type(formats, "text/plain;charset=utf-8")) return false;
	static const char *pictures[] = {"image/png", "image/jpeg", "image/webp", "image/gif", NULL};
	for (int each = 0; pictures[each]; each++) {
		if (!gdk_content_formats_contain_mime_type(formats, pictures[each])) continue;
		LeafenPaste *paste = g_new0(LeafenPaste, 1);
		paste->window = window;
		gdk_clipboard_read_async(clipboard, pictures, G_PRIORITY_DEFAULT, NULL, leafenPictureComes, paste);
		return true;
	}
	if (!gdk_content_formats_contain_gtype(formats, GDK_TYPE_TEXTURE)) return false;
	LeafenPaste *paste = g_new0(LeafenPaste, 1);
	paste->window = window;
	gdk_clipboard_read_texture_async(clipboard, NULL, leafenTextureComes, paste);
	return true;
}

// ---- The files a page's field asks for ----

// The files a field named for them is answered with (leafenGiveFiles).
static GHashTable *leafenGiven;

void leafenGiveFiles(const char *name, const char **paths) {
	if (!leafenGiven) leafenGiven = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, (GDestroyNotify)g_strfreev);
	g_hash_table_insert(leafenGiven, g_strdup(name), g_strdupv((char **)paths));
}

static gboolean leafenChoosesFiles(WebKitWebView *view, WebKitFileChooserRequest *request, gpointer unused) {
	const char *const *types = webkit_file_chooser_request_get_mime_types(request);
	for (int each = 0; leafenGiven && types && types[each]; each++) {
		char **paths = g_hash_table_lookup(leafenGiven, types[each]);
		if (!paths) continue;
		webkit_file_chooser_request_select_files(request, (const char *const *)paths);
		g_hash_table_remove(leafenGiven, types[each]);
		return TRUE;
	}
	// Any other field's question is the person's, for a folder or for files.
	leafenFolderAsked(leafenWindowNumber(view), g_object_ref(request));
	return TRUE;
}

// LeafenPick is a field's question while the person picks for it. WebKit
// asks nothing more for any field of the page until it is answered, so it
// always is: a window closed meanwhile cancels it, where WebKit's own picker,
// not yet open then, never answered and every file field was dead after.
typedef struct {
	unsigned int number;
	WebKitFileChooserRequest *request;
	GtkWidget *window;
	GCancellable *closed;
	gulong closing;
	bool folder, many;
} LeafenPick;

static void leafenPicked(GObject *dialog, GAsyncResult *result, gpointer data) {
	LeafenPick *pick = data;
	GtkFileDialog *picker = GTK_FILE_DIALOG(dialog);
	GPtrArray *paths = g_ptr_array_new_with_free_func(g_free);
	GListModel *files = NULL;
	GFile *file = NULL;
	if (pick->folder) file = gtk_file_dialog_select_folder_finish(picker, result, NULL);
	else if (pick->many) files = gtk_file_dialog_open_multiple_finish(picker, result, NULL);
	else file = gtk_file_dialog_open_finish(picker, result, NULL);
	for (guint each = 0; files && each < g_list_model_get_n_items(files); each++) {
		GFile *one = g_list_model_get_item(files, each);
		char *path = g_file_get_path(one);
		if (path) g_ptr_array_add(paths, path);
		g_object_unref(one);
	}
	char *path = file ? g_file_get_path(file) : NULL;
	if (path) g_ptr_array_add(paths, path);
	g_clear_object(&files);
	g_clear_object(&file);
	g_signal_handler_disconnect(pick->window, pick->closing);
	if (!paths->len) {
		webkit_file_chooser_request_cancel(pick->request);
	} else if (pick->folder) {
		// The folder's files are read, then given (leafenAnswerFolder).
		leafenFolderPicked(pick->number, g_object_ref(pick->request), paths->pdata[0]);
	} else {
		g_ptr_array_add(paths, NULL);
		webkit_file_chooser_request_select_files(pick->request, (const char *const *)paths->pdata);
	}
	g_ptr_array_unref(paths);
	g_object_unref(pick->request);
	g_object_unref(pick->window);
	g_object_unref(pick->closed);
	g_free(pick);
}

static void leafenPickCloses(GtkWidget *window, gpointer closed) { g_cancellable_cancel(closed); }

// leafenAskFiles has the person pick the files, or the folder, a field asks
// for.
void leafenAskFiles(void *window, void *request, bool folder) {
	WebKitWebView *view = leafenWebView(window);
	if (!view || !gtk_widget_get_mapped(GTK_WIDGET(window))) {
		webkit_file_chooser_request_cancel(request);
		g_object_unref(request);
		return;
	}
	LeafenPick *pick = g_new0(LeafenPick, 1);
	pick->number = leafenWindowNumber(view);
	pick->request = request;
	pick->window = g_object_ref(GTK_WIDGET(window));
	pick->closed = g_cancellable_new();
	pick->closing = g_signal_connect(window, "unmap", G_CALLBACK(leafenPickCloses), pick->closed);
	pick->folder = folder;
	pick->many = webkit_file_chooser_request_get_select_multiple(request);
	GtkFileDialog *dialog = gtk_file_dialog_new();
	if (!folder) gtk_file_dialog_set_default_filter(dialog, webkit_file_chooser_request_get_mime_types_filter(request));
	if (folder) gtk_file_dialog_select_folder(dialog, GTK_WINDOW(window), pick->closed, leafenPicked, pick);
	else if (pick->many) gtk_file_dialog_open_multiple(dialog, GTK_WINDOW(window), pick->closed, leafenPicked, pick);
	else gtk_file_dialog_open(dialog, GTK_WINDOW(window), pick->closed, leafenPicked, pick);
	g_object_unref(dialog);
}

// leafenAnswerFolder gives a field the files of the folder picked, or none.
void leafenAnswerFolder(void *request, const char **paths) {
	if (paths && paths[0]) webkit_file_chooser_request_select_files(request, (const char *const *)paths);
	else webkit_file_chooser_request_cancel(request);
	g_object_unref(request);
}

// leafenTakeFiles follows the files given to a window's web view.
void leafenTakeFiles(WebKitWebView *view) {
	static const char *noteFolderField =
		"addEventListener('click', (event) => { const field = event.composedPath()[0];"
		" if (!(field instanceof HTMLInputElement) || field.type !== 'file') return;"
		" const key = Symbol.for('leafen.given-files');"
		" window[key] ||= { over: null, field: null, folder: null }; window[key].folder = field; }, true);";
	WebKitUserScript *script = webkit_user_script_new(noteFolderField, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
		WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
	webkit_user_content_manager_add_script(webkit_web_view_get_user_content_manager(view), script);
	webkit_user_script_unref(script);
	leafenTakeDrops(view);
	g_signal_connect(view, "run-file-chooser", G_CALLBACK(leafenChoosesFiles), NULL);
}
