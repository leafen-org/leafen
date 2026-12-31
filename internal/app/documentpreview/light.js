// The light way to read a Word, Excel or PowerPoint file: Leafen's file
// preview's (preview.js), and the Office Editor's where it doesn't edit — a
// phone, someone who may only view, a browser without the graphics its
// engines draw with, a file they can't open —, whose package carries these
// files as its own (catalog-apps/office-editor/build-package.mjs).
// docx-preview, SheetJS and pptx-renderer (vendor/, each beside its license)
// draw it to read, loaded only when a file of their kind opens.
import { readyFor, script } from "./light-ready.js";
import { keepHangulFace } from "./light-hangul.js";
import { linesAhead, wearAll, wearEditorFonts, wearKeptFirst } from "./light-fonts.js";
import { followLinked } from "./light-linked.js";

const vendor = new URL("./vendor/", import.meta.url);

export const lightWords = {
  en: {
    unreadable: "This sheet can't be shown here.", unreadableWhy: "The file is damaged or isn't an Excel workbook.", noSlides: "This presentation has no slides to show.",
    pickCell: "Select a cell to see its value", sheetsLeft: "Scroll sheets left", sheetsRight: "Scroll sheets right",
    unseenHere: "This sheet has things that can't be shown here:", unseenCharts: "some charts", unseenPictures: "some pictures", unseenShapes: "some shapes", unseenSlicers: "slicers",
    unseenControls: "buttons and other form controls", unseenObjects: "some objects", unseenRules: "some conditional formatting", chartSeries: "Series",
    zoom: "Zoom", zoomIn: "Zoom in", zoomOut: "Zoom out",
    slide: (at, of) => `Slide ${at} of ${of}`,
  },
  ko: {
    unreadable: "이 시트는 여기서 보여 줄 수 없습니다.", unreadableWhy: "파일이 손상되었거나 Excel 통합 문서가 아닙니다.", noSlides: "이 프레젠테이션에는 보여 줄 슬라이드가 없습니다.",
    pickCell: "셀을 선택하여 값을 확인하세요", sheetsLeft: "시트 목록을 왼쪽으로", sheetsRight: "시트 목록을 오른쪽으로",
    unseenHere: "이 시트에는 여기에 표시할 수 없는 것이 있습니다:", unseenCharts: "일부 차트", unseenPictures: "일부 그림", unseenShapes: "일부 도형", unseenSlicers: "슬라이서",
    unseenControls: "단추 같은 양식 컨트롤", unseenObjects: "일부 개체", unseenRules: "일부 조건부 서식", chartSeries: "계열",
    zoom: "확대/축소", zoomIn: "확대", zoomOut: "축소",
    slide: (at, of) => `슬라이드 ${at} / ${of}`,
  },
};

// showLight draws the file into root; place says where it is, as a slide count. editorFonts has a
// document's or a deck's text drawn in the editor's faces (light-fonts.js): true where the Office
// Editor's package has this file, else the address of that package's files (the preview's frame).
// changes draws a document's tracked changes as what was put in and what was taken out (ins and del,
// which the page reading it shows as it chooses); "rejected" draws it without them, as it was before, and
// "accepted", as without it, as if they were all accepted (light-settled.js). region has a workbook's numbers written as its region writes them, as the editor's engine
// draws them ({ locale: "de-DE", date: "dd.mm.yyyy" }, light-number-words.js); without it, as SheetJS does.
// links is told what of a document or a sheet links but the browser doesn't follow, as it is pointed at or pressed (light-linked.js).
export async function showLight(ext, data, say, { root, tabs, place, name, editorFonts = false, changes = false, region = null, links = null }) {
  root.hidden = false;
  if (links && ext !== "pptx") followLinked(root, links);
  // An italic run's Hangul stays in the face its upright Hangul is drawn in (light-hangul.js), and a document's or a
  // deck's text set in a font with serifs is in one from the start (light-serif.js).
  keepHangulFace(root, { serifs: ext === "docx" || ext === "pptx" });
  // A document's lines stand and its pages end by the faces it is drawn in: again once the editor's have come. Those
  // this browser keeps it wears before it shows (wearKeptFirst).
  if (editorFonts && (ext === "docx" || ext === "pptx")) {
    void wearEditorFonts(root, typeof editorFonts === "string" ? editorFonts : undefined, () => root.wordRead?.again(), { kind: ext, bytes: data });
  }
  // What is drawn apart from what is shown — a document's shapes (light-doc-charts.js), a deck's slides to be printed
  // (light-deck-paper.js) — is in the same faces: answers what waits for those of what is drawn in `stage` then.
  const dress = (stage) => {
    keepHangulFace(stage, { serifs: true });
    if (!editorFonts) return () => Promise.resolve();
    void wearEditorFonts(stage, typeof editorFonts === "string" ? editorFonts : undefined, undefined, { kind: ext, bytes: data });
    return () => wearAll(stage);
  };
  if (ext === "docx") return showDOCX(data, say, root, changes, dress);
  // A CSV file is a sheet named for its file whose cells keep their words as written ("1" stands
  // left, its tab "〈name〉.csv"). The sheet view's modules come only for a sheet — a document or a
  // deck is drawn without waiting for them —, with SheetJS (readyFor). The Office Editor's package
  // (the editor, the office's reading and the drive's preview: editorFonts) draws a sheet the
  // office's way; a page's embed, without it, its own.
  if (ext === "xlsx" || ext === "csv") {
    void readyFor(ext);
    const { showXLSX } = await import("./light-sheet.js");
    return showXLSX(data, say, root, tabs, ext === "csv" ? name || "" : null, Boolean(editorFonts), ext === "xlsx" ? region : null);
  }
  return showPPTX(data, say, root, place, dress);
}

// What draws each kind is loaded as light-ready.js has it, which a page may load ahead.
export { readyFor, script } from "./light-ready.js";

async function showDOCX(given, say, root, changes, dress, settles = false) {
  const pages = Promise.all([import("./light-pages.js"), import("./light-page-heads.js"), import("./light-crops.js"), import("./light-lines.js"), import("./light-notes.js"), import("./light-table-look.js"), import("./light-cell-looks.js"),
    import("./light-letters.js"), import("./light-breaks.js"), import("./light-tabs.js"), import("./light-page-borders.js"), import("./light-doc-charts.js"), import("./light-doc-floats.js")]);
  await script("jszip-3.10.2/jszip.min.js");
  await script("docx-preview-0.4.1/docx-preview.min.js");
  const [{ cutPages }, { markModel, pageHeads, wholeFields }, { picturesAsShown }, { linesFromRunFonts, spacedWhole, spaceLinesAsWord, wearUsual }, { standNotes }, { laidOutAsOlder, tableStyles }, { looksWorn }, { symbolLetter }, { joinSections, partPages, standParts }, { standTabs }, { nameBordered }, { docDrawings }, { placeFloats, standFloats }] = await pages;
  // A cropped picture stands as what it shows (light-crops.js).
  const way = changes === "rejected" ? "rejected" : changes === true ? null : "accepted";
  // Changes the page can't show or hide by itself, being more than words (a row, a page's size): drawn again for that.
  const told = { more: settles };
  const data = await picturesAsShown(await wholeFields(given, way, told), "docx");
  root.classList.add("docx");
  const { docx } = globalThis;
  const options = {
    className: "docx", inWrapper: true, ignoreLastRenderedPageBreak: false, useBase64URL: true,
    renderChanges: !way, renderComments: false,
  };
  const tableStyle = tableStyles(told.styles);
  const worn = new Set();
  const read = async () => {
    const model = await docx.parseAsync(data, options);
    markModel(model, tableStyle, worn);
    return model;
  };
  const model = await read();
  await spacedWhole(model, data);
  partPages(model);
  nameBordered(model, told.borders);
  const drawn = await docx.renderDocument(model, options);
  // What the document drawn here before it asked for is no more.
  root.wordRead = undefined;
  // Not seen till its lines stand as Word's: as docx-preview draws them they are closer, and came apart as one read.
  const seen = root.style.visibility;
  root.style.visibility = "hidden";
  let space;
  let tabs;
  try {
    root.replaceChildren(looksWorn(worn), ...drawn);
    joinSections([...root.querySelectorAll("section.docx")]);
    wearUsual(root);
    standParts(root);
    standNotes(root, model);
    standFloats([root], told.floats);
    await placeTablesAsWord(data, root, laidOutAsOlder);
    await listsAsWord(data, root, symbolLetter);
    await wearKeptFirst(root);
    const lines = spaceLinesAsWord(root, await linesAhead(root), await linesFromRunFonts(data));
    // The pages' text; their headers and footers as each page gets its own (light-page-heads.js).
    tabs = () => standTabs([...root.querySelectorAll("section.docx > :is(article, ol)")]);
    tabs();
    space = () => (lines(), tabs());
  } finally {
    root.style.visibility = seen;
  }
  const heads = await pageHeads(model, root, async (change) => {
    const bare = await read();
    partPages(bare);
    change(bare);
    const others = joinSections((await docx.renderDocument(bare, options)).flatMap((node) => [...(node.querySelectorAll?.("section.docx") ?? [])]));
    standFloats(others, told.floats);
    return others;
  }, told.borders);
  const fit = () => fitPages(root, [...root.querySelectorAll("section.docx")]);
  // Its charts and shapes are drawn once its pages show, and are put in them as they are cut (light-doc-charts.js).
  const drawings = docDrawings(told.drawings, {
    data, given, dress, series: (nth) => `${say.chartSeries} ${nth}`, live: () => heads.sections[0]?.isConnected, told: () => drawings.wear(root),
  });
  const cut = cutPages(root, { ...heads, dress: (...pages) => (heads.dress(...pages), placeFloats(root, told.floats), drawings.wear(root)) }, fit);
  // What a page asks of the document drawn: its pages cut again as its faces have come, its paragraphs read whole, and
  // its suggested changes shown (true) or settled ("accepted", "rejected") where that takes drawing it again. It is ready
  // to be printed once its charts and shapes are drawn.
  root.wordRead = {
    again: () => root.isConnected && cut.again(space), whole: (run) => cut.whole(() => {
      try {
        return run();
      } finally {
        tabs(); // words may have been put before one
      }
    }),
    settle: told.more ? (to) => {
      const at = root.scrollTop;
      return showDOCX(given, say, root, to, dress, true).then(() => void (root.scrollTop = at));
    } : undefined,
    ready: async () => {
      await drawings.ready;
      await Promise.all([...root.querySelectorAll("img")].map((picture) => picture.decode().catch(() => undefined)));
    },
  };
  addEventListener("resize", fit);
  standsFor(root, () => removeEventListener("resize", fit));
}

// standsFor lets go of what was drawn in the same place before, and keeps how what is drawn now is let go of: a file
// followed as it changes is drawn there again and again. A moment later, as a page shows the one before till then.
function standsFor(root, gone) {
  if (root.drawnGone) setTimeout(root.drawnGone, 5_000);
  root.drawnGone = gone;
}

// placeTablesAsWord sets each table where the Word a document was laid out
// for (its compatibility mode) puts it. Word 2010 and older line the first
// cell's text up with the margin, so the table's border stands out past the
// margin by that cell's left margin; Word 2013 and later put the border on
// the margin. docx-preview always does the latter, and a mode-14 file wants
// the former (its table 8px left of the text).
async function placeTablesAsWord(data, root, laidOutAsOlder) {
  const zip = await globalThis.JSZip.loadAsync(data);
  if (!laidOutAsOlder(await zip.file("word/settings.xml")?.async("string"))) return;
  const tables = [...root.querySelectorAll("section.docx table")].filter((table) => !table.parentElement?.closest("table"));
  // One laid out from the right (light-direction.js) stands out past the right one. One set in the middle, or at the
  // margin it doesn't start at, stands there.
  const shifts = tables.map((table) => {
    const cell = table.querySelector("td");
    if (!cell || table.style[table.classList.contains("from-right") ? "marginRight" : "marginLeft"] === "auto") return 0;
    const { paddingLeft, paddingRight, borderLeftWidth, borderRightWidth } = getComputedStyle(cell);
    // Half of the line at its edge is in the cell's room already (light-table-look.js), and the other stands past it.
    const [room, line] = table.classList.contains("from-right") ? [paddingRight, borderRightWidth] : [paddingLeft, borderLeftWidth];
    const past = (parseFloat(room) || 0) + (parseFloat(line) || 0);
    return table.classList.contains("from-right") ? past : -past;
  });
  // The whole table moves, as wide as before: a negative margin would widen an
  // auto-width table by as much. Not by a transform, which drew its lines
  // between the screen's pixels, gray and a seam between two filled cells.
  tables.forEach((table, index) => {
    if (shifts[index]) Object.assign(table.style, { position: "relative", left: `${shifts[index] + (parseFloat(table.style.left) || 0)}px` });
  });
}

// listsAsWord draws a list as Word does where docx-preview doesn't: a bullet
// written in a symbol face as the letter it stands for, and a style's
// contextual spacing — no space between two paragraphs of that same style,
// as Word's "List Bullet" — so the items of a list stand close together
// (2026-11-15: 19px apart where docx-preview left each one's 10pt after).
async function listsAsWord(data, root, symbolLetter) {
  for (const sheet of [...root.querySelectorAll("style")].map((element) => element.sheet).filter(Boolean)) {
    for (const rule of sheet.cssRules) {
      if (!rule.style?.content || !rule.selectorText?.endsWith(":before")) continue;
      // A symbol face's private letters (U+F0xx, its own byte) that lists use as bullets: no browser face has them there,
      // so docx-preview drew a box where "•" belongs (2026-11-15).
      if (/[\uf020-\uf0ff]/u.test(rule.style.content)) {
        const font = (rule.style.fontFamily ?? "").replace(/["']/g, "");
        rule.style.content = rule.style.content.replace(/[\uf020-\uf0ff]/gu, (letter) => symbolLetter(font, letter.charCodeAt(0) & 0xff) || letter);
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
  const numbered = [...root.querySelectorAll("section.docx p[class*='-num-']")];
  for (const paragraph of numbered) {
    const hang = -parseFloat(getComputedStyle(paragraph).textIndent);
    if (hang > 0) paragraph.style.setProperty("--word-hang", `${hang}px`);
  }
  // A number or bullet in its paragraph mark's letters — its style's, as a run of it with none of its own has them —,
  // where its level names none of its own, as Word draws it: docx-preview's took the page's, 11pt in the computer's
  // face, beside 10.5pt words in the editor's. Measured all at once, then given.
  const marks = numbered.map((paragraph) => paragraph.appendChild(document.createElement("span")));
  const letters = marks.map((mark) => {
    const { fontSize, fontFamily, fontWeight, fontStyle } = getComputedStyle(mark);
    return { fontSize, fontFamily, fontWeight, fontStyle };
  });
  marks.forEach((mark) => mark.remove());
  numbered.forEach((paragraph, index) => Object.assign(paragraph.style, letters[index]));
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

// fitPages draws the pages as wide as the frame (2026-11-06). A wider frame
// zooms them; a narrower one, as on a phone,
// scales each page inside a box of the scaled size instead: WebKit drops table
// borders thinner than a pixel once zoomed down (iOS Safari, 2026-11-05).
// Pages whose page shows them at a size of its own (data-fit="down" on the
// root, named when they were made smaller to fit: a document read on a
// computer at the zoom the person picks, its versions, and pages drawn while
// their editor comes) stay at 100% however narrow the frame, which scrolls
// sideways. The widest page is as wide as the frame and the others are as wide
// beside it as on paper, but where each is shown as wide (data-fit="each": a
// drive's preview).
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

async function showPPTX(given, say, root, place, dress) {
  const [{ openDeck }, { deckPaper, picturesAhead }] = await Promise.all([import("./light-deck.js"), import("./light-deck-paper.js")]);
  root.deckRead = undefined;
  root.classList.add("pptx");
  let count = 0;
  // pptx-renderer fits slides to its container's whole width, so it gets one
  // inside the padding.
  const stage = document.createElement("div");
  root.append(stage);
  // Not seen till its first slide's text wears the editor's faces this browser keeps (wearKeptFirst).
  const seen = root.style.visibility;
  root.style.visibility = "hidden";
  // The first slide is drawn first: every slide's empty place goes in at once —
  // a few in each frame put a 45-slide deck's first slide 11 frames off —, the
  // first slide is drawn in it, and those in view after it as they come into
  // view, from the next frame on.
  let opened;
  try {
    opened = await openDeck(given, stage, {
      list: { windowed: true, initialSlides: 1, batchSize: 100_000 },
      onSlideChange: (index) => { if (count) place(say.slide(index + 1, count)); },
    });
    await wearKeptFirst(root);
  } finally {
    root.style.visibility = seen;
  }
  const { viewer, draw } = opened;
  count = viewer.slideCount;
  if (!count) {
    root.replaceChildren(note(say.noSlides));
    return;
  }
  place(say.slide(viewer.currentSlideIndex + 1, count));
  root.deckRead = deckPaper({ count, wide: Math.round(viewer.slideWidth), tall: Math.round(viewer.slideHeight), dress, draw });
  void picturesAhead(viewer.presentationData.mediaResolver, () => stage.isConnected);
  standsFor(root, () => viewer.destroy());
}
