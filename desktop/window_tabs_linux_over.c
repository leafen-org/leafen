//go:build linux && !android

#include <string.h>
#include "window_tabs_linux.h"

extern void leafenTabMenuChose(unsigned int asked, char *does);
extern void leafenTabAsked(unsigned int asked, int yes);

// What opens over the window's pages for the row of tabs, which is only as
// tall as the title bar: a tab's menu and the question before one closes,
// each GTK's own.

// ---- A tab's menu ----

// LeafenTabMenu is a menu open now: the line chosen comes after the menu has
// closed, so a closed one waits a moment for it.
typedef struct {
	unsigned int asked;
	GtkWidget *menu;
	GSimpleActionGroup *lines;
	char *does;
} LeafenTabMenu;

static gboolean leafenTabMenuEnds(gpointer data) {
	LeafenTabMenu *open = data;
	leafenTabMenuChose(open->asked, open->does ? open->does : "");
	gtk_widget_insert_action_group(gtk_widget_get_parent(open->menu), "tab", NULL);
	gtk_widget_unparent(open->menu);
	g_object_unref(open->lines);
	g_free(open->does);
	g_free(open);
	return G_SOURCE_REMOVE;
}

static void leafenTabMenuCloses(GtkPopover *menu, gpointer data) { g_timeout_add(50, leafenTabMenuEnds, data); }

static void leafenTabMenuLine(GSimpleAction *line, GVariant *unused, gpointer data) {
	LeafenTabMenu *open = data;
	g_free(open->does);
	open->does = g_strdup(g_action_get_name(G_ACTION(line)));
}

// leafenShowTabMenu opens a menu at a place in the row's page. `lines` are
// its lines, four texts each — what it does, its words, its keys as GTK
// writes them, "off" for one that can't be pressed now — and one whose words
// are "" begins a new part; `count` is how many lines there are.
void leafenShowTabMenu(void *window, unsigned int asked, const char **lines, int count, double x, double y) {
	LeafenTab *row = leafenTabNamed(window, leafenRowTab);
	if (!row) {
		leafenTabMenuChose(asked, "");
		return;
	}
	LeafenTabMenu *open = g_new0(LeafenTabMenu, 1);
	open->asked = asked;
	open->lines = g_simple_action_group_new();
	GMenu *menu = g_menu_new(), *part = g_menu_new();
	for (int each = 0; each < count; each++) {
		const char *does = lines[each * 4], *words = lines[each * 4 + 1], *keys = lines[each * 4 + 2], *off = lines[each * 4 + 3];
		if (!*words) {
			g_menu_append_section(menu, NULL, G_MENU_MODEL(part));
			g_object_unref(part);
			part = g_menu_new();
			continue;
		}
		GSimpleAction *action = g_simple_action_new(does, NULL);
		g_simple_action_set_enabled(action, !*off);
		g_signal_connect(action, "activate", G_CALLBACK(leafenTabMenuLine), open);
		g_action_map_add_action(G_ACTION_MAP(open->lines), G_ACTION(action));
		g_object_unref(action);
		// The words are the person's language's, an underline in them too.
		char **pieces = g_strsplit(words, "_", -1), *label = g_strjoinv("__", pieces), *named = g_strdup_printf("tab.%s", does);
		GMenuItem *item = g_menu_item_new(label, named);
		if (*keys) g_menu_item_set_attribute(item, "accel", "s", keys);
		g_menu_append_item(part, item);
		g_object_unref(item);
		g_free(named);
		g_free(label);
		g_strfreev(pieces);
	}
	g_menu_append_section(menu, NULL, G_MENU_MODEL(part));
	g_object_unref(part);
	GtkWidget *over = GTK_WIDGET(leafenTabsOf(window)->row);
	open->menu = gtk_popover_menu_new_from_model(G_MENU_MODEL(menu));
	g_object_unref(menu);
	gtk_widget_insert_action_group(over, "tab", G_ACTION_GROUP(open->lines));
	gtk_widget_set_parent(open->menu, over);
	graphene_point_t at = GRAPHENE_POINT_INIT(x, y);
	if (!gtk_widget_compute_point(GTK_WIDGET(row->view), over, &at, &at)) at = GRAPHENE_POINT_INIT(x, y);
	gtk_popover_set_pointing_to(GTK_POPOVER(open->menu), &(GdkRectangle){at.x, at.y, 1, 1});
	gtk_popover_set_has_arrow(GTK_POPOVER(open->menu), FALSE);
	gtk_popover_set_position(GTK_POPOVER(open->menu), GTK_POS_BOTTOM);
	gtk_widget_set_halign(open->menu, gtk_widget_get_direction(over) == GTK_TEXT_DIR_RTL ? GTK_ALIGN_END : GTK_ALIGN_START);
	g_signal_connect(open->menu, "closed", G_CALLBACK(leafenTabMenuCloses), open);
	gtk_popover_popup(GTK_POPOVER(open->menu));
}

// ---- The question before a tab closes ----

static void leafenTabAnswered(GObject *dialog, GAsyncResult *result, gpointer asked) {
	leafenTabAsked(GPOINTER_TO_UINT(asked), gtk_alert_dialog_choose_finish(GTK_ALERT_DIALOG(dialog), result, NULL) == 1);
}

// leafenAskOver asks over the window; Escape, and a window that closes, keep
// the tab.
void leafenAskOver(void *window, unsigned int asked, const char *title, const char *detail, const char *yes, const char *no) {
	GtkAlertDialog *dialog = gtk_alert_dialog_new("%s", title);
	gtk_alert_dialog_set_detail(dialog, detail);
	gtk_alert_dialog_set_buttons(dialog, (const char *const[]){no, yes, NULL});
	gtk_alert_dialog_set_cancel_button(dialog, 0);
	gtk_alert_dialog_set_default_button(dialog, 1);
	gtk_alert_dialog_set_modal(dialog, TRUE);
	gtk_alert_dialog_choose(dialog, GTK_WINDOW(window), NULL, leafenTabAnswered, GUINT_TO_POINTER(asked));
	g_object_unref(dialog);
}
