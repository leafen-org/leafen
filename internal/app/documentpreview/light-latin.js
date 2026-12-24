// The Latin letters' font of a Word file's text, for the light view
// (light.js). A run, or a style, may name a font for its East Asian letters
// alone (바탕 for the Hangul of a text whose English stays in Calibri): its
// other letters then go on in the font named above it, by its styles or the
// document's. docx-preview writes one font list a run, which stands in place
// of the whole of the one above, so such a run's English was drawn in the
// East Asian font. Each is given the Latin font it goes on in, by name,
// before docx-preview reads the file.

/** A font named for East Asian letters and none for Latin ones, in a part as it is written. */
const EAST_ASIAN_ALONE = /<\w+:rFonts\b(?![^>]*:ascii(?:Theme)?=)[^>]*:eastAsia=/u;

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

/** Gives fonts named for East Asian letters alone the Latin ones. */
function name(fonts, latin) {
  if (!latin || attribute(fonts, "ascii") || attribute(fonts, "asciiTheme")) return;
  const prefix = fonts.prefix ? `${fonts.prefix}:` : "";
  for (const [key, value] of Object.entries(latin)) if (value) fonts.setAttributeNS(fonts.namespaceURI, `${prefix}${key}`, value);
}

/**
 * What gives each run of a part of the file (its XML) that names a font for East Asian letters alone the Latin font its
 * styles or the document's give it, as Word goes on in; the part as it was where none does. The file's styles that do
 * so are given theirs in the zip at once: `changed` is told.
 */
export async function latinNamer(zip, changed) {
  const written = (await zip.file("word/styles.xml")?.async("string")) ?? "";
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
  return (xml) => {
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
