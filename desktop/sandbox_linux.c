//go:build linux && !android

#include <stdbool.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

// The window the app shows where its own can't open (sandbox_linux.go): GTK's
// alone, with no web page in it.

static GtkWidget *leafenLine(const char *words, const char *style) {
	GtkWidget *line = gtk_label_new(words);
	gtk_label_set_wrap(GTK_LABEL(line), TRUE);
	gtk_label_set_xalign(GTK_LABEL(line), 0);
	gtk_label_set_max_width_chars(GTK_LABEL(line), 60);
	gtk_label_set_selectable(GTK_LABEL(line), FALSE);
	if (style) gtk_widget_add_css_class(line, style);
	return line;
}

typedef struct {
	GMainLoop *loop;
	bool acts;
} LeafenStop;

static void leafenStopActs(GtkButton *button, gpointer data) {
	LeafenStop *stop = data;
	stop->acts = true;
	g_main_loop_quit(stop->loop);
}

static void leafenStopCloses(GtkButton *button, gpointer data) { g_main_loop_quit(((LeafenStop *)data)->loop); }

static gboolean leafenStopClosed(GtkWindow *window, gpointer data) {
	g_main_loop_quit(((LeafenStop *)data)->loop);
	return FALSE;
}

// leafenSayStop shows why and what to do, and says whether the person pressed
// the button for it; false too where there is no screen to show it on.
bool leafenSayStop(const char *application, const char *title, const char *why, const char *what, const char *action, const char *close) {
	g_set_prgname(application);
	if (!gtk_init_check()) return false;
	LeafenStop stop = {g_main_loop_new(NULL, FALSE), false};
	GtkWidget *window = gtk_window_new(), *lines = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12), *buttons = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
	gtk_window_set_title(GTK_WINDOW(window), "Leafen");
	gtk_window_set_resizable(GTK_WINDOW(window), FALSE);
	gtk_window_set_icon_name(GTK_WINDOW(window), application);
	gtk_widget_set_margin_top(lines, 24);
	gtk_widget_set_margin_bottom(lines, 24);
	gtk_widget_set_margin_start(lines, 24);
	gtk_widget_set_margin_end(lines, 24);
	gtk_box_append(GTK_BOX(lines), leafenLine(title, "title-2"));
	gtk_box_append(GTK_BOX(lines), leafenLine(why, NULL));
	gtk_box_append(GTK_BOX(lines), leafenLine(what, NULL));
	GtkWidget *closes = gtk_button_new_with_label(close), *acts = gtk_button_new_with_label(action);
	gtk_widget_add_css_class(acts, "suggested-action");
	gtk_widget_set_halign(buttons, GTK_ALIGN_END);
	gtk_widget_set_margin_top(buttons, 12);
	gtk_box_append(GTK_BOX(buttons), closes);
	gtk_box_append(GTK_BOX(buttons), acts);
	gtk_box_append(GTK_BOX(lines), buttons);
	gtk_window_set_child(GTK_WINDOW(window), lines);
	gtk_window_set_default_widget(GTK_WINDOW(window), acts);
	g_signal_connect(acts, "clicked", G_CALLBACK(leafenStopActs), &stop);
	g_signal_connect(closes, "clicked", G_CALLBACK(leafenStopCloses), &stop);
	g_signal_connect(window, "close-request", G_CALLBACK(leafenStopClosed), &stop);
	gtk_window_present(GTK_WINDOW(window));
	gtk_widget_grab_focus(acts);
	g_main_loop_run(stop.loop);
	g_main_loop_unref(stop.loop);
	return stop.acts;
}

// leafenShareWithPages lets the pages' sandbox read a folder: an AppImage's,
// whose libraries and WebKit's own programs are in none of the folders the
// sandbox has. It is to be told before any web view is made.
void leafenShareWithPages(const char *folder) {
	webkit_web_context_add_path_to_sandbox(webkit_web_context_get_default(), folder, TRUE);
}
