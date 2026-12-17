import { NODE_VIEWS_DRAWN_EVENT } from "@/components/editor/nativeTiptapLiveState";
import { actedSince } from "./actedSince";
import { afterStart, whenIdle } from "./startSettled";
import { holdsMoreElementsThan } from "./elementCount";

/**
 * On a large page, every piece of the bundled faces its text is drawn in is
 * loaded once, so that a character from a piece not fetched yet no longer
 * lays the whole page out again.
 *
 * The bundled faces (typography.css) are cut in pieces by the characters they
 * hold (unicode-range), each fetched as a character first needs it. While any
 * piece of a face has not come, Chrome counts every text drawn in that face as
 * drawn in one still loading, and as any piece of any face arrives it lays
 * out again all such text, not only what the new piece draws
 * (FontFallbackMap::FontsNeedUpdate). On a page of 30,000 lines each new
 * syllable typed from a piece not fetched yet took 0.67–1.34 s; with every
 * piece of the faces in use loaded, typing them took no long task
 * (2026-12-07, Chrome on a Mac).
 * Loading them all costs the tab 25–60 MB and, the first time, 4 MB of
 * download, so it is done only where that pass costs a person something: one
 * pass took about 2.2 µs an element (CPU ×1), so from this many elements it is
 * a long task (50 ms) on a computer half as fast.
 */
const LARGE_PAGE_ELEMENTS = 10_000;
// The pieces' bytes come first, a few at a time at low priority, as the
// offline worker warms its files, so the page's own reads keep their
// connections; the faces are loaded together after, from here — one or two
// passes for all of them, not one as each arrives. The bytes are fetched, not
// read into faces of their own: a face the page draws nothing in laid the
// page out again as well as each arrived. Nor are the pieces loaded a few at
// a time at idle moments: whatever comes in one go, one piece or sixty, is
// one whole pass over the page (a 30,000-line page, CPU ×4: 2.9 s for one
// piece, 2.8–3.4 s for each of sixteen groups of eight; 2026-12-07).
const FETCH_AT_ONCE = 4;
// That one pass is made at a pause of the person's.
const PAUSE_MS = 1_500;

let warming = false;

const largePage = () => holdsMoreElementsThan(document, LARGE_PAGE_ELEMENTS - 1);

const unquoted = (family: string) => family.trim().replace(/^["']|["']$/gu, "");
const groupOf = (family: string, style: string, weight: string) =>
  `${unquoted(family)}|${style || "normal"}|${weight || "normal"}`;
// A bundled face's stand-in (a device face, typography.css) has no pieces to fetch.
const bundled = (family: string) => unquoted(family).startsWith("Leafen ") && !unquoted(family).endsWith(" Fallback");

/**
 * The pieces not loaded yet of each bundled face something on the page has
 * been drawn in, by face (family, style and weight, as the browser groups
 * them): a face no text has asked for yet is left as it is.
 */
function piecesToLoad(): Map<string, FontFace[]> {
  const faces = new Map<string, { waiting: FontFace[]; used: boolean }>();
  document.fonts.forEach((piece) => {
    if (!bundled(piece.family)) return;
    const group = groupOf(piece.family, piece.style, piece.weight);
    const face = faces.get(group) ?? { waiting: [], used: false };
    faces.set(group, face);
    if (piece.status === "unloaded") face.waiting.push(piece);
    else if (piece.status !== "error") face.used = true;
  });
  const toLoad = new Map<string, FontFace[]>();
  for (const [group, face] of faces) if (face.used && face.waiting.length > 0) toLoad.set(group, face.waiting);
  return toLoad;
}

/** The addresses of every piece of these faces, read from the page's @font-face rules (a FontFace doesn't give its own). */
function pieceAddresses(groups: Set<string>): string[] {
  const addresses = new Set<string>();
  const read = (rules: CSSRuleList) => {
    for (let index = 0; index < rules.length; index += 1) {
      const rule = rules[index];
      if (rule instanceof CSSImportRule && rule.styleSheet) {
        try { read(rule.styleSheet.cssRules); } catch { /* another origin's sheet */ }
        continue;
      }
      if (!(rule instanceof CSSFontFaceRule)) continue;
      const { style } = rule;
      if (!groups.has(groupOf(style.getPropertyValue("font-family"), style.getPropertyValue("font-style"), style.getPropertyValue("font-weight")))) continue;
      const address = /url\(\s*["']?([^"')]+)["']?\s*\)/u.exec(style.getPropertyValue("src"))?.[1];
      if (address && new URL(address, location.href).origin === location.origin) addresses.add(address);
    }
  };
  for (const sheet of Array.from(document.styleSheets)) {
    try { read(sheet.cssRules); } catch { /* another origin's sheet */ }
  }
  return [...addresses];
}

/** Fetches every address, a few at a time at low priority; false where one didn't come (the server away). */
async function fetchAll(addresses: string[]): Promise<boolean> {
  const waiting = [...addresses];
  let failed = false;
  const next = async () => {
    for (let address = waiting.shift(); address !== undefined && !failed; address = waiting.shift()) {
      try {
        const response = await fetch(address, { priority: "low" });
        if (!response.ok) throw new Error(`${response.status}`);
        await response.arrayBuffer();
      } catch {
        failed = true;
      }
    }
  };
  await Promise.all(Array.from({ length: FETCH_AT_ONCE }, next));
  return !failed;
}

/** Resolves at an idle moment of a shown page the person has left alone for a moment. */
function atPause(): Promise<void> {
  return new Promise((resolve) => {
    const check = () => {
      if (document.visibilityState === "visible" && !actedSince(performance.now() - PAUSE_MS)) whenIdle(resolve);
      else window.setTimeout(check, PAUSE_MS);
    };
    check();
  });
}

async function loadWhole(pieces: Map<string, FontFace[]>) {
  // A piece that didn't come leaves the rest for the next look.
  if (!(await fetchAll(pieceAddresses(new Set(pieces.keys()))))) return;
  await atPause();
  // A page left meanwhile for a small one keeps the faces as they are.
  if (!largePage()) return;
  const waiting = [...pieces.values()].flat().filter((piece) => piece.status === "unloaded");
  await Promise.all(waiting.map((piece) => piece.load().catch(() => undefined)));
}

function look() {
  if (warming || !largePage()) return;
  const pieces = piecesToLoad();
  if (pieces.size === 0) return;
  warming = true;
  void loadWhole(pieces).finally(() => { warming = false; });
}

/**
 * Looks once the start has settled; again whenever the page starts loading a
 * piece: a page that grew large, a new face drawn (a serif page, italics,
 * another language's), a character from a piece not fetched yet; and again
 * once an editor has drawn all the lines it draws a part a frame (a long
 * page opening, a long paste — NativeEditorContent.tsx). A page that comes
 * and draws slowly grows large after both the start's look and the pieces
 * its characters need, which came while it was small: nothing looked again
 * until the person's first press brought a new piece, and that press paid a
 * pass of its own before the warmup's (2026-12-07: a page of 30,000 lines
 * drawn over 170 s in the Windows app; its first click took 1.2 s, then a
 * frame of 5.9 s).
 */
export function loadFontsWholeOnLargePages() {
  if (typeof document === "undefined" || !document.fonts) return;
  afterStart(look);
  document.fonts.addEventListener("loading", look);
  window.addEventListener(NODE_VIEWS_DRAWN_EVENT, () => whenIdle(look));
}
