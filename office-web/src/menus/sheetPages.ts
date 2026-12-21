// A workbook's Web page (.html), as the original's File › Download makes it: a zip named after the file, holding a
// page for each of its sheets — hidden ones too, in their order, each named by its sheet —, the styles they share in
// resources/sheet.css and their pictures beside them in resources/. Each page is the engine's page of its sheet, shown
// in turn on an engine out of sight (the print frame, printer.ts), so the sheet the open file shows never changes.
import { openPrinter } from "../printer";
import { encoded, pageOf, zipOf } from "./bookFiles";
import type { Do } from "./types";

type Execute = (command: string, params?: object) => Promise<unknown>;
const bytesOf = (base64: string) => Uint8Array.from(atob(base64), (letter) => letter.charCodeAt(0));

/** The zip of the pages of the workbook an engine out of sight has open, each of its sheets shown on it in turn; null where it made none. */
async function pagesOn(run: Execute): Promise<Uint8Array | null> {
  const { sheets = [] } = ((await run("document.inspect", {})) ?? {}) as { sheets?: { name: string }[] };
  const pages: { name: string; page: Document }[] = [];
  const pictures: [string, Uint8Array][] = [];
  for (const [at, sheet] of sheets.entries()) {
    await run("sheet.activate", { sheet: at });
    const made = (await run("file.saveBytes", { format: "html" })) as { base64?: string } | undefined;
    if (!made?.base64) continue;
    const read = pageOf(bytesOf(made.base64), "resources", `image_${at}_`, 0);
    pages.push({ name: sheet.name, page: read.page });
    pictures.push(...read.pictures.map(({ name, bytes }): [string, Uint8Array] => [name, bytes]));
  }
  if (!pages.length) return null;
  // The styles every page has alike go to the one sheet the pages link to; a page's own stay in it.
  const shared = [...pages[0].page.querySelectorAll("style")].map((style) => style.textContent ?? "")
    .filter((css) => pages.every(({ page }) => [...page.querySelectorAll("style")].some((style) => style.textContent === css)));
  const written = pages.map(({ name, page }): [string, Uint8Array] => {
    for (const style of page.querySelectorAll("style")) if (shared.includes(style.textContent ?? "")) style.remove();
    if (shared.length) page.head.prepend(Object.assign(page.createElement("link"), { type: "text/css", rel: "stylesheet", href: "resources/sheet.css" }));
    return [`${name}.html`, encoded(`<!DOCTYPE html>\n${page.documentElement.outerHTML}`)];
  });
  const css: [string, Uint8Array][] = shared.length ? [["resources/sheet.css", encoded(shared.join("\n"))]] : [];
  return zipOf([...written, ...css, ...pictures]);
}

/** File › Download › Web page (.html) in the editor: the workbook as it is now, opened on the print frame's engine for it. */
export const sheetPagesDo: Do = async ({ run, give, stem }) => {
  const fileId = /\/d\/([^/]+)/u.exec(window.location.pathname)?.[1];
  const { base64 } = ((await run("file.saveBytes", { format: "xlsx" })) ?? {}) as { base64?: string };
  if (!fileId || !base64 || !give) return;
  const closed = new AbortController();
  const name = stem ?? "workbook.xlsx";
  const printer = await openPrinter("spreadsheets", decodeURIComponent(fileId), { kind: "xlsx", name, bytes: bytesOf(base64), language: document.documentElement.lang || "en" },
    () => undefined, closed.signal);
  try {
    const made = await pagesOn((command, params) => printer.control.execute(command, params));
    if (made) give(made, "zip");
  } finally {
    printer.close();
    closed.abort();
  }
};

/** The same of a workbook only read, whose File › Download lines already run on an engine out of sight (readingPrint.tsx). */
export const sheetPagesOnItsOwn: Do = async ({ run, give }) => {
  const made = await pagesOn(run);
  if (made && give) give(made, "zip");
};
