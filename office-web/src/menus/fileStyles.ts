// The paragraph styles of a Word file, read of its styles part: what each comes to — what it sets, then what the styles it
// is based on do, then the document's own default for text and paragraphs (docDefaults), a theme's font by its theme —, by
// the engine's own names of it (styles.modify). The engine's own list of its styles opens its Manage Styles window as it
// answers, and tells only what a style itself sets.
import { entriesOf, partOf } from "../zip";

export type Letters = { font?: string; fontEastAsia?: string; size?: number; bold?: boolean; italic?: boolean; strike?: boolean; caps?: boolean; smallCaps?: boolean; color?: string };
export type LineSpacing = { rule: "multiple" | "atLeast" | "exactly"; value: number };
export type Lines = { align?: string; spaceBefore?: number; spaceAfter?: number; lineSpacing?: LineSpacing; indentLeft?: number; indentRight?: number; indentFirst?: number };
export type FileStyle = { chr: Letters; para: Lines };
type Own = FileStyle & { basedOn?: string };

const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
const A = "http://schemas.openxmlformats.org/drawingml/2006/main";
/** Twentieths of a point, as a file writes lengths; a line's height is in 240ths of a line. */
const twentieths = 20;
const lineOf = 240;

/** A part of the file as a read document, or null where it hasn't it. */
async function read(bytes: Uint8Array, name: string): Promise<Document | null> {
  const entry = entriesOf(bytes)?.find((one) => one.name === name);
  if (!entry) return null;
  const read = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
  return read.getElementsByTagName("parsererror").length ? null : read;
}

const child = (of: Element | null | undefined, name: string) => (of ? Array.from(of.children).find((one) => one.namespaceURI === W && one.localName === name) : undefined);
const value = (of: Element | undefined, name = "val") => of?.getAttributeNS(W, name) || null;
/** A toggle as Word writes it: there and not turned off. */
const toggle = (of: Element | undefined) => (of ? !/^(0|false|off)$/iu.test(value(of) ?? "") : undefined);
const points = (written: string | null) => (written !== null && Number.isFinite(Number(written)) ? Number(written) / twentieths : undefined);
/** Only what is set. */
const set = <Kept extends object>(found: Kept): Kept => Object.fromEntries(Object.entries(found).filter(([, one]) => one !== undefined && one !== null)) as Kept;

/** What a run's properties set, theme fonts by the theme's faces. */
function lettersOf(properties: Element | undefined, faces: { major?: string; minor?: string }): Letters {
  const fonts = child(properties, "rFonts");
  const themed = value(fonts, "asciiTheme") ?? value(fonts, "hAnsiTheme");
  const half = Number(value(child(properties, "sz")));
  return set({
    font: value(fonts, "ascii") ?? value(fonts, "hAnsi") ?? (themed ? faces[themed.startsWith("major") ? "major" : "minor"] : undefined),
    fontEastAsia: value(fonts, "eastAsia") ?? undefined,
    size: half > 0 ? half / 2 : undefined,
    bold: toggle(child(properties, "b")), italic: toggle(child(properties, "i")), strike: toggle(child(properties, "strike")),
    caps: toggle(child(properties, "caps")), smallCaps: toggle(child(properties, "smallCaps")),
    color: value(child(properties, "color")) ?? undefined,
  });
}

const aligns: Record<string, string> = { left: "left", start: "left", center: "center", right: "right", end: "right", both: "justify", distribute: "distribute" };

/** What a paragraph's properties set. */
function linesOf(properties: Element | undefined): Lines {
  const [spacing, indent] = [child(properties, "spacing"), child(properties, "ind")];
  const line = Number(value(spacing, "line"));
  const rule = value(spacing, "lineRule");
  const hanging = points(value(indent, "hanging"));
  return set({
    align: aligns[value(child(properties, "jc")) ?? ""],
    spaceBefore: points(value(spacing, "before")), spaceAfter: points(value(spacing, "after")),
    lineSpacing: line > 0 ? (rule === "exact" || rule === "atLeast" ? { rule: rule === "exact" ? "exactly" as const : "atLeast" as const, value: line / twentieths } : { rule: "multiple" as const, value: line / lineOf }) : undefined,
    indentLeft: points(value(indent, "left") ?? value(indent, "start")), indentRight: points(value(indent, "right") ?? value(indent, "end")),
    indentFirst: hanging === undefined ? points(value(indent, "firstLine")) : -hanging,
  });
}

/** The file's paragraph styles by their ids, each whole. */
export async function fileStyles(bytes: Uint8Array): Promise<Map<string, FileStyle>> {
  const [part, theme] = await Promise.all([read(bytes, "word/styles.xml"), read(bytes, "word/theme/theme1.xml")]);
  if (!part) return new Map();
  const face = (which: string) => theme?.getElementsByTagNameNS(A, which)[0]?.getElementsByTagNameNS(A, "latin")[0]?.getAttribute("typeface") || undefined;
  const faces = { major: face("majorFont"), minor: face("minorFont") };
  const defaults: FileStyle = {
    chr: lettersOf(child(part.getElementsByTagNameNS(W, "rPrDefault")[0], "rPr"), faces), para: linesOf(child(part.getElementsByTagNameNS(W, "pPrDefault")[0], "pPr")),
  };
  const own = new Map<string, Own>();
  for (const style of Array.from(part.getElementsByTagNameNS(W, "style"))) {
    const id = value(style, "styleId");
    if (!id || value(style, "type") !== "paragraph") continue;
    own.set(id, { basedOn: value(child(style, "basedOn")) ?? undefined, chr: lettersOf(child(style, "rPr"), faces), para: linesOf(child(style, "pPr")) });
  }
  return new Map([...own.keys()].map((id): [string, FileStyle] => {
    let whole: FileStyle = { chr: {}, para: {} };
    for (let at = own.get(id), seen = 0; at && seen < 16; at = at.basedOn ? own.get(at.basedOn) : undefined, seen++) {
      whole = { chr: { ...at.chr, ...whole.chr }, para: { ...at.para, ...whole.para } };
    }
    return [id, { chr: { ...defaults.chr, ...whole.chr }, para: { ...defaults.para, ...whole.para } }];
  }));
}
