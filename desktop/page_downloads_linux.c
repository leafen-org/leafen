//go:build linux && !android

#include <string.h>
#include <libsoup/soup.h>
#include "web_view_linux.h"

// ---- A page's downloads ----
//
// A page a window shows downloads a file as a page in a browser does: a link
// with download, an address answered as an attachment or as nothing a page
// can show. WebKit puts such a file in the person's Downloads folder unasked
// and says nothing; here it is saved where the person picks, as the app's
// other saves ask (files_dialog.go chooseSavePath), the dialog standing over
// the window. An answer that refuses (4xx, 5xx) saves nothing.

// leafenDecideResponse has an answer arriving saved rather than shown: an
// attachment, and the whole page's address that is nothing a page can show.
bool leafenDecideResponse(WebKitPolicyDecision *decision) {
	WebKitResponsePolicyDecision *answer = WEBKIT_RESPONSE_POLICY_DECISION(decision);
	SoupMessageHeaders *headers = webkit_uri_response_get_http_headers(webkit_response_policy_decision_get_response(answer));
	char *disposition = NULL;
	bool save = headers && soup_message_headers_get_content_disposition(headers, &disposition, NULL) && disposition &&
		!g_ascii_strcasecmp(disposition, "attachment");
	g_free(disposition);
	save = save || (webkit_response_policy_decision_is_main_frame_main_resource(answer) &&
		!webkit_response_policy_decision_is_mime_type_supported(answer));
	if (save) webkit_policy_decision_download(decision);
	return save;
}

static void leafenPlaceChosen(GObject *dialog, GAsyncResult *result, gpointer data) {
	WebKitDownload *download = WEBKIT_DOWNLOAD(data);
	GFile *file = gtk_file_dialog_save_finish(GTK_FILE_DIALOG(dialog), result, NULL);
	char *path = file ? g_file_get_path(file) : NULL;
	if (path) {
		// The dialog asked whether to replace a file of that name.
		webkit_download_set_allow_overwrite(download, TRUE);
		webkit_download_set_destination(download, path);
	} else {
		webkit_download_cancel(download);
	}
	g_free(path);
	if (file) g_object_unref(file);
	g_object_unref(download);
}

static gboolean leafenDownloadPlace(WebKitDownload *download, const char *suggested, gpointer unused) {
	WebKitURIResponse *answer = webkit_download_get_response(download);
	if (answer && webkit_uri_response_get_status_code(answer) >= 400) {
		webkit_download_cancel(download);
		return TRUE;
	}
	if (leafenPrintsDownload(download, suggested)) return TRUE;
	GtkFileDialog *dialog = gtk_file_dialog_new();
	gtk_file_dialog_set_initial_name(dialog, suggested && *suggested ? suggested : "download");
	WebKitWebView *view = webkit_download_get_web_view(download);
	GtkRoot *over = view ? gtk_widget_get_root(GTK_WIDGET(view)) : NULL;
	gtk_file_dialog_save(dialog, GTK_IS_WINDOW(over) ? GTK_WINDOW(over) : NULL, NULL, leafenPlaceChosen, g_object_ref(download));
	g_object_unref(dialog);
	return TRUE;
}

static void leafenDownloadStarts(WebKitNetworkSession *session, WebKitDownload *download, gpointer unused) {
	g_signal_connect(download, "decide-destination", G_CALLBACK(leafenDownloadPlace), NULL);
}

// leafenFollowDownloads hears the downloads of a web view's session, once a
// session: the app's windows share one, and a tab's store has its own.
void leafenFollowDownloads(WebKitWebView *view) {
	static const char *heard = "leafen-downloads-heard";
	WebKitNetworkSession *session = webkit_web_view_get_network_session(view);
	if (g_object_get_data(G_OBJECT(session), heard)) return;
	g_object_set_data(G_OBJECT(session), heard, (gpointer)heard);
	g_signal_connect(session, "download-started", G_CALLBACK(leafenDownloadStarts), NULL);
}
