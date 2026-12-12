/**
 * What a Word document's style table (word/styles.xml) gives the paragraphs
 * and runs that name a style, and how wide its pictures come in:
 * - a paragraph numbered by its style ("List Bullet", "List Number", or one
 *   based on them) is a list item at the level its style names, the first
 *   where it names none, as a paragraph numbered by its own properties is;
 *   numbering 0 takes the numbering away;
 * - a paragraph style named "heading 1" to "heading 9", "Title" or "Quote"
 *   is a heading or a quote whatever its id, as Word in another language
 *   gives it ("1", "a5");
 * - a run is bold, italic, struck through or underlined by its own
 *   properties, or by its character style's where it has none of its own —
 *   not by a style that one is based on; only a single underline underlines
 *   (a double, thick, dotted or words-only one, one without its kind and
 *   "none" underline nothing);
 * - a paragraph style's run formatting (a heading's bold, a quote's italic)
 *   stays the style's and marks no words.
 */

export function docxChildren(node: Element, localName: string) {
  return Array.from(node.children).filter((child) => child.localName === localName);
}

export function docxChild(node: Element | undefined, localName: string) {
  return node ? docxChildren(node, localName)[0] : undefined;
}

export function docxAttribute(node: Element | undefined, name: string) {
  return node?.getAttribute(`w:${name}`) ?? node?.getAttribute(name) ?? "";
}

/** A style of the table: its name, the style it is based on, its numbering where it names one, and its run properties. */
export type DocxStyle = { name: string; basedOn: string; numId?: string; level?: string; run?: Element };

/** The document's styles by their id; none without a table. */
export function readDocxStyles(table: Document | null) {
  const styles = new Map<string, DocxStyle>();
  for (const style of Array.from(table?.getElementsByTagName("*") ?? []).filter((node) => node.localName === "style")) {
    const numbering = docxChild(docxChild(style, "pPr"), "numPr");
    styles.set(docxAttribute(style, "styleId"), {
      name: docxAttribute(docxChild(style, "name"), "val"),
      basedOn: docxAttribute(docxChild(style, "basedOn"), "val"),
      numId: docxChild(numbering, "numId") ? docxAttribute(docxChild(numbering, "numId"), "val") : undefined,
      level: docxChild(numbering, "ilvl") ? docxAttribute(docxChild(numbering, "ilvl"), "val") : undefined,
      run: docxChild(style, "rPr"),
    });
  }
  return styles;
}

/** A style and those it is based on, nearest first, each once. */
function* styleChain(id: string, styles: Map<string, DocxStyle>) {
  const seen = new Set<string>();
  for (let style = styles.get(id); style && !seen.has(id); id = style.basedOn, style = styles.get(id)) {
    seen.add(id);
    yield style;
  }
}

/**
 * A paragraph's numbering: its list and level, from its own numbering
 * properties (`own`, numPr) and, for what they leave out, its style's; null
 * for none or numbering 0.
 */
export function docxStyleNumbering(own: Element | undefined, styleId: string, styles: Map<string, DocxStyle>) {
  let numId = docxChild(own, "numId") ? docxAttribute(docxChild(own, "numId"), "val") : undefined;
  let level = docxChild(own, "ilvl") ? docxAttribute(docxChild(own, "ilvl"), "val") : undefined;
  for (const style of styleChain(styleId, styles)) {
    numId ??= style.numId;
    level ??= style.level;
  }
  if (!numId || numId === "0") return null;
  return { numId, level: Number(level) || 0, own: Boolean(own) };
}

/** A run's property `name` (b, i, strike, u …): its own, else its character style's; none for neither. */
function runProperty(properties: Element | undefined, name: string, styles: Map<string, DocxStyle>) {
  return docxChild(properties, name) ?? docxChild(styles.get(docxAttribute(docxChild(properties, "rStyle"), "val"))?.run, name);
}

/** Whether a run is bold, italic or struck through (`name` b, i, strike or dstrike). */
export function docxRunFlag(properties: Element | undefined, name: string, styles: Map<string, DocxStyle>) {
  const flag = runProperty(properties, name, styles);
  return Boolean(flag) && !/^(false|0|off|none)$/i.test(docxAttribute(flag, "val"));
}

/** Whether a run's words are underlined. */
export function docxUnderline(properties: Element | undefined, styles: Map<string, DocxStyle>) {
  return docxAttribute(runProperty(properties, "u", styles), "val") === "single";
}

/** The widest a Word picture's block comes in (716, 800, 1600 and 2000px pictures all 700), within the page's column. */
const WORD_PICTURE_MOST = 700;

/**
 * The width mark (workspace_import_markdown_marks.go) of an embedded
 * picture: its block the picture's own pixel width less its block's 8px
 * sides, at most 700, in the middle where it is not in another block —
 * whatever size or alignment the document shows it at (120, 240 and 400px
 * pictures draw 88, 208 and 368 in blocks of 104, 224 and 384 in the
 * middle). One the browser can't draw, or
 * too narrow for a block to keep, keeps none and comes at its own size.
 */
export async function docxPictureWidth(picture: Blob) {
  if (typeof createImageBitmap !== "function") return "";
  const width = await createImageBitmap(picture).then((bitmap) => {
    const own = bitmap.width;
    bitmap.close();
    return own;
  }, () => 0);
  const block = Math.min(width - 16, WORD_PICTURE_MOST);
  return block > 16 ? `[](leafen-width:${block}px)` : "";
}
