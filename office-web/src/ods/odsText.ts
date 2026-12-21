// Words as an OpenDocument file writes them: escaped for XML, without the
// characters XML can't carry, and a cell's lines each a paragraph, its runs
// of spaces and its tabs written as the format keeps them.

/** Text escaped to stand in an element or an attribute. */
export const escaped = (text: string): string =>
  text.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/gu, "").replace(/[&<>"']/gu, (mark) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&apos;" })[mark] ?? mark);

/** Words within a paragraph: spaces past the first one, and tabs, as their own elements. */
export const spaced = (text: string): string =>
  escaped(text.replace(/\r/gu, "")).replace(/\t/gu, "<text:tab/>").replace(/ {2,}/gu, (spaces) => ` <text:s text:c="${spaces.length - 1}"/>`)
    .replace(/^ /u, "<text:s/>").replace(/ $/u, "<text:s/>");

/** One run of words and the text style it is written in, if any. */
export type Piece = { text: string; style?: string };

/** A cell's words as paragraphs, a line each, its runs in their styles; `link` wraps each line's words in it. */
export function paragraphsOf(pieces: Piece[], link?: string): string {
  const lines: Piece[][] = [[]];
  for (const piece of pieces) {
    piece.text.split("\n").forEach((part, at) => {
      if (at > 0) lines.push([]);
      if (part) lines[lines.length - 1].push({ text: part, style: piece.style });
    });
  }
  return lines.map((line) => {
    const inside = line.map((piece) => (piece.style ? `<text:span text:style-name="${piece.style}">${spaced(piece.text)}</text:span>` : spaced(piece.text))).join("");
    return `<text:p>${link ? `<text:a xlink:href="${escaped(link)}" xlink:type="simple">${inside}</text:a>` : inside}</text:p>`;
  }).join("");
}
