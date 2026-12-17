import type { PrintPaperFormat } from "./printExportDocument";

/** The export's papers' widths in CSS pixels, as Chrome sizes them. */
const PAPER_WIDTH_PX: Readonly<Record<PrintPaperFormat, number>> = {
  A4: 793.7, A3: 1122.52, Letter: 816, Legal: 816, Tabloid: 1056,
};

/** How much narrower than the paper a title's box at a sheet's foot is: 0.375in on each side and 18px for the number. */
const TITLE_BOX_INSET_PX = 90;

/**
 * Centers each sheet's number on its title's lines, where Chrome draws the
 * foot from the document's margin boxes (the Mac app draws its own,
 * desktop/print_file_darwin.m). CSS can't make the number's box follow the
 * title's beside it, so each title is laid out here as its box sets it
 * (workspace_export_print_sheets.go) and the number's foot raised by half the
 * lines over one.
 */
export function centerSheetNumbers(printed: Document, paper: PrintPaperFormat) {
  const css = Array.from(printed.querySelectorAll("style"), (style) => style.textContent ?? "").join("\n");
  const font = /@bottom-right\{content:counter\(page\);font:([^;]+);/u.exec(css)?.[1];
  const padding = /@bottom-right\{content:counter\(page\);[^}]*padding-bottom:([\d.]+in)/u.exec(css)?.[1];
  const line = font ? parseFloat(/\/([\d.]+)px/u.exec(font)?.[1] ?? "") : NaN;
  if (!font || !padding || !Number.isFinite(line)) return;
  const box = printed.createElement("div");
  box.style.cssText = `all:initial;display:block;position:absolute;visibility:hidden;font:${font}`;
  box.style.inlineSize = `${(PAPER_WIDTH_PX[paper] ?? PAPER_WIDTH_PX.A4) - TITLE_BOX_INSET_PX}px`;
  printed.documentElement.append(box);
  const { own, pages } = footTitles(printed);
  const rules: string[] = [];
  for (const { name, title } of [{ name: "", title: own }, ...pages]) {
    const page = name ? ` ${name}` : "";
    box.style.lineHeight = `${new RegExp(`@page${page}\\{@bottom-left\\{line-height:(\\d+)px\\}\\}`, "u").exec(css)?.[1] ?? line}px`;
    box.textContent = title;
    // Each page says its own, or one of a line would take the unnamed rule's raise.
    rules.push(`@page${page}{@bottom-right{padding-bottom:calc(${padding} + ${Math.max(0, box.offsetHeight - line) / 2}px)}}`);
  }
  box.remove();
  const style = printed.createElement("style");
  style.textContent = rules.join("");
  printed.head.append(style);
}

/** A string of the server's style, unquoted (workspaceExportCSSString). */
function cssText(quoted: string) {
  return quoted.slice(1, -1).replace(/\\([0-9a-fA-F]{1,6}) ?|\\(.)/gu,
    (_, code: string | undefined, character: string | undefined) => code ? String.fromCodePoint(parseInt(code, 16)) : character ?? "");
}

const CSS_STRING = String.raw`"(?:[^"\\]|\\.)*"`;

/**
 * The titles the server's style gives the sheets' feet: the export's own,
 * then each printed page's by its article's id and its page's name
 * (workspaceExportPrintSheetsCSS).
 */
export function footTitles(printed: Document) {
  const css = Array.from(printed.querySelectorAll("style"), (style) => style.textContent ?? "").join("\n");
  const own = new RegExp(String.raw`@bottom-left\{content:(${CSS_STRING})`, "u").exec(css);
  const pages: { id: string; name: string; title: string }[] = [];
  const named = new RegExp(String.raw`\[id=(${CSS_STRING})\]\{page:([\w-]+)\}@page \2\{@bottom-left\{content:(${CSS_STRING})\}\}`, "gu");
  for (const found of css.matchAll(named)) pages.push({ id: cssText(found[1]), name: found[2], title: cssText(found[3]) });
  return { own: own ? cssText(own[1]) : printed.title, pages };
}
