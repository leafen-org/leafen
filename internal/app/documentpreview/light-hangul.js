// An italic run's Hangul in the light view (light.js): an Office face's italic
// (light.css) has no Hangul, so its Hangul goes on to the next family the
// run's font list names — the computer's own pick where none follows, which
// on Windows may be another Hangul face than the run's upright Hangul (Noto
// Sans KR beside Malgun Gothic). Each list that names an Office face gets
// "Leafen Hangul" right after it, the face its upright Hangul is drawn in,
// so the italic Hangul is that face, slanted, as Word draws it. A list whose
// East Asian letters are set in a font with serifs gets one before all of it
// (light-serif.js), but in a workbook, whose letters the editor's engine draws
// in its one plain face.
import { withSerif } from "./light-serif.js";

const OFFICE_FACE = /^\s*["']?(?:calibri|calibri light|cambria)["']?\s*$/iu;
const HANGUL_FAMILY = "Leafen Hangul";

/** A font list with the Hangul family right after its first Office face; any other list as it was. */
export function withHangul(list) {
  if (!list || list.includes(HANGUL_FAMILY)) return list;
  const families = list.split(",");
  const at = families.findIndex((family) => OFFICE_FACE.test(family));
  if (at < 0) return list;
  families.splice(at + 1, 0, ` "${HANGUL_FAMILY}"`);
  return families.join(",");
}

function giveHangul(style, serifs) {
  const list = style.fontFamily;
  const next = serifs ? withSerif(withHangul(list)) : withHangul(list);
  if (next !== list) style.fontFamily = next;
}

// Every font list under node: a style sheet's rules and the elements' own.
function giveHangulUnder(node, serifs) {
  if (!(node instanceof Element)) return;
  const sheets = node instanceof HTMLStyleElement ? [node] : [...node.querySelectorAll("style")];
  for (const sheet of sheets) {
    for (const rule of sheet.sheet?.cssRules ?? []) if (rule.style) giveHangul(rule.style, serifs);
  }
  if (node instanceof HTMLElement && node.style.fontFamily) giveHangul(node.style, serifs);
  for (const element of node.querySelectorAll("[style*='font-family']")) giveHangul(element.style, serifs);
}

/** Gives every font list drawn in root the Hangul family, and with `serifs` the one with serifs it wants: those there now, and those its engine draws later (a slide, a row). */
export function keepHangulFace(root, { serifs = false } = {}) {
  giveHangulUnder(root, serifs);
  new MutationObserver((changes) => {
    for (const change of changes) for (const node of change.addedNodes) giveHangulUnder(node, serifs);
  }).observe(root, { childList: true, subtree: true });
}
