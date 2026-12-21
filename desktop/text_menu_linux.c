//go:build linux && !android

#include <dlfcn.h>
#include <string.h>
#include "web_view_linux.h"

// The right press's menu's spelling (text_menu_linux.go), from Enchant: the
// library WebKitGTK checks spelling with, which is there wherever WebKitGTK
// is, and whose word list for the person both read and add to.

typedef struct EnchantBroker EnchantBroker;
typedef struct EnchantDict EnchantDict;

static struct {
	bool looked;
	EnchantBroker *(*init)(void);
	int (*exists)(EnchantBroker *, const char *);
	EnchantDict *(*request)(EnchantBroker *, const char *);
	int (*check)(EnchantDict *, const char *, ssize_t);
	char **(*suggest)(EnchantDict *, const char *, ssize_t, size_t *);
	void (*add)(EnchantDict *, const char *, ssize_t);
	EnchantBroker *broker;
	GPtrArray *names, *dictionaries;
} leafenEnchant;

// Whether a language ("ko_KR") is written in Latin letters: an English word
// in its text reads as the language's own do, and the English dictionary
// doesn't find every one of its words misspelt.
static bool leafenLatin(const char *language) {
	static const char *others[] = {"am", "ar", "be", "bg", "bn", "el", "fa", "gu", "he", "hi", "hy", "ja", "ka", "kk", "km", "kn",
		"ko", "lo", "mk", "ml", "mn", "mr", "my", "ne", "pa", "ru", "si", "sr", "ta", "te", "th", "uk", "ur", "zh", NULL};
	for (int each = 0; others[each]; each++) {
		if (g_str_has_prefix(language, others[each]) && !g_ascii_isalpha(language[2])) return false;
	}
	return true;
}

static void leafenAddDictionary(const char *language) {
	if (!leafenEnchant.exists(leafenEnchant.broker, language)) return;
	if (g_ptr_array_find_with_equal_func(leafenEnchant.names, language, g_str_equal, NULL)) return;
	EnchantDict *dictionary = leafenEnchant.request(leafenEnchant.broker, language);
	if (!dictionary) return;
	g_ptr_array_add(leafenEnchant.names, g_strdup(language));
	g_ptr_array_add(leafenEnchant.dictionaries, dictionary);
}

// The dictionaries installed for the languages the system's locale names
// ("pt_BR", "pt"), and English beside languages written in Latin letters:
// beside Korean, it would underline every Korean word.
static bool leafenSpelling(void) {
	if (leafenEnchant.looked) return leafenEnchant.names && leafenEnchant.names->len > 0;
	leafenEnchant.looked = true;
	void *library = dlopen("libenchant-2.so.2", RTLD_LAZY);
	if (!library) return false;
	leafenEnchant.init = dlsym(library, "enchant_broker_init");
	leafenEnchant.exists = dlsym(library, "enchant_broker_dict_exists");
	leafenEnchant.request = dlsym(library, "enchant_broker_request_dict");
	leafenEnchant.check = dlsym(library, "enchant_dict_check");
	leafenEnchant.suggest = dlsym(library, "enchant_dict_suggest");
	leafenEnchant.add = dlsym(library, "enchant_dict_add");
	if (!leafenEnchant.init || !leafenEnchant.exists || !leafenEnchant.request || !leafenEnchant.check ||
			!leafenEnchant.suggest || !leafenEnchant.add) return false;
	leafenEnchant.broker = leafenEnchant.init();
	leafenEnchant.names = g_ptr_array_new();
	leafenEnchant.dictionaries = g_ptr_array_new();
	bool latin = true;
	for (const char *const *name = g_get_language_names(); *name; name++) {
		if (strchr(*name, '.') || strchr(*name, '@') || !strcmp(*name, "C") || !strcmp(*name, "POSIX")) continue;
		latin = latin && leafenLatin(*name);
		leafenAddDictionary(*name);
	}
	if (latin) leafenAddDictionary("en_US");
	return leafenEnchant.names->len > 0;
}

// leafenSpellingLanguages are the languages checked ("en_US,de"), "" for none;
// free it.
char *leafenSpellingLanguages(void) {
	if (!leafenSpelling()) return g_strdup("");
	GString *languages = g_string_new(NULL);
	for (guint each = 0; each < leafenEnchant.names->len; each++) {
		g_string_append_printf(languages, "%s%s", each ? "," : "", (char *)leafenEnchant.names->pdata[each]);
	}
	return g_string_free(languages, FALSE);
}

// leafenTypesUnread says whether the person types a language none of the
// dictionaries reads, by an input method — Korean, Japanese or Chinese on a
// desktop in English: GNOME's list of the ways to type names IBus's, and
// Fcitx says so in the environment.
static bool leafenTypesUnread(void) {
	for (guint each = 0; each < leafenEnchant.names->len; each++) {
		if (!leafenLatin(leafenEnchant.names->pdata[each])) return false;
	}
	const char *method = g_getenv("XMODIFIERS");
	if (method && strstr(method, "fcitx")) return true;
	GSettingsSchema *known = g_settings_schema_source_lookup(g_settings_schema_source_get_default(), "org.gnome.desktop.input-sources", TRUE);
	if (!known) return false;
	GSettings *settings = g_settings_new_full(known, NULL, NULL);
	GVariant *sources = g_settings_get_value(settings, "sources");
	const char *kind = NULL, *name = NULL;
	bool typed = false;
	GVariantIter each;
	g_variant_iter_init(&each, sources);
	while (!typed && g_variant_iter_next(&each, "(&s&s)", &kind, &name)) typed = !strcmp(kind, "ibus") && !g_str_has_prefix(name, "xkb:");
	g_variant_unref(sources);
	g_object_unref(settings);
	g_settings_schema_unref(known);
	return typed;
}

// leafenSpellingReads says whether a dictionary here reads what the person
// writes: the window's language ("ko", "pt-BR"), by its own dictionary or by
// any where both are written in Latin letters, and what they type by an
// input method.
bool leafenSpellingReads(const char *language) {
	if (!leafenSpelling() || leafenTypesUnread()) return false;
	bool latin = leafenLatin(language);
	for (guint each = 0; each < leafenEnchant.names->len; each++) {
		const char *name = leafenEnchant.names->pdata[each];
		if (!g_ascii_strncasecmp(name, language, 2) || (latin && leafenLatin(name))) return true;
	}
	return false;
}

// leafenCheckSpelling has the pages' misspelt words underlined, in those
// languages, or not; typing is never changed. WebKitGTK leaves it off.
void leafenCheckSpelling(bool on) {
	WebKitWebContext *context = webkit_web_context_get_default();
	if (!leafenSpelling()) return;
	GPtrArray *languages = g_ptr_array_new();
	for (guint each = 0; each < leafenEnchant.names->len; each++) g_ptr_array_add(languages, leafenEnchant.names->pdata[each]);
	g_ptr_array_add(languages, NULL);
	webkit_web_context_set_spell_checking_languages(context, (const char *const *)languages->pdata);
	webkit_web_context_set_spell_checking_enabled(context, on);
	g_ptr_array_free(languages, TRUE);
}

// leafenMisspelt says whether no dictionary knows the word, as the underline
// has it.
bool leafenMisspelt(const char *word) {
	if (!leafenSpelling()) return false;
	for (guint each = 0; each < leafenEnchant.dictionaries->len; each++) {
		if (leafenEnchant.check(leafenEnchant.dictionaries->pdata[each], word, -1) == 0) return false;
	}
	return true;
}

// leafenSpellingGuesses are the dictionaries' corrections for a word, each
// once; free them with leafenFreeGuesses.
char **leafenSpellingGuesses(const char *word, size_t *count) {
	GPtrArray *guesses = g_ptr_array_new();
	for (guint each = 0; leafenSpelling() && each < leafenEnchant.dictionaries->len; each++) {
		size_t found = 0;
		char **suggested = leafenEnchant.suggest(leafenEnchant.dictionaries->pdata[each], word, -1, &found);
		for (size_t place = 0; place < found; place++) {
			if (!g_ptr_array_find_with_equal_func(guesses, suggested[place], g_str_equal, NULL)) {
				g_ptr_array_add(guesses, g_strdup(suggested[place]));
			}
		}
		g_strfreev(suggested);
	}
	*count = guesses->len;
	g_ptr_array_add(guesses, NULL);
	return (char **)g_ptr_array_free(guesses, FALSE);
}

void leafenFreeGuesses(char **guesses) { g_strfreev(guesses); }

// leafenLearnSpelling adds a word to the person's own list for the first of
// those languages.
bool leafenLearnSpelling(const char *word) {
	if (!leafenSpelling() || !*word) return false;
	leafenEnchant.add(leafenEnchant.dictionaries->pdata[0], word, -1);
	return true;
}

// leafenEditInPage runs one of WebKit's editing commands ("Cut") in the
// window's page.
void leafenEditInPage(void *window, const char *command) {
	WebKitWebView *view = leafenWebView(window);
	if (view) webkit_web_view_execute_editing_command(view, command);
}

// leafenPasteInPage pastes as Ctrl+V does: the clipboard's files or picture
// too (page_files_linux.c).
void leafenPasteInPage(void *window) {
	WebKitWebView *view = leafenWebView(window);
	if (view && !leafenPasteFiles(leafenWindowNumber(view))) leafenEditInPage(window, WEBKIT_EDITING_COMMAND_PASTE);
}

// leafenCanPaste says the clipboard holds text, a picture or files.
bool leafenCanPaste(void) {
	GdkContentFormats *formats = gdk_clipboard_get_formats(gdk_display_get_clipboard(gdk_display_get_default()));
	return gdk_content_formats_contain_gtype(formats, G_TYPE_STRING) || gdk_content_formats_contain_gtype(formats, GDK_TYPE_TEXTURE) ||
		gdk_content_formats_contain_mime_type(formats, "text/plain;charset=utf-8") ||
		gdk_content_formats_contain_mime_type(formats, "image/png") ||
		gdk_content_formats_contain_mime_type(formats, "x-special/gnome-copied-files");
}
