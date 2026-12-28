// Letters a Word file says are narrower or wider than their font's (w:w, 80%), in the light view (light.js): as much of
// the line as Word gives them, and drawn so narrow or wide. No style of a page's own says that of letters in a line. So
// each piece of such words that a line may break after is a box of its own, drawn that much narrower and taking that much
// less room; letters all but as wide as their own (NEAR), and those of a document with very many (MOST), stand that much
// closer together instead, as they are.
const NAME = "wide-";
const PIECE = "wide-letters";
const NEAR = 0.1;
const MOST = 20_000;
// A letter a line may break after, with what may not start the next one; or a word; or what is between them.
const EACH = "\\p{Script=Hangul}\\p{Script=Han}\\p{Script=Hiragana}\\p{Script=Katakana}";
const PIECES = new RegExp(`[(\\[{“‘「『《〈]*(?:[${EACH}]|[^\\s${EACH}]+)[)\\]}.,!?:;%”’」』》〉、。…·]*|\\s+`, "gu");

/** Whether what is drawn in root has letters that are to be. */
const has = (root) => Boolean(root.querySelector(`[class*="${NAME}"]`)) || [...root.querySelectorAll("style")].some(({ textContent }) => textContent.includes("--wide:"));

/** Parts the words of a document drawn in root whose letters are narrower or wider than their own, and answers what gives them their room, once faces draw them. */
export function partWide(root) {
  if (!has(root)) return () => undefined;
  for (const run of root.querySelectorAll(`[class*="${NAME}"]`)) {
    const said = new RegExp(`(?:^|\\s)${NAME}(\\d+)`, "u").exec(run.className)?.[1];
    if (said) run.style.setProperty("--wide", said);
  }
  const found = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode;
    if (!node.data.trim() || !node.parentElement.closest("section.docx p")) continue;
    const wide = Number(getComputedStyle(node.parentElement).getPropertyValue("--wide")) / 100;
    if (wide > 0 && wide !== 1) found.push({ node, wide });
  }
  const many = found.reduce((sum, { node }) => sum + node.length, 0) > MOST;
  const boxes = [];
  for (const { node, wide } of found) {
    const closer = many || Math.abs(wide - 1) <= NEAR + 0.001;
    const parts = (closer ? [node.data] : node.data.match(PIECES)).map((words) => {
      const box = Object.assign(document.createElement("run-part"), { textContent: words });
      const kind = closer ? "closer" : words.trim() ? "drawn" : "between";
      if (kind === "drawn") {
        box.className = PIECE;
        box.style.setProperty("--drawn", String(wide));
      }
      boxes.push({ box, words, wide, kind });
      return box;
    });
    node.replaceWith(...parts);
  }
  return () => stand(boxes);
}

function stand(boxes) {
  const context = document.createElement("canvas").getContext("2d");
  const widths = new Map();
  const styles = new Map();
  const widthOf = ({ box, words }) => {
    const run = box.parentElement;
    if (!styles.has(run)) {
      const { fontStyle, fontWeight, fontSize, fontFamily, letterSpacing } = getComputedStyle(run);
      styles.set(run, { font: `${fontStyle} ${fontWeight} ${fontSize} ${fontFamily}`, apart: parseFloat(letterSpacing) || 0 });
    }
    const { font } = styles.get(run);
    const key = font + words;
    if (!widths.has(key)) {
      context.font = font;
      widths.set(key, context.measureText(words).width);
    }
    return widths.get(key);
  };
  const less = boxes.map((one) => widthOf(one) * (one.wide - 1));
  boxes.forEach(({ box, words, kind }, at) => {
    if (kind === "drawn") box.style.marginInlineEnd = `${less[at].toFixed(3)}px`;
    else if (kind === "between") box.style.wordSpacing = `${(less[at] / words.length).toFixed(3)}px`;
    else box.style.letterSpacing = `${(styles.get(box.parentElement).apart + less[at] / words.length).toFixed(3)}px`;
  });
}
