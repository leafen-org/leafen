/**
 * A wrapped cell's row grows and shrinks with the words as they are written.
 * The box they are written in stands over the cell and gives it no height, so
 * the cell keeps the height it had for its value (noteCellHeight,
 * `--cell-rest`); a title's or a text's in a column that wraps is given the
 * height its words now take instead, a line at a time, as the closed cell
 * will have for them: the rows under it move as a line comes or goes and not
 * all at once as the box closes. The box and the caret stay where they are,
 * the cell's top standing still. A column narrower than the box (240px at
 * least) breaks the words sooner than the box does, and a touch screen writes
 * them larger than it shows them (16/24 for a phone's 20px lines, a tablet's
 * 21px ones): there the lines are counted as the closed cell draws them, at
 * its width, size and line height, on a copy of them out of sight.
 */

const WORDS = '[data-cell-editor] [contenteditable="true"], [data-cell-editor] [data-rich-cell-shown]';
const px = (value: string) => parseFloat(value) || 0;

/** A wrapped cell as it is closed: what stands round its words, the least height it has, and the width, the size and the lines it gives them. */
type Closed = { round: number; least: number; width: number; size: string; line: string };
const closed = new WeakMap<HTMLElement, Closed>();
// The fields watched now, each till it is left.
const watched = new WeakSet<HTMLElement>();

/** Notes a wrapped cell's own room, read before its words are written; none for a cell of one line or another kind of value. */
export function noteWrappedCell(cell: HTMLElement) {
  const words = cell.dataset.wrap === "true" && cell.dataset.cellTyping === "text" ? cell.querySelector<HTMLElement>(WORDS) : null;
  if (!words) { closed.delete(cell); return; }
  const field = getComputedStyle(words), own = getComputedStyle(cell);
  closed.set(cell, { least: px(own.minHeight), size: field.fontSize, line: field.lineHeight, width: words.clientWidth - px(field.paddingLeft) - px(field.paddingRight),
    round: px(field.paddingTop) + px(field.paddingBottom)
      + px(own.paddingTop) + px(own.paddingBottom) + px(own.borderTopWidth) + px(own.borderBottomWidth) });
}

// Gives a wrapped cell being written in the height its words take, `height` high themselves.
function grow(cell: HTMLElement, { round, least }: Closed, height: number) {
  const rest = `${Math.max(least, round + height)}px`;
  if (height && cell.style.getPropertyValue("--cell-rest") !== rest) cell.style.setProperty("--cell-rest", rest);
}

// Words as the closed cell breaks and draws them, out of sight: `like` lends its font and its marks' look.
function copyAt({ width, size, line }: Closed, like: HTMLElement) {
  const copy = like.cloneNode(false) as HTMLElement, own = getComputedStyle(like);
  for (const { name } of [...copy.attributes]) if (name !== "class" && !name.startsWith("data-rich-cell")) copy.removeAttribute(name);
  copy.setAttribute("aria-hidden", "true");
  Object.assign(copy.style, { position: "fixed", insetBlockStart: "0", insetInlineStart: "0", boxSizing: "content-box", width: `${width}px`,
    height: "auto", minHeight: line, padding: "0", border: "0", visibility: "hidden", pointerEvents: "none", contain: "layout style",
    whiteSpace: "pre-wrap", wordBreak: "break-word", lineHeight: line, letterSpacing: own.letterSpacing, direction: own.direction,
    fontFamily: own.fontFamily, fontSize: size, fontWeight: own.fontWeight, fontStyle: own.fontStyle });
  document.body.append(copy);
  return copy;
}

// Whether a field breaks or draws its words otherwise than its closed cell does.
function drawnOtherwise(field: HTMLElement, { width, size, line }: Closed) {
  const { fontSize, lineHeight } = getComputedStyle(field);
  return field.clientWidth > width + 1 || fontSize !== size || lineHeight !== line;
}

/**
 * Keeps it so while its field is written in: told only as the words take
 * another line or give one up, before that frame is painted. Where the box
 * draws them otherwise than the closed cell each letter is also put in the
 * copy, which costs a little.
 */
export function growWithWords(cell: HTMLElement) {
  const rest = closed.get(cell);
  const field = rest && typeof ResizeObserver !== "undefined" ? cell.querySelector<HTMLElement>('[data-cell-editor] [contenteditable="true"]') : null;
  if (!rest || !field || watched.has(field)) return;
  watched.add(field);
  const written = () => field.isConnected && (field === document.activeElement || Boolean(field.dataset.fieldHeld));
  let copy: HTMLElement | null = null;
  const refill = () => copy?.replaceChildren(...field.cloneNode(true).childNodes);
  const words = new MutationObserver(refill);
  const lines = new ResizeObserver(() => {
    if (!written()) { end(); return; }
    if (!copy && drawnOtherwise(field, rest)) {
      copy = copyAt(rest, field);
      refill();
      words.observe(field, { childList: true, characterData: true, subtree: true });
      lines.observe(copy);
      return;
    }
    grow(cell, rest, (copy ?? field).offsetHeight);
  });
  const end = () => {
    lines.disconnect();
    words.disconnect();
    copy?.remove();
    field.removeEventListener("blur", left);
    watched.delete(field);
  };
  const left = () => window.setTimeout(() => { if (!written()) end(); });
  field.addEventListener("blur", left);
  lines.observe(field);
}

/** The same for words drawn on a chosen cell before its field has them (chosenCellComposition.ts). */
export function growForDrawn(cell: HTMLElement, shown: HTMLElement, text: string) {
  const rest = closed.get(cell);
  if (!rest) return;
  const copy = copyAt(rest, shown.querySelector<HTMLElement>(WORDS.replaceAll("[data-cell-editor] ", "")) ?? shown);
  copy.textContent = text;
  grow(cell, rest, copy.offsetHeight);
  copy.remove();
}
