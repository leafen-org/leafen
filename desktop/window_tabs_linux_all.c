//go:build linux && !android

#include "window_tabs_linux.h"

extern void leafenAllTabsClosed(void);

// The window of every tab (window_tabs_all.go) on Linux: a Wayland desktop
// puts an app's window where it likes, so the page of that window, which
// itself is never shown, is in a popover under the row's button instead, as
// large as the window is told to be.

static const char *leafenAllTabsKey = "leafen-all-tabs";

// The popover is as large as the floor under the page: a web view asks for as
// much as it has, and would never get smaller.
static void leafenAllTabsSized(GObject *made, GParamSpec *property, gpointer floor) {
	int width = 0, height = 0;
	gtk_window_get_default_size(GTK_WINDOW(made), &width, &height);
	if (width > 0 && height > 0) gtk_widget_set_size_request(GTK_WIDGET(floor), width, height);
}

static void leafenAllTabsClose(GtkPopover *popover, gpointer unused) { leafenAllTabsClosed(); }

// leafenShowAllTabs shows the page of the window `made` under a place in the
// row's page of `window`, with the keys.
void leafenShowAllTabs(void *window, void *made, double end, double foot) {
	LeafenTab *tab = leafenTabNamed(window, leafenRowTab);
	GtkWidget *popover = g_object_get_data(G_OBJECT(made), leafenAllTabsKey);
	if (!tab) return;
	GtkWidget *row = leafenTabsOf(window)->row;
	if (!popover) {
		GtkWidget *view = GTK_WIDGET(leafenWindowPage(made));
		GtkWidget *over = gtk_overlay_new(), *floor = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
		popover = gtk_popover_new();
		gtk_widget_add_css_class(popover, "leafen-all-tabs");
		gtk_popover_set_has_arrow(GTK_POPOVER(popover), FALSE);
		gtk_popover_set_position(GTK_POPOVER(popover), GTK_POS_BOTTOM);
		gtk_widget_set_halign(popover, GTK_ALIGN_END);
		g_object_ref(view);
		gtk_box_remove(GTK_BOX(gtk_widget_get_parent(view)), view);
		gtk_overlay_set_child(GTK_OVERLAY(over), floor);
		gtk_overlay_add_overlay(GTK_OVERLAY(over), view);
		gtk_popover_set_child(GTK_POPOVER(popover), over);
		g_object_unref(view);
		g_object_set_data(G_OBJECT(popover), leafenAllTabsKey, view);
		leafenAllTabsSized(G_OBJECT(made), NULL, floor);
		g_signal_connect(made, "notify::default-height", G_CALLBACK(leafenAllTabsSized), floor);
		g_signal_connect(popover, "closed", G_CALLBACK(leafenAllTabsClose), NULL);
		gtk_widget_set_parent(popover, row);
		g_object_set_data(G_OBJECT(made), leafenAllTabsKey, popover);
	}
	graphene_point_t at = GRAPHENE_POINT_INIT(end, foot);
	if (!gtk_widget_compute_point(GTK_WIDGET(tab->view), row, &at, &at)) at = GRAPHENE_POINT_INIT(end, foot);
	gtk_popover_set_pointing_to(GTK_POPOVER(popover), &(GdkRectangle){at.x - 1, at.y, 1, 4});
	gtk_popover_popup(GTK_POPOVER(popover));
	gtk_widget_grab_focus(g_object_get_data(G_OBJECT(popover), leafenAllTabsKey));
}

void leafenHideAllTabs(void *made) {
	GtkWidget *popover = g_object_get_data(G_OBJECT(made), leafenAllTabsKey);
	if (popover) gtk_popover_popdown(GTK_POPOVER(popover));
}
