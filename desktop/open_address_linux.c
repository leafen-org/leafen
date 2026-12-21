//go:build linux && !android

#include <string.h>
#include <gtk/gtk.h>

// What an AppImage's libraries alone read (launch_linux.go), which the app
// opened is not to hear.
static const char *leafenOwnEnvironment[] = {"GSETTINGS_SCHEMA_DIR", "GTK_PATH", "GDK_PIXBUF_MODULE_FILE", "GIO_EXTRA_MODULES",
	"GST_PLUGIN_SYSTEM_PATH_1_0", "GST_PLUGIN_SCANNER_1_0", "WEBKIT_INJECTED_BUNDLE_PATH", "APPDIR", "APPIMAGE", "ARGV0", "OWD", NULL};

// leafenOpenAddress opens an address in the desktop's app for it, with the
// folders the person's own programs look in (XDG_DATA_DIRS, "" for none
// said) and the token a press outside the app's windows gave, "" for none;
// NULL once opened, else why not, to be freed.
char *leafenOpenAddress(const char *address, const char *dataFolders, const char *token) {
	GAppLaunchContext *launch = *token ? g_app_launch_context_new()
		: G_APP_LAUNCH_CONTEXT(gdk_display_get_app_launch_context(gdk_display_get_default()));
	if (*token) {
		g_app_launch_context_setenv(launch, "XDG_ACTIVATION_TOKEN", token);
		g_app_launch_context_setenv(launch, "DESKTOP_STARTUP_ID", token);
	}
	for (int each = 0; leafenOwnEnvironment[each]; each++) g_app_launch_context_unsetenv(launch, leafenOwnEnvironment[each]);
	if (*dataFolders) g_app_launch_context_setenv(launch, "XDG_DATA_DIRS", dataFolders);
	else g_app_launch_context_unsetenv(launch, "XDG_DATA_DIRS");
	GError *error = NULL;
	char *failed = NULL;
	if (!g_app_info_launch_default_for_uri(address, launch, &error)) failed = strdup(error ? error->message : "no app opens it");
	g_clear_error(&error);
	g_object_unref(launch);
	return failed;
}
