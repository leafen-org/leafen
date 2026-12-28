import type { ImportLeftOuts } from "./importLeftOut";
import { isMathDrawing } from "./htmlImportMath";
import { isRelativeImportHref, markdownWords, type ImportReferenceMap } from "./importReferences";
import type { listZipEntries } from "./zipArchiveReader";

/**
 * What a document holds that its conversion has no place for, read of the
 * document itself: a Markdown or HTML file's links and pictures that lead to
 * nothing imported with it, and what its page or a Word document's has no
 * block for. The converters (importReferences.ts, importDocumentConverters.ts,
 * docxImportConverter.ts) leave these words, or nothing.
 */

const fileNameOf = (path: string) => {
  const name = path.split(/[?#]/)[0]!.split("/").pop() ?? path;
  try {
    return decodeURIComponent(name) || path;
  } catch {
    return name || path;
  }
};

/** Of a Markdown document's words: links, pictures, notes' [[links]], footnote marks and players that stay words. */
export function markdownLeftOuts(markdown: string, references: ImportReferenceMap, left: ImportLeftOuts) {
  const footnotes = new Set<string>();
  for (const { words, links } of markdownWords(markdown)) {
    for (const { image, href } of links) {
      if (!isRelativeImportHref(href) || references.has(href) || !image && href.startsWith("/")) continue;
      left.add(image ? "absentFiles" : "brokenLinks", [fileNameOf(href)]);
    }
    for (const [, embedded, name] of words.matchAll(/(?<!\\)(!?)\[\[([^[\]\s-][^[\]]*)\]\]/g)) {
      const target = name!.split("|")[0]!.trim();
      if (/\p{L}/u.test(target)) left.add(embedded && /\.\w{2,5}$/.test(target) ? "absentFiles" : "brokenLinks", [target]);
    }
    for (const [mark, , after] of words.matchAll(/(?<!\\)\[\^([^\]\s]+)\](:?)/g)) if (!after) footnotes.add(mark);
    for (const [tag] of words.matchAll(/<(?:video|audio|iframe|embed|object)\b[^>]*>/gi)) {
      left.add("media", [fileNameOf(/\bsrc\s*=\s*["']?([^"'\s>]+)/i.exec(tag)?.[1] ?? "")]);
    }
  }
  left.add("footnoteMarks", [...footnotes]);
}

/** A sign drawn beside words, not a picture of the page's. */
function isSign(drawing: Element) {
  const side = Math.max(Number.parseFloat(drawing.getAttribute("width") ?? ""), Number.parseFloat(drawing.getAttribute("height") ?? ""));
  return drawing.getAttribute("aria-hidden") === "true" || drawing.getAttribute("role") === "presentation" || side <= 32
    || Boolean(drawing.closest("button, a")) || isMathDrawing(drawing);
}

/** Of an HTML document: pictures and links that lead to nothing imported with it (a book's chapters are in it), and players, drawings and typed-in values. */
export function htmlLeftOuts(html: string, references: ImportReferenceMap, left: ImportLeftOuts, { book = false } = {}) {
  const { body } = new DOMParser().parseFromString(html, "text/html");
  const every = (selector: string) => Array.from(body.querySelectorAll(selector));
  const called = (element: Element) => element.getAttribute("title")?.trim() || element.getAttribute("aria-label")?.trim() || "";
  for (const image of every("img")) {
    const source = image.getAttribute("src")?.trim() ?? "";
    if (!source || references.has(source) || /^https?:/i.test(source)) continue;
    const alt = image.getAttribute("alt")?.trim() ?? "";
    if (/^data:/i.test(source)) left.add("drawings", [alt]);
    else left.add("absentFiles", [fileNameOf(source)]);
  }
  for (const link of book ? [] : every("a[href]")) {
    const href = link.getAttribute("href")!.trim();
    if (isRelativeImportHref(href) && !href.startsWith("/") && !references.has(href)) left.add("brokenLinks", [fileNameOf(href)]);
  }
  for (const player of every("video, audio, embed, object, iframe")) {
    if (player.parentElement?.closest("video, audio, object")) continue;
    const source = player.getAttribute("src") ?? player.getAttribute("data") ?? player.querySelector("source")?.getAttribute("src") ?? "";
    // A frame at a web address is an embed (htmlImportText.ts mediaLine).
    if (player.tagName === "IFRAME" && /^https?:/i.test(source.trim())) continue;
    left.add("media", [called(player) || (/^data:/i.test(source) ? "" : fileNameOf(source))]);
  }
  for (const drawing of every("svg, canvas")) {
    if (!drawing.parentElement?.closest("svg") && !isSign(drawing)) left.add("drawings", [called(drawing) || drawing.querySelector("title")?.textContent || ""]);
  }
  for (const field of every("input, textarea, select")) {
    const typed = field instanceof HTMLSelectElement ? field.querySelector("option[selected]")?.textContent ?? ""
      : field instanceof HTMLInputElement ? /^(?:text|search|email|url|tel|number|date|time|month|week|datetime-local)$/.test(field.type) ? field.defaultValue : ""
      : field.textContent ?? "";
    if (typed.trim()) left.add("formValues", [typed]);
  }
}

type DocxEntries = Awaited<ReturnType<typeof listZipEntries>>;

/** The words of a part of a Word document. */
const docxWords = (node: Element) => Array.from(node.getElementsByTagName("*"))
  .map((part) => part.localName === "t" ? part.textContent ?? "" : part.localName === "p" ? " " : "").join("").replace(/\s+/g, " ").trim();

/**
 * Of a Word document: its footnotes, comments, page headers and footers,
 * each in a file of its own, and its body's text boxes, charts, shapes,
 * drawn pictures, and pictures the document only points to. `targets` names
 * its pictures' files by their relationship, `images` holds those that came.
 */
export async function docxLeftOuts(
  entries: DocxEntries, body: Element, targets: ReadonlyMap<string, string>, images: { has(id: string): boolean }, left: ImportLeftOuts,
) {
  const parts = async (path: RegExp, name: string) => {
    const found: Element[] = [];
    for (const entry of entries.filter((candidate) => path.test(candidate.name))) {
      const xml = new DOMParser().parseFromString(new TextDecoder("utf-8").decode(await entry.read()), "application/xml");
      found.push(...Array.from(xml.getElementsByTagName("*")).filter((node) => node.localName === name));
    }
    return found;
  };
  // Word's own separator lines are notes with a type.
  const notes = [...await parts(/^word\/footnotes\.xml$/, "footnote"), ...await parts(/^word\/endnotes\.xml$/, "endnote")];
  left.add("footnotes", notes.filter((note) => !note.getAttribute("w:type")).map(docxWords).filter(Boolean));
  left.add("comments", (await parts(/^word\/comments\.xml$/, "comment")).map(docxWords));
  const edges = [...await parts(/^word\/header\d*\.xml$/, "hdr"), ...await parts(/^word\/footer\d*\.xml$/, "ftr")].map(docxWords);
  left.add("headers", [...new Set(edges.filter((words) => /\p{L}/u.test(words)))]);

  const inside = (node: Element, names: readonly string[]) => {
    for (let parent = node.parentElement; parent; parent = parent.parentElement) if (names.includes(parent.localName)) return parent;
    return null;
  };
  const holds = (node: Element, name: string) => Array.from(node.getElementsByTagName("*")).some((part) => part.localName === name);
  const called = (node: Element) => {
    const drawing = inside(node, ["drawing"]);
    const properties = drawing ? Array.from(drawing.getElementsByTagName("*")).find((part) => part.localName === "docPr") : undefined;
    return properties?.getAttribute("descr") || properties?.getAttribute("title") || properties?.getAttribute("name") || "";
  };
  for (const node of Array.from(body.getElementsByTagName("*"))) {
    // What an older Word shows in a drawing's place says it a second time.
    if (inside(node, ["Fallback"])) continue;
    switch (node.localName) {
      case "txbxContent": {
        const words = docxWords(node);
        if (words && !inside(node, ["txbxContent"])) left.add("textBoxes", [words]);
        break;
      }
      case "chart": case "relIds":
        left.add("charts", [called(node)]);
        break;
      case "wsp":
        if (!holds(node, "txbxContent")) left.add("charts", [called(node)]);
        break;
      case "object":
        left.add("charts", [Array.from(node.getElementsByTagName("*")).find((part) => part.localName === "OLEObject")?.getAttribute("ProgID") ?? ""]);
        break;
      case "imagedata":
        if (!inside(node, ["object"])) left.add("drawings", [node.getAttribute("o:title") ?? ""]);
        break;
      case "blip": {
        const id = node.getAttribute("r:embed") || node.getAttribute("r:link") || "";
        if (id && !images.has(id)) left.add("absentFiles", [fileNameOf(targets.get(id) ?? "") || called(node)]);
        break;
      }
    }
  }
}

/** Of a workbook in a ZIP: its charts, pictures and cells' comments; a sheet comes as its cells. */
export async function workbookLeftOuts(entries: DocxEntries, left: ImportLeftOuts) {
  const named = (path: RegExp) => entries.filter((entry) => path.test(entry.name));
  left.add("charts", named(/^xl\/charts\/chart\d+\.xml$/).length);
  left.add("drawings", named(/^xl\/media\/[^/]+$/).length);
  // Excel keeps each threaded comment as an older one too.
  const threaded = named(/^xl\/threadedComments\/threadedComment\d+\.xml$/);
  let comments = 0;
  for (const entry of threaded.length ? threaded : named(/^xl\/comments\d*\.xml$/)) {
    comments += new TextDecoder("utf-8").decode(await entry.read()).match(/<(?:\w+:)?(?:comment|threadedComment)\s/g)?.length ?? 0;
  }
  left.add("comments", comments);
}
