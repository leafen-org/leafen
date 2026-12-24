// An emoji as Word writes one it put in itself: twice, once for readers that
// know Word's newer way to name a character (w16se:symEx) and once as plain
// text for the others, and so the font it is in. The engine reads the text of
// it but not the font, which a save then left out of the file. The engine is
// handed the plain one, in the font named beside it.

const twice = /<mc:AlternateContent(?:\s[^>]*)?>\s*<mc:Choice\s[^>]*\bRequires="w16se"[^>]*?(?:\/>|>(?:(?!<\/mc:Choice>)[\s\S])*<\/mc:Choice>)\s*<mc:Fallback(?:\s[^>]*)?>((?:(?!<\/mc:Fallback>)[\s\S])*)<\/mc:Fallback>\s*<\/mc:AlternateContent>/gu;

/** A part with each such emoji once, as plain text, or null where it has none. */
export function withPlainEmoji(xml) {
  if (!xml.includes('Requires="w16se"')) return null;
  const made = xml.replace(twice, "$1");
  return made === xml ? null : made;
}
