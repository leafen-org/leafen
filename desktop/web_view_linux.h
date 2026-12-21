//go:build linux && !android

#ifndef LEAFEN_WEB_VIEW_LINUX_H
#define LEAFEN_WEB_VIEW_LINUX_H

#include <stdbool.h>
#include <gtk/gtk.h>
#include <webkit/webkit.h>

// What new_window.go says an address is (newWindowKind).
enum { LeafenNewWindowRefused, LeafenNewWindowOutside, LeafenNewWindowAppPage, LeafenNewWindowPageMade };

// The web view the person sees in a window: its tab's that is shown
// (window_tabs_linux.c), else the one Wails made in it for its own page; and
// the number of a web view's window there.
WebKitWebView *leafenWebView(void *window);
WebKitWebView *leafenWindowPage(void *window);
unsigned int leafenWindowNumber(WebKitWebView *view);
void leafenNumberWebView(WebKitWebView *view, unsigned int number);

// A key of a layout whose letters aren't Latin, as the Latin letter on it.
guint leafenLatinKey(guint key, guint code);

// One web view followed (web_view_linux.c) and its downloads
// (page_downloads_linux.c).
void leafenFollowWebView(void *window, unsigned int number, bool appWindow);
void leafenServePage(WebKitWebView *view);
GtkWidget *leafenPopup(WebKitWebView *opener);
void leafenEndProcess(WebKitWebView *view);
void leafenTellReaders(WebKitWebView *view);
void leafenFollowDownloads(WebKitWebView *view);
const char *leafenAnswersTo(WebKitPolicyDecision *decision);
void leafenKeepSessionCookies(WebKitNetworkSession *session, const char *folder);
bool leafenDecideResponse(WebKitPolicyDecision *decision);

// What a page may use, as the person answers (page_asks_linux.c).
void leafenAnswerAsks(WebKitWebView *view);

// Files dropped on the page, pasted into it and asked for by its fields
// (page_files_linux.c).
void leafenTakeFiles(WebKitWebView *view);
bool leafenPasteFiles(unsigned int window);

// The sheet a page's next print is on (print_sheet_linux.c).
void leafenFollowPrints(WebKitWebView *view);

// The name a page's PDF to print is downloaded under (print_pdf_linux.c).
#define leafenPrintName "leafen-print.pdf"
bool leafenPrintsDownload(WebKitDownload *download, const char *suggested);

// Whether misspelt words are underlined (text_menu_linux.c).
void leafenCheckSpelling(bool on);

// The app's own pages are at the packaged client's address.
bool leafenOwnPage(const char *address);

#endif
