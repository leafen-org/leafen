// The notes of a Word file in the light view (light.js), as Word and the file's editor have them: its footnotes at the
// foot of their pages, its endnotes after its text, under a short line, at the margin, each after its number, small and
// raised as in the text, counted on through the file. docx-preview makes numbered lists of them, set in, with a list's
// own numbers, begins to count anew with each section, and leaves out the line and the number the file has in each.

const RULE = "note-rule";
// A letter no file has, standing where a note has its own number.
const NUMBER = "\ue0f5";

/** The part of a file its notes are in, with a letter where each has its number, which docx-preview leaves out. */
export const numbersHeld = (xml) => xml.replace(/<(\w+):(?:footnote|endnote)Ref\s*\/>/gu, `<$1:t>${NUMBER}</$1:t>`);

/** The places of the numbers in what is drawn in `root`. */
function numbersIn(root) {
  const found = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) if (walker.currentNode.data === NUMBER) found.push(walker.currentNode);
  return found;
}

/** Has the file's own line over its notes drawn with them, by docx-preview, from the document it read (`model`). */
export function markNotes(model) {
  for (const { notes = [] } of [model.footnotesPart, model.endnotesPart].filter(Boolean)) {
    const over = notes.find(({ noteType }) => noteType === "separator")?.children?.find(({ type }) => type === "paragraph");
    if (!over) continue;
    over.className = [over.className, RULE].filter(Boolean).join(" ");
    // docx-preview draws a note that is named and nothing else of the part: in each, and kept in the first of a list (standNotes).
    for (const note of notes) if (!note.noteType || note.noteType === "normal") note.children = [over, ...(note.children ?? [])];
  }
}

const itemsOf = (list) => [...(list?.children ?? [])].filter((child) => child.tagName === "LI");
const listsOf = (section) => [...section.children].filter((child) => child.tagName === "OL");
const paired = (marks, list) => {
  const items = itemsOf(list);
  return marks.length && items.length === marks.length ? marks.map((mark, at) => ({ mark, item: items[at] })) : [];
};

/** A page's footnotes: the mark of each in the text, and its words under it, in their order; none where they don't pair. */
export const footnotesOf = (section) => paired([...section.querySelectorAll(":scope > article .footnote-mark")], listsOf(section)[0]);

/** Stands the notes of the pages drawn in root, of the document `model` says, as Word does. */
export function standNotes(root, model) {
  const { footnoteProps, endnoteProps } = model.settingsPart?.settings ?? {};
  const sections = [...root.querySelectorAll("section.docx")];
  const footnotes = sections.map(footnotesOf);
  const ends = paired([...root.querySelectorAll("section.docx > article .endnote-mark")], sections.length ? listsOf(sections.at(-1)).at(-1) : null);
  const rules = new Map();
  for (const rule of root.querySelectorAll(`section.docx > ol > li > .${RULE}`)) {
    const list = rule.closest("ol");
    if (!rules.has(list)) rules.set(list, rule);
    rule.remove();
  }
  let number = 0;
  const stand = (notes, format, ...names) => {
    if (!notes.length) return;
    const list = notes[0].item.parentElement;
    list.classList.add("notes", ...names);
    const rule = rules.get(list) ?? document.createElement("div");
    rule.classList.add(RULE);
    list.prepend(rule);
    for (const { mark, item } of notes) {
      const said = written(number += 1, format);
      for (const raised of mark.querySelectorAll("sup")) raised.textContent = said;
      for (const place of numbersIn(item)) {
        if (place.parentElement.tagName === "SUP") place.data = said;
        else place.replaceWith(Object.assign(document.createElement("sup"), { textContent: said }));
      }
    }
  };
  for (const notes of footnotes) stand(notes, footnoteProps?.nummeringFormat);
  number = 0;
  stand(ends, endnoteProps?.nummeringFormat ?? "lowerRoman", "ends");
  // One no mark is known to name is numbered by its list.
  for (const list of root.querySelectorAll("section.docx > ol:not(.notes)")) for (const place of numbersIn(list)) place.remove();
}

/** The line over a list of notes, for the rest of them on another page. */
export const ruleOf = (list) => list.querySelector(`:scope > .${RULE}`)?.cloneNode(true) ?? null;

/** A number in the letters it is counted in: a page's, or a note's. */
export function written(number, format) {
  if (/^(lower|upper)Roman$/u.test(format) && number > 0) {
    const signs = [[1000, "m"], [900, "cm"], [500, "d"], [400, "cd"], [100, "c"], [90, "xc"], [50, "l"], [40, "xl"], [10, "x"], [9, "ix"], [5, "v"], [4, "iv"], [1, "i"]];
    let left = number;
    let roman = "";
    for (const [worth, sign] of signs) for (; left >= worth; left -= worth) roman += sign;
    return format === "upperRoman" ? roman.toUpperCase() : roman;
  }
  if (/^(lower|upper)Letter$/u.test(format) && number > 0) {
    const letters = String.fromCharCode(97 + ((number - 1) % 26)).repeat(Math.ceil(number / 26));
    return format === "upperLetter" ? letters.toUpperCase() : letters;
  }
  return format === "numberInDash" ? `- ${number} -` : String(number);
}
