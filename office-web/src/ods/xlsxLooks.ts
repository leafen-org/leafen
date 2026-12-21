// How a workbook's cells look, read from its styles and theme: each cell
// format's number format, font, fill, borders and alignment, its colours
// worked out to plain ones — the theme's with their tints, the old palette's
// by number — as an OpenDocument file writes them (odsLooks.ts).
import { all, attribute, first, on, within, type Parts, type Related } from "./xlsxParts";

/** A colour as 0xRRGGBB; null for none, or the program's own. */
export type Colour = number | null;
export type Font = {
  name?: string; size?: number; bold?: boolean; italic?: boolean; strike?: boolean;
  underline?: "single" | "double"; colour?: Colour; script?: "super" | "sub";
};
export type Side = { style: string; colour: Colour };
export type Edges = { left?: Side; right?: Side; top?: Side; bottom?: Side; diagonal?: Side; up: boolean; down: boolean };
export type Alignment = { horizontal?: string; vertical?: string; wrap?: boolean; rotation?: number; indent?: number; shrink?: boolean };
/** One of the workbook's cell formats, as a cell's s="" names it. */
export type Look = { format: string; font: Font; fill: Colour; edges: Edges; align: Alignment };
export type Looks = { looks: Look[]; base: Font; colour: (of: Element | null) => Colour; font: (of: Element | null) => Font };

// The palette an old workbook names colours from by number, 0–63, and the program's text and background after it.
// check-colors: data
const palette = [0x000000, 0xffffff, 0xff0000, 0x00ff00, 0x0000ff, 0xffff00, 0xff00ff, 0x00ffff, 0x000000, 0xffffff, 0xff0000, 0x00ff00, 0x0000ff,
  0xffff00, 0xff00ff, 0x00ffff, 0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xc0c0c0, 0x808080, 0x9999ff, 0x993366, 0xffffcc,
  0xccffff, 0x660066, 0xff8080, 0x0066cc, 0xccccff, 0x000080, 0xff00ff, 0xffff00, 0x00ffff, 0x800080, 0x800000, 0x008080, 0x0000ff, 0x00ccff,
  0xccffff, 0xccffcc, 0xffff99, 0x99ccff, 0xff99cc, 0xcc99ff, 0xffcc99, 0x3366ff, 0x33cccc, 0x99cc00, 0xffcc00, 0xff9900, 0xff6600, 0x666699,
  0x969696, 0x003366, 0x339966, 0x003300, 0x333300, 0x993300, 0x993366, 0x333399, 0x333333];
export const oldPalette = palette;
// The usual theme's colours, for a workbook that has no theme: as cells name them, light 1 and dark 1 first.
const usualTheme = [0xffffff, 0x000000, 0xe7e6e6, 0x44546a, 0x4472c4, 0xed7d31, 0xa5a5a5, 0xffc000, 0x5b9bd5, 0x70ad47, 0x0563c1, 0x954f72];

/** A colour lighter or darker by a tint, as the program works it out: on its lightness. */
function tinted(rgb: number, tint: number): number {
  const [r, g, b] = [(rgb >> 16) & 255, (rgb >> 8) & 255, rgb & 255].map((part) => part / 255);
  const most = Math.max(r, g, b);
  const least = Math.min(r, g, b);
  let light = (most + least) / 2;
  const span = most - least;
  const sat = span === 0 ? 0 : span / (1 - Math.abs(2 * light - 1));
  let hue = 0;
  if (span !== 0) hue = most === r ? ((g - b) / span) % 6 : most === g ? (b - r) / span + 2 : (r - g) / span + 4;
  light = tint < 0 ? light * (1 + tint) : light * (1 - tint) + tint;
  const chroma = (1 - Math.abs(2 * light - 1)) * sat;
  const x = chroma * (1 - Math.abs((((hue % 6) + 6) % 6) % 2 - 1));
  const m = light - chroma / 2;
  const sector = Math.floor((((hue % 6) + 6) % 6));
  const [r1, g1, b1] = [[chroma, x, 0], [x, chroma, 0], [0, chroma, x], [0, x, chroma], [x, 0, chroma], [chroma, 0, x]][sector] ?? [0, 0, 0];
  return [r1, g1, b1].reduce((sum, part) => (sum << 8) | Math.round(Math.min(1, Math.max(0, part + m)) * 255), 0);
}

/** The theme's colours, in the order cells name them: light 1, dark 1, light 2, dark 2, the accents, the links. */
async function themeOf(parts: Parts, relations: Related[]): Promise<number[]> {
  const theme = relations.find((one) => one.type === "theme");
  const read = theme ? await parts.xml(theme.target) : null;
  const scheme = first(read, "clrScheme");
  if (!scheme) return usualTheme;
  const named = (name: string): number | null => {
    const holder = within(scheme, name)[0]?.children[0];
    const value = holder?.localName === "sysClr" ? attribute(holder, "lastClr") : attribute(holder, "val");
    return value && /^[0-9a-f]{6}$/iu.test(value) ? Number.parseInt(value, 16) : null;
  };
  const order = ["lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"];
  return order.map((name, at) => named(name) ?? usualTheme[at]);
}

/** The workbook's cell formats, its usual font, and how it names colours and fonts. */
export async function looksOf(parts: Parts, relations: Related[], formats: (id: number, code: string | null) => string): Promise<Looks> {
  const styles = relations.find((one) => one.type === "styles");
  const read = styles ? await parts.xml(styles.target) : null;
  const theme = await themeOf(parts, relations);
  const custom = (read ? all(read, "rgbColor") : []).map((one) => Number.parseInt((attribute(one, "rgb") ?? "").slice(-6), 16));
  const colours = custom.length ? custom : palette;
  const colour = (of: Element | null): Colour => {
    if (!of || on(of, "auto")) return null;
    const tint = Number(attribute(of, "tint") ?? 0) || 0;
    let rgb: number | null = null;
    const plain = attribute(of, "rgb");
    const themed = attribute(of, "theme");
    const indexed = attribute(of, "indexed");
    if (plain && /^[0-9a-f]{6,8}$/iu.test(plain)) rgb = Number.parseInt(plain.slice(-6), 16);
    else if (themed !== null) rgb = theme[Number(themed)] ?? null;
    else if (indexed !== null) rgb = Number(indexed) < 64 ? colours[Number(indexed)] ?? null : null;
    return rgb === null ? null : tint ? tinted(rgb, tint) : rgb;
  };
  const font = (of: Element | null): Font => {
    if (!of) return {};
    const one = (name: string) => within(of, name)[0] ?? null;
    const switched = (name: string) => (one(name) ? on(one(name), "val", true) : undefined);
    const underline = attribute(one("u"), "val") ?? (one("u") ? "single" : "none");
    const script = attribute(one("vertAlign"), "val");
    const size = Number(attribute(one("sz"), "val"));
    return {
      name: attribute(one("name") ?? one("rFont"), "val") ?? undefined, size: size > 0 ? size : undefined, bold: switched("b"), italic: switched("i"), strike: switched("strike"),
      underline: underline === "none" ? undefined : /double/u.test(underline) ? "double" : "single", colour: one("color") ? colour(one("color")) : undefined,
      script: script === "superscript" ? "super" : script === "subscript" ? "sub" : undefined,
    };
  };
  const fonts = within(first(read, "fonts"), "font").map(font);
  const fills = within(first(read, "fills"), "fill").map((fill): Colour => {
    const pattern = within(fill, "patternFill")[0];
    if (pattern) {
      const kind = attribute(pattern, "patternType") ?? (within(pattern, "fgColor").length ? "solid" : "none");
      if (kind === "none" || kind === "gray125") return null;
      return colour(within(pattern, "fgColor")[0] ?? null) ?? (kind === "solid" ? null : colour(within(pattern, "bgColor")[0] ?? null));
    }
    return colour(first(first(fill, "stop"), "color"));
  });
  const edges = within(first(read, "borders"), "border").map((border): Edges => {
    const side = (...names: string[]): Side | undefined => {
      const one = names.map((name) => within(border, name)[0]).find(Boolean);
      const style = attribute(one, "style");
      return one && style && style !== "none" ? { style, colour: colour(within(one, "color")[0] ?? null) } : undefined;
    };
    return { left: side("left", "start"), right: side("right", "end"), top: side("top"), bottom: side("bottom"), diagonal: side("diagonal"), up: on(border, "diagonalUp"), down: on(border, "diagonalDown") };
  });
  const codes = new Map(within(first(read, "numFmts"), "numFmt").map((one) => [Number(attribute(one, "numFmtId")), attribute(one, "formatCode") ?? ""]));
  const base = fonts[0] ?? { name: "Calibri", size: 11 };
  const looks = within(first(read, "cellXfs"), "xf").map((xf): Look => {
    const id = Number(attribute(xf, "numFmtId") ?? 0);
    const align = within(xf, "alignment")[0];
    const rotation = Number(attribute(align, "textRotation") ?? 0);
    const indent = Number(attribute(align, "indent") ?? 0);
    return {
      format: formats(id, codes.get(id) ?? null),
      font: fonts[Number(attribute(xf, "fontId") ?? 0)] ?? base,
      fill: fills[Number(attribute(xf, "fillId") ?? 0)] ?? null,
      edges: edges[Number(attribute(xf, "borderId") ?? 0)] ?? { up: false, down: false },
      align: align ? {
        horizontal: attribute(align, "horizontal") ?? undefined, vertical: attribute(align, "vertical") ?? undefined, wrap: on(align, "wrapText") || undefined,
        rotation: rotation || undefined, indent: indent > 0 ? indent : undefined, shrink: on(align, "shrinkToFit") || undefined,
      } : {},
    };
  });
  return { looks: looks.length ? looks : [{ format: "General", font: base, fill: null, edges: { up: false, down: false }, align: {} }], base, colour, font };
}
