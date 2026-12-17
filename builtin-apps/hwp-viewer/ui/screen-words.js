// A built-in app's screen words in the person's language. Leafen keeps its
// own apps' words in its catalogs (the namespace appScreens, translated with
// the rest of Leafen) and hands an app of its own the words it needs, in the
// language its screen reads, as it connects (context.words: the app's own
// under `app`, the shared modules' under `shared`); an app's ui/i18n.js says
// which words take values. A word reads with its values in place of
// {{name}}, a counted one in the form its language picks for the number
// (word_one, word_other …), as i18next reads Leafen's own.

function read(words, path) {
  return path.split(".").reduce((at, part) => (at && typeof at === "object" ? at[part] : undefined), words);
}

/** Fills a word's {{name}} places with values, a counted word in its language's form for the count. */
export function sayWord(words, locale, path, values = {}) {
  let text = read(words, path);
  if (typeof values.count === "number") {
    let form = "other";
    try { form = new Intl.PluralRules(locale || "en").select(values.count); } catch { /* the other form */ }
    text = read(words, `${path}_${form}`) ?? read(words, `${path}_other`) ?? text;
  }
  if (typeof text !== "string") return path;
  return text.replace(/\{\{(\w+)\}\}/gu, (whole, name) => (name in values ? String(values[name]) : whole));
}

/**
 * The words an app's screen used to keep in its own table, rebuilt in that
 * table's shape from the catalog's: `shape.functions` names the words that
 * take values (path to the names of their values, a count as `count`),
 * `shape.lists` those that are lists, and `shape.keys` the tables whose own
 * keys aren't names (a worker's English reason, a stored status) by the key
 * the catalog gives each.
 */
export function shapedWords(context, shape) {
  const words = context?.words?.app ?? {};
  const locale = context?.locale;
  const build = (node, path) => {
    const made = {};
    const named = Object.fromEntries(Object.entries(shape.keys[path] ?? {}).map(([own, key]) => [key, own]));
    for (const [key, value] of Object.entries(node ?? {})) {
      const plural = /^(.+)_(zero|one|two|few|many|other)$/u.exec(key);
      const base = plural ? plural[1] : key;
      const at = path ? `${path}.${base}` : base;
      const own = named[base] ?? base;
      if (shape.functions[at]) {
        const names = shape.functions[at];
        made[own] = (...values) => sayWord(words, locale, at, Object.fromEntries(names.map((name, index) => [name, values[index]])));
      } else if (shape.lists.includes(at)) {
        made[own] = Object.keys(value).sort((a, b) => Number(a.slice(4)) - Number(b.slice(4))).map((item) => value[item]);
      } else if (value && typeof value === "object") {
        made[own] = build(value, at);
      } else if (!plural) {
        made[own] = value;
      }
    }
    return made;
  };
  return build(words, "");
}

/** A shared module's words, by its name under `shared`. */
export function sharedWords(context, name) {
  return context?.words?.shared?.[name] ?? {};
}

/**
 * Says what language the screen reads in — for a screen reader's voice and
 * the letters' shapes, which Chinese, Japanese and Korean draw apart — and,
 * given one, its title: a screen's file can't say either in the person's
 * language (its title there is the app's English name), as their language
 * comes only when Leafen connects the screen.
 */
export function nameScreen(context, title) {
  document.documentElement.lang = context?.locale || "en";
  if (title) document.title = title;
}
