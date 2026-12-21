// The light way to read a Word, Excel or PowerPoint file: Leafen's file
// preview's (preview.js), and the Office Editor's where it doesn't edit — a
// phone, someone who may only view, a browser without the graphics its
// engines draw with, a file they can't open —, whose package carries these
// files as its own (catalog-apps/office-editor/build-package.mjs).
// docx-preview, SheetJS and pptx-renderer (vendor/, each beside its license)
// draw it to read, loaded only when a file of their kind opens.
import { readyFor, script } from "./light-ready.js";
import { keepHangulFace } from "./light-hangul.js";
import { linesAhead, wearEditorFonts } from "./light-fonts.js";

const vendor = new URL("./vendor/", import.meta.url);

export const lightWords = {
  en: {
    unreadable: "This sheet can't be shown here.", unreadableWhy: "The file is damaged or isn't an Excel workbook.", noSlides: "This presentation has no slides to show.",
    pickCell: "Select a cell to see its value", sheetsLeft: "Scroll sheets left", sheetsRight: "Scroll sheets right",
    zoom: "Zoom", zoomIn: "Zoom in", zoomOut: "Zoom out",
    slide: (at, of) => `Slide ${at} of ${of}`,
  },
  ko: {
    unreadable: "이 시트는 여기서 보여 줄 수 없습니다.", unreadableWhy: "파일이 손상되었거나 Excel 통합 문서가 아닙니다.", noSlides: "이 프레젠테이션에는 보여 줄 슬라이드가 없습니다.",
    pickCell: "셀을 선택하여 값을 확인하세요", sheetsLeft: "시트 목록을 왼쪽으로", sheetsRight: "시트 목록을 오른쪽으로",
    zoom: "확대/축소", zoomIn: "확대", zoomOut: "축소",
    slide: (at, of) => `슬라이드 ${at} / ${of}`,
  },
};

// showLight draws the file into root; place says where it is, as a slide count. editorFonts has a
// document's or a deck's text drawn in the editor's faces (light-fonts.js): true where the Office
// Editor's package has this file, else the address of that package's files (the preview's frame).
// changes draws a document's tracked changes as what was put in and what was taken out (ins and del,
// which the page reading it shows as it chooses), where without it the document reads as if they were
// all accepted.
export async function showLight(ext, data, say, { root, tabs, place, name, editorFonts = false, changes = false }) {
  root.hidden = false;
  // An italic run's Hangul stays in the face its upright Hangul is drawn in (light-hangul.js).
  keepHangulFace(root);
  // A document's lines stand and its pages end by the faces it is drawn in: again once the editor's have come.
  if (editorFonts && (ext === "docx" || ext === "pptx")) void wearEditorFonts(root, typeof editorFonts === "string" ? editorFonts : undefined, () => root.wordRead?.again());
  if (ext === "docx") return showDOCX(data, root, changes);
  // A CSV file is a sheet named for its file whose cells keep their words as written ("1" stands
  // left, its tab "〈name〉.csv"). The sheet view's modules come only for a sheet — a document or a
  // deck is drawn without waiting for them —, with SheetJS (readyFor). The Office Editor's package
  // (the editor, the office's reading and the drive's preview: editorFonts) draws a sheet as Google's
  // do; a page's embed, without it, as Notion's.
  if (ext === "xlsx" || ext === "csv") {
    void readyFor(ext);
    const { showXLSX } = await import("./light-sheet.js");
    return showXLSX(data, say, root, tabs, ext === "csv" ? name || "" : null, Boolean(editorFonts));
  }
  return showPPTX(data, say, root, place);
}

// What draws each kind is loaded as light-ready.js has it, which a page may load ahead.
export { readyFor, script } from "./light-ready.js";

async function showDOCX(given, root, changes) {
  const pages = Promise.all([import("./light-pages.js"), import("./light-page-heads.js"), import("./light-crops.js")]);
  await script("jszip-3.10.2/jszip.min.js");
  await script("docx-preview-0.4.1/docx-preview.min.js");
  const [{ cutPages }, { markModel, pageHeads, wholeFields }, { picturesAsShown }] = await pages;
  // A cropped picture stands as what it shows (light-crops.js).
  const data = await picturesAsShown(await wholeFields(given), "docx");
  root.classList.add("docx");
  const { docx } = globalThis;
  const options = {
    className: "docx", inWrapper: true, ignoreLastRenderedPageBreak: true, useBase64URL: true,
    renderChanges: changes, renderComments: false,
  };
  const read = async () => {
    const model = await docx.parseAsync(data, options);
    markModel(model);
    return model;
  };
  const model = await read();
  const drawn = await docx.renderDocument(model, options);
  // Not seen till its lines stand as Word's: as docx-preview draws them they are closer, and came apart as one read.
  const seen = root.style.visibility;
  root.style.visibility = "hidden";
  let space;
  try {
    root.replaceChildren(...drawn);
    await placeTablesAsWord(data, root);
    await listsAsWord(data, root);
    space = spaceLinesAsWord(root, await linesAhead(root));
  } finally {
    root.style.visibility = seen;
  }
  const heads = await pageHeads(model, root, async (change) => {
    const bare = await read();
    change(bare);
    return (await docx.renderDocument(bare, options)).flatMap((node) => [...(node.querySelectorAll?.("section.docx") ?? [])]);
  });
  const fit = () => fitPages(root, [...root.querySelectorAll("section.docx")]);
  const cut = cutPages(root, heads, fit);
  // What a page asks of the document drawn: its pages cut again as its faces have come, and its paragraphs read whole.
  root.wordRead = { again: () => root.isConnected && cut.again(space), whole: cut.whole };
  addEventListener("resize", fit);
}

// placeTablesAsWord sets each table where the Word a document was laid out
// for (its compatibility mode) puts it. Word 2010 and older line the first
// cell's text up with the margin, so the table's border stands out past the
// margin by that cell's left margin; Word 2013 and later put the border on
// the margin. docx-preview always does the latter, and a mode-14 file wants
// the former (its table 8px left of the text).
async function placeTablesAsWord(data, root) {
  const zip = await globalThis.JSZip.loadAsync(data);
  const settings = await zip.file("word/settings.xml")?.async("string");
  const xml = settings ? new DOMParser().parseFromString(settings, "application/xml") : null;
  const mode = [...(xml?.getElementsByTagName("w:compatSetting") ?? [])]
    .find((setting) => setting.getAttribute("w:name") === "compatibilityMode")?.getAttribute("w:val");
  // A file without the setting was laid out before Word 2010 wrote it.
  if (Number(mode) >= 15) return;
  const tables = [...root.querySelectorAll("section.docx table")].filter((table) => !table.parentElement?.closest("table"));
  const shifts = tables.map((table) => {
    const cell = table.querySelector("td");
    return cell ? parseFloat(getComputedStyle(cell).paddingLeft) || 0 : 0;
  });
  // The whole table moves, as wide as before: a negative margin would widen an
  // auto-width table by as much.
  tables.forEach((table, index) => {
    if (shifts[index]) table.style.translate = `${-shifts[index]}px 0`;
  });
}

// A symbol face's private letters (U+F0xx, its own byte) that lists use as
// bullets, as the letters they draw: no browser face has them at that place,
// so docx-preview drew a box where "•" belongs (2026-11-15).
const SYMBOL_LETTERS = {
  symbol: { "\uf0b7": "\u2022" },
  wingdings: { "\uf0a7": "\u25aa", "\uf0a8": "\u25fb", "\uf06e": "\u25a0", "\uf076": "\u2756", "\uf0d8": "\u27a2", "\uf0fc": "\u2713" },
};

// listsAsWord draws a list as Word does where docx-preview doesn't: a bullet
// written in a symbol face as the letter it stands for, and a style's
// contextual spacing — no space between two paragraphs of that same style,
// as Word's "List Bullet" — so the items of a list stand close together
// (2026-11-15: 19px apart where docx-preview left each one's 10pt after).
async function listsAsWord(data, root) {
  for (const sheet of [...root.querySelectorAll("style")].map((element) => element.sheet).filter(Boolean)) {
    for (const rule of sheet.cssRules) {
      if (!rule.style?.content || !rule.selectorText?.endsWith(":before")) continue;
      const letters = SYMBOL_LETTERS[(rule.style.fontFamily ?? "").replace(/["']/g, "").trim().toLowerCase()];
      if (letters && /[\uf020-\uf0ff]/u.test(rule.style.content)) {
        rule.style.content = rule.style.content.replace(/[\uf020-\uf0ff]/gu, (letter) => letters[letter] ?? letter);
      }
      // A number or bullet followed by a tab, Word's usual, reaches the
      // paragraph's indent before its words start: the mark takes its
      // paragraph's hanging width (--word-hang, below), the words starting a
      // quarter inch in (2026-11-15).
      if (/\t|\\9/u.test(rule.style.content)) {
        rule.style.display = "inline-block";
        rule.style.minWidth = "var(--word-hang, 0px)";
        // Its own line takes none of the paragraph's hanging indent, which it inherits.
        rule.style.textIndent = "0";
      }
    }
  }
  for (const paragraph of root.querySelectorAll("section.docx p[class*='-num-']")) {
    const hang = -parseFloat(getComputedStyle(paragraph).textIndent);
    if (hang > 0) paragraph.style.setProperty("--word-hang", `${hang}px`);
  }
  const zip = await globalThis.JSZip.loadAsync(data);
  const styles = await zip.file("word/styles.xml")?.async("string");
  if (!styles) return;
  const xml = new DOMParser().parseFromString(styles, "application/xml");
  const own = new Map([...xml.getElementsByTagName("w:style")].map((style) => {
    const spacing = [...style.getElementsByTagName("w:contextualSpacing")][0];
    const value = spacing?.getAttribute("w:val");
    return [style.getAttribute("w:styleId") ?? "", {
      contextual: spacing ? !["0", "false", "off"].includes(value ?? "") : undefined,
      basedOn: [...style.getElementsByTagName("w:basedOn")][0]?.getAttribute("w:val") ?? "",
    }];
  }));
  // A style takes it from the one it is based on unless it says.
  const contextual = (id, seen = new Set()) => {
    const style = own.get(id);
    if (!style || seen.has(id)) return false;
    seen.add(id);
    return style.contextual ?? contextual(style.basedOn, seen);
  };
  // docx-preview names a paragraph's style as a class: docx_ and its ID, lowered (processStyleName).
  const classOf = (id) => `docx_${id.replace(/[ .]+/g, "-").replace(/[&]+/g, "and").toLowerCase()}`;
  const closed = [...own.keys()].filter((id) => contextual(id)).map(classOf);
  for (const name of closed) {
    for (const paragraph of root.querySelectorAll(`section.docx p.${CSS.escape(name)}`)) {
      const next = paragraph.nextElementSibling;
      if (next?.tagName !== "P" || !next.classList.contains(name)) continue;
      paragraph.style.marginBottom = "0";
      next.style.marginTop = "0";
    }
  }
}

// spaceLinesAsWord gives "auto" line spacing Word's height: Word multiplies the
// spacing (line/240) by the line's own font's line height (ascent, descent and
// gap; Cambria's is about 1.17em) at its largest text, where docx-preview
// multiplies the paragraph's font size, so single-spaced table rows drew 20px
// against Word's 24 (2026-11-06). Exact and at-least spacing stay as written. A face still to come counts by what is
// known of it (`ahead`, light-fonts.js linesAhead), so that the lines stand where they will: measured by what had
// come, they went apart each time another did. It answers what spaces them again, once other faces draw them.
const PLAIN_NUMBER = /^\d*\.?\d+$/u;
function spaceLinesAsWord(root, ahead) {
  // A multiple docx-preview wrote becomes that multiple of --word-line, so a
  // paragraph spaced "auto" is the one whose height follows it.
  const multiply = (style) => {
    if (PLAIN_NUMBER.test(style.lineHeight)) style.lineHeight = `calc(${style.lineHeight} * var(--word-line, 1))`;
  };
  for (const sheet of [...root.querySelectorAll("style")].map((element) => element.sheet).filter(Boolean)) {
    for (const rule of sheet.cssRules) if (rule.style) multiply(rule.style);
  }
  for (const element of root.querySelectorAll("section.docx [style*='line-height']")) multiply(element.style);
  let written = [];
  const space = () => {
    for (const [paragraph, lineHeight] of written) paragraph.style.lineHeight = lineHeight;
    written = spaceLines(root);
  };
  written = spaceLines(root, ahead);
  return space;
}

// spaceLines sets each paragraph's line height, and answers those it set with what each had; by what is known
// `ahead` of faces to come where that is given.
function spaceLines(root, ahead = () => null) {
  const paragraphs = [...root.querySelectorAll("section.docx p")];
  const heightAt = (value) => {
    paragraphs.forEach((paragraph) => paragraph.style.setProperty("--word-line", value));
    return paragraphs.map((paragraph) => parseFloat(getComputedStyle(paragraph).lineHeight));
  };
  const doubled = heightAt("2"), single = heightAt("1");
  paragraphs.forEach((paragraph) => paragraph.style.removeProperty("--word-line"));
  const spaced = paragraphs.map((paragraph, index) => {
    if (!(doubled[index] > single[index])) return null;
    const multiple = single[index] / parseFloat(getComputedStyle(paragraph).fontSize);
    // The largest text in it, where its runs carry their own sizes.
    const runs = [...paragraph.querySelectorAll("span")].filter((span) => span.textContent.trim());
    const largest = runs.reduce((top, run) => (parseFloat(getComputedStyle(run).fontSize) > parseFloat(getComputedStyle(top).fontSize) ? run : top),
      runs[0] ?? paragraph);
    const words = (paragraph.textContent || "").slice(0, 40) || "Hg";
    return { paragraph, multiple, style: getComputedStyle(largest), words, coming: ahead(largest, words, 100) };
  }).filter(Boolean);
  // Each one's text on one line at that font with the browser's normal line height, measured all at once; of one with
  // faces to come, the words of the computer's own, and how far they reach over the baseline.
  const probes = spaced.map(({ words, coming, style }) => {
    const probe = document.createElement("div");
    probe.textContent = (coming ? coming.left : words) || "Hg";
    if (coming) probe.append(Object.assign(document.createElement("i"), { style: "display: inline-block" }));
    Object.assign(probe.style, { position: "absolute", visibility: "hidden", whiteSpace: "nowrap", lineHeight: "normal",
      fontFamily: style.fontFamily, fontSize: "100px", fontWeight: style.fontWeight, fontStyle: style.fontStyle });
    return probe;
  });
  root.append(...probes);
  const natural = probes.map((probe, index) => {
    const { top, height } = probe.getBoundingClientRect();
    const { coming } = spaced[index];
    if (!coming) return height / 100;
    const over = coming.left === null ? 0 : probe.lastChild.getBoundingClientRect().bottom - top;
    const reaches = [...coming.reaches, { over, under: coming.left === null ? 0 : height - over }];
    return (Math.max(...reaches.map((reach) => reach.over)) + Math.max(...reaches.map((reach) => reach.under))) / 100;
  });
  probes.forEach((probe) => probe.remove());
  const heights = spaced.map(({ multiple, style }, index) => multiple * natural[index] * parseFloat(style.fontSize));
  return spaced.flatMap(({ paragraph }, index) => {
    if (!(natural[index] > 0)) return [];
    const had = paragraph.style.lineHeight;
    paragraph.style.lineHeight = `${heights[index].toFixed(2)}px`;
    return [[paragraph, had]];
  });
}

// fitPages draws the pages as wide as the frame (2026-11-06). A wider frame
// zooms them; a narrower one, as on a phone,
// scales each page inside a box of the scaled size instead: WebKit drops table
// borders thinner than a pixel once zoomed down (iOS Safari, 2026-11-05).
// Pages whose page shows them at a size of its own (data-fit="down" on the
// root, named when they were made smaller to fit: a document read on a
// computer at the zoom the person picks, its versions, and pages drawn while
// their editor comes) stay at 100% however narrow the frame, which scrolls
// sideways, as Google Docs' window does. The widest page is as wide as the
// frame and the others are as wide beside it as on paper, but where each is
// shown as wide (data-fit="each": a drive's preview, as Google Drive's).
function fitPages(root, pages) {
  if (!pages.length) return;
  const boxOf = (page) => (page.parentElement?.classList.contains("fit") ? page.parentElement : null);
  for (const page of pages) {
    page.style.transform = "";
    page.style.zoom = "";
  }
  const style = getComputedStyle(root);
  const room = root.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
  // Every page read before any is changed: a file may have hundreds.
  const sizes = pages.map((page) => [page.offsetWidth, page.offsetHeight]);
  const widest = Math.max(...sizes.map(([width]) => width));
  for (const [index, page] of pages.entries()) {
    const [width, height] = sizes[index];
    const scale = root.dataset.fit === "down" ? 1 : room / (root.dataset.fit === "each" ? width : widest);
    let box = boxOf(page);
    if (scale >= 1) {
      box?.replaceWith(page);
      page.style.zoom = String(scale);
      continue;
    }
    if (!box) {
      box = document.createElement("div");
      box.className = "fit";
      page.replaceWith(box);
      box.append(page);
    }
    page.style.transform = `scale(${scale})`;
    box.style.width = `${width * scale}px`;
    box.style.height = `${height * scale}px`;
  }
}


export function note(text) {
  const element = document.createElement("p");
  element.className = "note";
  element.textContent = text;
  return element;
}

async function showPPTX(given, say, root, place) {
  const [{ PptxViewer, RECOMMENDED_ZIP_LIMITS }, { picturesAsShown }] = await Promise.all([
    import(new URL("pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js", vendor).href), import("./light-crops.js"), script("jszip-3.10.2/jszip.min.js"),
  ]);
  // A cropped picture, and a shape filled with one, stand as what they show (light-crops.js).
  const data = await picturesAsShown(given, "pptx");
  root.classList.add("pptx");
  let count = 0;
  // pptx-renderer fits slides to its container's whole width, so it gets one
  // inside the padding.
  const stage = document.createElement("div");
  root.append(stage);
  // The first slide is drawn first: every slide's empty place goes in at once —
  // a few in each frame put a 45-slide deck's first slide 11 frames off —, the
  // first slide is drawn in it, and those in view after it as they come into
  // view, from the next frame on.
  const viewer = await PptxViewer.open(data, stage, {
    zipLimits: RECOMMENDED_ZIP_LIMITS, lazyMedia: true, lazySlides: true, pdfjs: false, fitMode: "contain",
    listOptions: { windowed: true, initialSlides: 1, batchSize: 100_000 },
    onSlideChange: (index) => { if (count) place(say.slide(index + 1, count)); },
  });
  count = viewer.slideCount;
  if (!count) {
    root.replaceChildren(note(say.noSlides));
    return;
  }
  place(say.slide(viewer.currentSlideIndex + 1, count));
}
