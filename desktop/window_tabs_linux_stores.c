//go:build linux && !android

#include <stdlib.h>
#include "window_tabs_linux.h"

// The stores of a server's other accounts (window_tab_stores.go), each a
// session of its own with all it keeps in one folder, its cache too, so that
// removing the folder leaves nothing.

extern void leafenStoreLetGo(char *store, int gone);

// The sessions made, by their stores' names: the web views of one store share
// its session, which stays till the store goes.
static GHashTable *leafenStores;

// leafenStoreFolder is a store's folder; the caller frees it.
char *leafenStoreFolder(const char *store) {
	char *path = g_build_filename(g_get_user_data_dir(), g_get_prgname(), "stores", store, NULL);
	char *folder = strdup(path);
	g_free(path);
	return folder;
}

// leafenStoreSession is a store's session, made as a web view first needs it;
// "" is the window's own.
WebKitNetworkSession *leafenStoreSession(const char *store) {
	if (!*store) return webkit_network_session_get_default();
	if (!leafenStores) leafenStores = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, g_object_unref);
	WebKitNetworkSession *session = g_hash_table_lookup(leafenStores, store);
	if (session) return session;
	char *folder = leafenStoreFolder(store);
	char *data = g_build_filename(folder, "data", NULL), *cache = g_build_filename(folder, "cache", NULL);
	session = webkit_network_session_new(data, cache);
	leafenKeepSessionCookies(session, folder);
	g_hash_table_insert(leafenStores, g_strdup(store), session);
	g_free(cache);
	g_free(data);
	free(folder);
	return session;
}

static void leafenStoreCleared(GObject *manager, GAsyncResult *result, gpointer data) {
	char *store = data;
	bool cleared = webkit_website_data_manager_clear_finish(WEBKIT_WEBSITE_DATA_MANAGER(manager), result, NULL);
	GWeakRef kept;
	g_weak_ref_init(&kept, g_hash_table_lookup(leafenStores, store));
	g_hash_table_remove(leafenStores, store);
	// One a web view has yet isn't gone: it is the store's again.
	WebKitNetworkSession *session = g_weak_ref_get(&kept);
	g_weak_ref_clear(&kept);
	if (session) g_hash_table_insert(leafenStores, g_strdup(store), session);
	leafenStoreLetGo(store, cleared && !session);
	g_free(store);
}

// leafenLetStoreGo empties a store and lets go of its session, and tells when
// it has (leafenStoreLetGo); one no web view was in since the app began has none.
void leafenLetStoreGo(const char *store) {
	WebKitNetworkSession *session = leafenStores ? g_hash_table_lookup(leafenStores, store) : NULL;
	if (!session) {
		leafenStoreLetGo((char *)store, true);
		return;
	}
	webkit_website_data_manager_clear(webkit_network_session_get_website_data_manager(session),
		WEBKIT_WEBSITE_DATA_ALL, 0, NULL, leafenStoreCleared, g_strdup(store));
}
