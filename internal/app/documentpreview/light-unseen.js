// What a Word file has put in or taken out and docx-preview draws nothing of — the end of a page, of a column, of a line
// or of a paragraph, a field that shows no words —, for the light view (light.js). A page's end leaves the change it is
// in as the document is parted there (light-breaks.js), and one of a paragraph is written among what the paragraph looks
// like: it was seen nowhere that something was suggested. So each such change begins with a run of nothing, named for
// those who tell the changes of the document drawn: it stands where the change does.

const CHANGES = new Set(["inserted", "deleted"]);
// What draws nothing of its own among what a run holds.
const NOTHING = /^(?:break|complexField|instruction|simpleField|bookmark|comment)/u;
const NAME = "unseen-change";
const PARAGRAPH = "paragraph"; // the end of one, said as a break of a kind no file has

const TAGS = /<(\w+):p(?:\s[^>]*)?>|<\/(\w+):p>|<(\w+):pPr(?:\s[^>]*[^/])?>[^]*?<\/\3:pPr>/gu;
const ENDED = /<\w+:rPr(?:\s[^>]*)?>(?:(?!<\/\w+:rPr>)[^])*?<(\w+):(ins|del)(\s[^>]*?)\/>/u;

/** A part of a Word file, its XML with the end of each paragraph put in or taken out said last in the paragraph, too. */
export function endsSaid(xml) {
  if (!ENDED.test(xml)) return xml;
  const open = [];
  return xml.replace(TAGS, (tag, begins, ends) => {
    if (begins) {
      if (!tag.endsWith("/>")) open.push("");
      return tag;
    }
    if (ends) return `${open.pop() ?? ""}${tag}`;
    const [, w, kind, by] = ENDED.exec(tag) ?? [];
    if (w && open.length) open[open.length - 1] = `<${w}:${kind}${by}><${w}:r><${w}:br ${w}:type="${PARAGRAPH}"/></${w}:r></${w}:${kind}>`;
    return tag;
  });
}

/** What something holds at its ends, a page's end as another program last had it left out. */
const heldIn = (element) => (element.children ? element.children.flatMap(heldIn) : element.break === "lastRenderedPageBreak" ? [] : [element]);
const draws = ({ type, text }) => (type === "text" ? Boolean(text) : !NOTHING.test(type));
const told = ({ type, charType }) => type === "break" || type === "simpleField" || (type === "complexField" && charType === "begin");
const partsPages = ({ type, break: of }) => type === "break" && (of === "page" || of === "column");

/** Has the changes in what docx-preview read, and is to draw, that draw nothing where they begin begin with that run. */
export function markUnseen(element) {
  if (CHANGES.has(element.type) && element.children) {
    const held = heldIn(element);
    const words = held.findIndex(draws);
    const mark = { type: "run", className: NAME, children: [] };
    if (held.length && held.every((one) => one.break === PARAGRAPH)) element.children = [mark];
    // One that goes on with words on the next page is there where its page ends, too.
    else if (words < 0 ? held.some(told) : held.slice(0, words).some(partsPages)) element.children.unshift(mark);
    return;
  }
  element.children?.forEach(markUnseen);
}
