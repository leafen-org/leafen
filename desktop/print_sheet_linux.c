//go:build linux && !android

#include <math.h>
#include "web_view_linux.h"

// The sheet a page's next print window opens on (print_sheet_linux.go).

static const char *leafenSheetKey = "leafen-print-sheet";

static gboolean leafenPrints(WebKitWebView *view, WebKitPrintOperation *operation, gpointer unused) {
	GtkPageSetup *sheet = g_object_get_data(G_OBJECT(view), leafenSheetKey);
	if (sheet) {
		webkit_print_operation_set_page_setup(operation, sheet);
		g_object_set_data(G_OBJECT(view), leafenSheetKey, NULL);
	}
	// WebKit opens its print window, of the frame that asked too.
	return FALSE;
}

// leafenPaperOf is the paper of a size by its own name (A4), or a size of no
// name.
static GtkPaperSize *leafenPaperOf(double width, double height) {
	GtkPaperSize *found = NULL;
	GList *papers = gtk_paper_size_get_paper_sizes(FALSE);
	for (GList *each = papers; each && !found; each = each->next) {
		if (fabs(gtk_paper_size_get_width(each->data, GTK_UNIT_POINTS) - width) < 1.5 &&
			fabs(gtk_paper_size_get_height(each->data, GTK_UNIT_POINTS) - height) < 1.5) found = gtk_paper_size_copy(each->data);
	}
	g_list_free_full(papers, (GDestroyNotify)gtk_paper_size_free);
	return found ? found : gtk_paper_size_new_custom("leafen-sheet", "", width, height, GTK_UNIT_POINTS);
}

bool leafenPrintNextOn(void *window, double width, double height, double margin) {
	WebKitWebView *view = leafenWebView(window);
	if (!view) return false;
	bool wide = width > height;
	GtkPaperSize *paper = leafenPaperOf(wide ? height : width, wide ? width : height);
	GtkPageSetup *sheet = gtk_page_setup_new();
	gtk_page_setup_set_paper_size(sheet, paper);
	gtk_page_setup_set_orientation(sheet, wide ? GTK_PAGE_ORIENTATION_LANDSCAPE : GTK_PAGE_ORIENTATION_PORTRAIT);
	gtk_page_setup_set_top_margin(sheet, margin, GTK_UNIT_POINTS);
	gtk_page_setup_set_bottom_margin(sheet, margin, GTK_UNIT_POINTS);
	gtk_page_setup_set_left_margin(sheet, margin, GTK_UNIT_POINTS);
	gtk_page_setup_set_right_margin(sheet, margin, GTK_UNIT_POINTS);
	gtk_paper_size_free(paper);
	g_object_set_data_full(G_OBJECT(view), leafenSheetKey, sheet, g_object_unref);
	return true;
}

void leafenFollowPrints(WebKitWebView *view) { g_signal_connect(view, "print", G_CALLBACK(leafenPrints), NULL); }
