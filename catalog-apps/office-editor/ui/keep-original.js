// The spreadsheet engine reads a cell's text as one plain string: formatting
// on part of a cell's text (bold, italic, underline, strikethrough, a colour
// on some words — Excel's rich text, a run with its own properties in the
// shared strings or in a cell's inline string) doesn't reach it, and its Save
// writes each cell's text plain. Saving such a workbook here would take that
// formatting out of the file without the person knowing. So the first save
// of one asks first, keeping the original as it is by default: the changes go
// in a copy beside it, as Leafen keeps a copy when someone saved first, or,
// chosen, over the original, whose file as it was stays in the version
// history. A Leafen that can't keep a save as a copy (context.file
// .canSaveCopy) offers saving over it or not saving, with not saving first.
// The word processor and the presentations keep such formatting as they read
// it, so they ask nothing.

import { script } from "./light.js";

/** The question's words where Leafen's catalogs don't hand them (a Leafen older than the question). */
export const keepWords = {
  en: {
    keepTitle: "Formatting on part of a cell won’t be saved",
    keepBody: "Some cells in this file have formatting on only part of their text, such as bold, underlined or coloured words. This editor can’t keep it: saving here gives that text its cell’s own formatting.",
    keepBodyCells: "You changed cells whose text had formatting on only part of it, such as bold, underlined or coloured words ({{cells}}). This editor can’t keep that formatting: saving gives their text the cell’s own formatting. Every other cell keeps its formatting.",
    keepCopy: "Save as a copy",
    keepCopyHint: "The original stays as it is; your changes go in a new file right below it.",
    keepOriginal: "Save over the original",
    keepOriginalHint: "That formatting is lost. The file as it is now stays in the version history.",
    keepCancel: "Don’t save",
  },
  ko: {
    keepTitle: "칸 일부의 서식은 저장되지 않습니다",
    keepBody: "이 파일에는 칸 글자의 일부에만 준 서식(굵게, 밑줄, 색 등)이 있습니다. 이 편집기는 그 서식을 지키지 못해, 여기서 저장하면 그 글자가 칸의 기본 서식으로 바뀝니다.",
    keepBodyCells: "글자 일부에만 서식(굵게, 밑줄, 색 등)이 있던 칸을 고쳤습니다({{cells}}). 이 편집기는 그 서식을 지키지 못해, 저장하면 그 칸의 글자가 칸의 기본 서식으로 바뀝니다. 다른 칸의 서식은 그대로 남습니다.",
    keepCopy: "사본으로 저장",
    keepCopyHint: "원본은 그대로 두고, 고친 내용은 바로 아래 새 파일로 들어갑니다.",
    keepOriginal: "원본에 저장",
    keepOriginalHint: "그 서식은 사라집니다. 지금 파일은 버전 기록에 남습니다.",
    keepCancel: "저장하지 않음",
  },
};

// A run of a string item with properties of its own: <r><rPr> holding at
// least one property, with or without a namespace prefix.
const formattedRun = /<(?:[\w.-]+:)?r>\s*<(?:[\w.-]+:)?rPr>\s*<(?!\/)/u;

/**
 * Whether an xlsx file has formatting on part of a cell's text: a run with
 * properties in its shared strings or in a sheet's inline strings. A file
 * that can't be read as one says no — the engine can't open it either.
 */
export async function hasPartialFormat(bytes) {
  if (!globalThis.JSZip) await script("jszip-3.10.2/jszip.min.js");
  const zip = await globalThis.JSZip.loadAsync(bytes);
  const parts = Object.keys(zip.files).filter((name) => /^xl\/sharedStrings\.xml$/iu.test(name));
  parts.push(...Object.keys(zip.files).filter((name) => /^xl\/worksheets\/[^/]+\.xml$/iu.test(name)));
  for (const name of parts) {
    const text = await zip.file(name).async("string");
    if (formattedRun.test(text)) return true;
  }
  return false;
}

/**
 * The guard on saving a file over the original: `ask` answers how the next
 * save goes — "copy", "original", "cancel", or "" when there is nothing to
 * ask — and `done` says a save went through. Where the save was judged
 * (keep-parts.js: `lost` names the changed cells formatted in part, the
 * others kept), it asks about cells not asked about before, and a save that
 * went through settles those, so changing another such cell later asks
 * again; unjudged, it asks on the first save and a save that went through
 * leaves the file in view with no such formatting, so nothing more is
 * asked. Only an xlsx file is read, from `reading` (its bytes as opened).
 */
export function keepOriginal({ ext, reading, say, canCopy }) {
  const found = ext === "xlsx" ? reading.then((bytes) => hasPartialFormat(new Uint8Array(bytes))).catch(() => false) : Promise.resolve(false);
  let settled = false;
  const answered = new Set();
  // The same cell by where it was in the file opened: a row put in above it gives it another address.
  const named = ({ sheet, ref, was }) => was ?? `${sheet}!${ref}`;
  return {
    async ask(lost = [], judged = false) {
      if (!await found) return "";
      if (!judged) return settled ? "" : question(say, canCopy, lost);
      const fresh = lost.filter((cell) => !answered.has(named(cell)));
      return fresh.length ? question(say, canCopy, fresh) : "";
    },
    done(lost = [], judged = false) {
      if (!judged) settled = true;
      for (const cell of lost) answered.add(named(cell));
    },
  };
}

/** The changed cells formatted in part, as a formula names them: the first five, and "…" for more. */
function cellNames(lost) {
  const named = lost.slice(0, 5).map(({ sheet, ref }) => `${/^[\p{L}\p{N}_]+$/u.test(sheet) ? sheet : `'${sheet.replaceAll("'", "''")}'`}!${ref}`);
  return lost.length > named.length ? `${named.join(", ")} …` : named.join(", ");
}

/**
 * Asks in a window over the editor, the keys its: Enter takes the choice
 * that keeps the original — saving a copy, or not saving where no copy can
 * be kept — and Escape doesn't save. Answered, the focus goes back where it
 * was, so the next key lands in the sheet.
 */
function question(say, canCopy, lost) {
  const before = document.activeElement;
  const dialog = document.createElement("dialog");
  dialog.className = "keep";
  dialog.setAttribute("aria-labelledby", "keepTitle");
  dialog.dataset.keepOriginal = "";
  const title = Object.assign(document.createElement("h2"), { id: "keepTitle", className: "keepTitle", textContent: say.keepTitle });
  const named = lost.length && typeof say.keepBodyCells === "string";
  const body = Object.assign(document.createElement("p"), { className: "keepBody",
    textContent: named ? say.keepBodyCells.replace(/\{\{cells\}\}/gu, cellNames(lost)) : say.keepBody });
  const choice = (value, name, hint) => {
    const button = Object.assign(document.createElement("button"), { type: "button", className: "keepChoice", value });
    button.dataset.keepChoice = value;
    button.append(Object.assign(document.createElement("span"), { className: "keepName", textContent: name }),
      Object.assign(document.createElement("span"), { className: "keepHint", textContent: hint }));
    return button;
  };
  const choices = [
    ...(canCopy ? [choice("copy", say.keepCopy, say.keepCopyHint)] : []),
    choice("original", say.keepOriginal, say.keepOriginalHint),
  ];
  const cancel = Object.assign(document.createElement("button"), { type: "button", className: "keepCancel", value: "cancel", textContent: say.keepCancel });
  cancel.dataset.keepChoice = "cancel";
  dialog.append(title, body, ...choices, cancel);
  document.body.append(dialog);
  return new Promise((resolve) => {
    for (const button of [...choices, cancel]) button.addEventListener("click", () => dialog.close(button.value));
    dialog.addEventListener("close", () => {
      dialog.remove();
      before?.focus?.({ preventScroll: true });
      resolve(dialog.returnValue || "cancel");
    }, { once: true });
    dialog.showModal();
    (canCopy ? choices[0] : cancel).focus();
  });
}
