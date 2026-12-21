//go:build linux && !android

#include <glib/gstdio.h>
#include <gtk/gtkunixprint.h>
#include "web_view_linux.h"

// A PDF a page hands the app to print: WebKitGTK shows a PDF but prints no
// frame of one, so the office's and the drive's pages download it under a
// name of its own (leafenPrintName), and the app sends it to the printer, or
// to a file, as it is.

typedef struct {
	char *path, *title;
	WebKitWebView *view;
} LeafenPdf;

static void leafenPdfDone(gpointer data) {
	LeafenPdf *pdf = data;
	g_unlink(pdf->path);
	g_free(pdf->path);
	g_free(pdf->title);
	g_clear_object(&pdf->view);
	g_free(pdf);
}

static void leafenPdfSent(GtkPrintJob *job, gpointer data, const GError *error) {
	if (error) g_warning("a PDF wasn't printed: %s", error->message);
}

static void leafenPdfAnswered(GtkDialog *dialog, int answer, gpointer data) {
	LeafenPdf *pdf = data;
	GtkPrintUnixDialog *asked = GTK_PRINT_UNIX_DIALOG(dialog);
	GtkPrinter *printer = answer == GTK_RESPONSE_OK ? gtk_print_unix_dialog_get_selected_printer(asked) : NULL;
	GtkPrintJob *job = NULL;
	if (printer) {
		GtkPrintSettings *settings = gtk_print_unix_dialog_get_settings(asked);
		// The file is a PDF whatever a file printer offers to make.
		gtk_print_settings_set(settings, GTK_PRINT_SETTINGS_OUTPUT_FILE_FORMAT, "pdf");
		job = gtk_print_job_new(pdf->title, printer, settings, gtk_print_unix_dialog_get_page_setup(asked));
		g_object_unref(settings);
	}
	GError *error = NULL;
	if (job && gtk_print_job_set_source_file(job, pdf->path, &error)) {
		gtk_print_job_send(job, leafenPdfSent, pdf, leafenPdfDone);
	} else {
		if (error) g_warning("a PDF wasn't printed: %s", error->message);
		g_clear_error(&error);
		leafenPdfDone(pdf);
	}
	g_clear_object(&job);
	gtk_window_destroy(GTK_WINDOW(dialog));
}

// leafenPrintPdf asks the person where to print, then prints; the file goes
// once it is printed, or isn't.
static void leafenPrintPdf(LeafenPdf *pdf) {
	GtkRoot *over = pdf->view ? gtk_widget_get_root(GTK_WIDGET(pdf->view)) : NULL;
	GtkWidget *dialog = gtk_print_unix_dialog_new(NULL, GTK_IS_WINDOW(over) ? GTK_WINDOW(over) : NULL);
	gtk_print_unix_dialog_set_manual_capabilities(GTK_PRINT_UNIX_DIALOG(dialog), GTK_PRINT_CAPABILITY_GENERATE_PDF);
	gtk_window_set_modal(GTK_WINDOW(dialog), TRUE);
	g_signal_connect(dialog, "response", G_CALLBACK(leafenPdfAnswered), pdf);
	gtk_window_present(GTK_WINDOW(dialog));
}

static void leafenPdfCame(WebKitDownload *download, gpointer data) { leafenPrintPdf(data); }

static void leafenPdfFailed(WebKitDownload *download, GError *error, gpointer data) {
	// "finished" follows a failure too.
	g_signal_handlers_disconnect_by_func(download, leafenPdfCame, data);
	leafenPdfDone(data);
}

// leafenPrintsDownload takes a download whose name says it is to be printed.
bool leafenPrintsDownload(WebKitDownload *download, const char *suggested) {
	if (g_strcmp0(suggested, leafenPrintName)) return false;
	char *path = NULL;
	int file = g_file_open_tmp("leafen-print-XXXXXX.pdf", &path, NULL);
	if (file < 0) return false;
	g_close(file, NULL);
	LeafenPdf *pdf = g_new0(LeafenPdf, 1);
	WebKitWebView *view = webkit_download_get_web_view(download);
	pdf->path = path;
	pdf->view = view ? g_object_ref(view) : NULL;
	const char *title = view ? webkit_web_view_get_title(view) : NULL;
	pdf->title = g_strdup(title && *title ? title : "Leafen");
	g_signal_connect(download, "failed", G_CALLBACK(leafenPdfFailed), pdf);
	g_signal_connect(download, "finished", G_CALLBACK(leafenPdfCame), pdf);
	webkit_download_set_allow_overwrite(download, TRUE);
	webkit_download_set_destination(download, path);
	return true;
}
