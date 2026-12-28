// The Latin letters' font of a Word file's text, for the light view
// (light.js). A run, or a style, may name a font for its East Asian letters
// alone (바탕 for the Hangul of a text whose English stays in Calibri): its
// other letters then go on in the font named above it, by its styles or the
// document's. docx-preview writes one font list a run, which stands in place
// of the whole of the one above, so such a run's English was drawn in the
// East Asian font. Each is given the Latin font it goes on in, by name,
// before docx-preview reads the file. And the theme's fonts, which most of a
// Word file's text is set in, are said by name to it: it knows the theme's
// Latin fonts alone, so East Asian text set in the theme's 바탕, ＭＳ 明朝 or
// 宋体 was drawn in the plain face of a text that names none. One said both by
// its name and as the theme's, as a program that changed the name alone leaves
// it, is the theme's, where docx-preview goes by the name.

/** A font named for East Asian letters and none for Latin ones, in a part as it is written. */
const EAST_ASIAN_ALONE = /<\w+:rFonts\b(?![^>]*:ascii(?:Theme)?=)[^>]*:eastAsia=/u;

/** A font said as the theme's that docx-preview doesn't draw as such: an East Asian one's, or one said by its name too. */
const AS_THEMES = /<\w+:rFonts\b[^>]*(?::eastAsiaTheme=|:asciiTheme="\w+EastAsia"|:ascii=[^>]*:asciiTheme=|:asciiTheme=[^>]*:ascii=)/u;
/** What a theme calls the East Asian letters of a language, for its font of them. */
const LETTERS = [[/^ko/iu, "Hang"], [/^ja/iu, "Jpan"], [/^zh-(?:tw|hk|mo|hant)/iu, "Hant"], [/^zh/iu, "Hans"]];

const inside = (element, name) => [...(element?.children ?? [])].find((child) => child.localName === name);
const attribute = (element, name) => element?.getAttributeNS(element.namespaceURI, name) || null;
const read = (xml) => new DOMParser().parseFromString(xml, "application/xml");
const broken = (part) => part.getElementsByTagName("parsererror").length > 0;
/** The fonts a run's or a style's own properties name for Latin letters, null where they name none. */
const latinOf = (holder) => {
  const fonts = inside(inside(holder, "rPr"), "rFonts");
  const [ascii, asciiTheme] = [attribute(fonts, "ascii"), attribute(fonts, "asciiTheme")];
  return ascii || asciiTheme ? { ascii, asciiTheme } : null;
};

/** Says a font of a run or a style by name. */
const say = (fonts, key, value) => fonts.setAttributeNS(fonts.namespaceURI, `${fonts.prefix ? `${fonts.prefix}:` : ""}${key}`, value);

/** Gives fonts named for East Asian letters alone the Latin ones. */
function name(fonts, latin) {
  if (!latin || attribute(fonts, "ascii") || attribute(fonts, "asciiTheme")) return;
  for (const [key, value] of Object.entries(latin)) if (value) say(fonts, key, value);
}

/**
 * The name of a font a document's theme has, by what a run or a style calls it (minorHAnsi, majorEastAsia): for East
 * Asian letters the one it has for all of them, else for those of the document's language. Nothing where it names none.
 */
async function themeOf(zip) {
  const [theme, settings] = await Promise.all([/^word\/theme\/theme\d*\.xml$/u, /^word\/settings\.xml$/u].map(async (part) => read((await zip.file(part)[0]?.async("string")) || "<none/>")));
  const all = theme.getElementsByTagNameNS("*", "fontScheme")[0];
  const language = attribute(settings.getElementsByTagNameNS("*", "themeFontLang")[0], "eastAsia") ?? "";
  const letters = LETTERS.find(([says]) => says.test(language))?.[1];
  return (called) => {
    const fonts = inside(all, called.startsWith("major") ? "majorFont" : "minorFont");
    if (!called.endsWith("EastAsia")) return called.endsWith("Bidi") ? "" : inside(fonts, "latin")?.getAttribute("typeface");
    const theirs = [...(fonts?.children ?? [])].find((font) => letters && font.getAttribute("script") === letters);
    return inside(fonts, "ea")?.getAttribute("typeface") || theirs?.getAttribute("typeface");
  };
}

/** What gives each font of a part of the file (its XML) said as the theme's the name of the theme's, where docx-preview needs it. */
function asTheme(zip) {
  let theme;
  return async (xml) => {
    if (!AS_THEMES.test(xml)) return xml;
    const part = read(xml);
    if (broken(part)) return xml;
    theme ??= await themeOf(zip);
    for (const fonts of part.getElementsByTagNameNS("*", "rFonts")) {
      for (const key of ["ascii", "eastAsia"]) {
        const called = attribute(fonts, `${key}Theme`);
        const eastAsian = called?.endsWith("EastAsia");
        const named = called && (eastAsian || attribute(fonts, key)) && theme(called);
        if (named) say(fonts, key, named);
        // Latin letters set in the theme's East Asian font, which docx-preview has no name for: said, it voids the whole list.
        if (eastAsian && key === "ascii") fonts.removeAttributeNS(fonts.namespaceURI, "asciiTheme");
      }
    }
    return new XMLSerializer().serializeToString(part);
  };
}

/**
 * What gives each run of a part of the file (its XML) that names a font for East Asian letters alone the Latin font its
 * styles or the document's give it, as Word goes on in, and a font said twice the theme's (asTheme); the part as it was
 * where none does. The file's styles that do so are given theirs in the zip at once: `changed` is told.
 */
export async function latinNamer(zip, changed) {
  const themed = asTheme(zip);
  const kept = (await zip.file("word/styles.xml")?.async("string")) ?? "";
  const written = await themed(kept);
  if (written !== kept) {
    zip.file("word/styles.xml", written);
    changed();
  }
  const styles = written ? read(written) : null;
  const byId = new Map(styles && !broken(styles) ? [...styles.getElementsByTagNameNS("*", "style")].map((style) => [attribute(style, "styleId"), style]) : []);
  const usual = [...byId.values()].find((style) => attribute(style, "type") === "paragraph" && /^(?:1|true|on)$/u.test(attribute(style, "default") ?? ""));
  const whole = latinOf(styles && inside(inside(styles.documentElement, "docDefaults"), "rPrDefault"));
  /** The Latin fonts a style gives, by itself or by those it is based on. */
  const given = (style) => {
    for (const seen = new Set(); style && !seen.has(style); style = byId.get(attribute(inside(style, "basedOn"), "val"))) {
      const latin = latinOf(style);
      if (latin) return latin;
      seen.add(style);
    }
    return null;
  };
  if (EAST_ASIAN_ALONE.test(written) && byId.size) {
    // Read as they were written, then named: one named first would stand for its base in those based on it.
    const own = [...byId.values()].map((style) => [inside(inside(style, "rPr"), "rFonts"), given(style) ?? whole]).filter(([fonts]) => fonts);
    for (const [fonts, latin] of own) name(fonts, latin);
    zip.file("word/styles.xml", new XMLSerializer().serializeToString(styles));
    changed();
  }
  return async (own) => {
    const xml = await themed(own);
    if (!EAST_ASIAN_ALONE.test(xml)) return xml;
    const part = read(xml);
    if (broken(part)) return xml;
    for (const run of part.getElementsByTagNameNS("*", "r")) {
      const properties = inside(run, "rPr");
      const fonts = inside(properties, "rFonts");
      if (!fonts || !attribute(fonts, "eastAsia")) continue;
      let paragraph = run.parentElement;
      while (paragraph && paragraph.localName !== "p") paragraph = paragraph.parentElement;
      const styled = (holder, by) => byId.get(attribute(inside(holder, by), "val"));
      name(fonts, given(styled(properties, "rStyle")) ?? given(styled(inside(paragraph, "pPr"), "pStyle") ?? usual) ?? whole);
    }
    return new XMLSerializer().serializeToString(part);
  };
}
