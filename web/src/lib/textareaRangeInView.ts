/**
 * Chooses a range of a text area's words and brings it to the middle of its
 * view, where the focus that comes back to it alone would leave the view as
 * it was (a text area keeps its scroll when it takes the focus). Where the
 * range starts is measured on a copy of the text area's text as it wraps —
 * its width, padding and font —, so a long line that wraps counts as the rows
 * it takes.
 */
export function chooseTextareaRange(area: HTMLTextAreaElement, start: number, end: number) {
  const style = getComputedStyle(area);
  const copy = document.createElement("div");
  Object.assign(copy.style, {
    position: "absolute", visibility: "hidden", insetBlockStart: "0", insetInlineStart: "-10000px",
    boxSizing: "border-box", inlineSize: `${area.clientWidth}px`, border: "0",
    paddingBlock: style.paddingBlock, paddingInline: style.paddingInline,
    // Each part of the font: the computed shorthand reads empty.
    fontFamily: style.fontFamily, fontSize: style.fontSize, fontWeight: style.fontWeight, fontStyle: style.fontStyle,
    lineHeight: style.lineHeight, letterSpacing: style.letterSpacing, wordSpacing: style.wordSpacing, tabSize: style.tabSize,
    whiteSpace: "pre-wrap", overflowWrap: "break-word",
  });
  // The range's own row is counted in: the copy ends on it.
  copy.textContent = `${area.value.slice(0, start)}\u200b`;
  document.body.append(copy);
  const rowEnd = copy.scrollHeight;
  copy.remove();
  const row = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.4;
  area.setSelectionRange(start, end);
  area.focus();
  area.scrollTop = Math.max(0, rowEnd - (parseFloat(style.paddingBlockEnd) || 0) - row / 2 - area.clientHeight / 2);
}
