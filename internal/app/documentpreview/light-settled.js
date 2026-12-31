// A Word document's suggested changes (its tracked changes) settled one way in the file's own words, before it is drawn:
// as if all of them were accepted, or all rejected — the words put in and taken out, a table's rows and cells, paragraphs broken and
// joined, what text, paragraphs, tables and sections are formatted in, a section's page among it. docx-preview draws only
// the words of a change: a row taken out was left empty, and a page turned on its side by a suggestion was drawn so where
// the document is read without its suggestions.
const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
const changed = /<\w+:(?:ins|del|moveFrom|moveTo|cellIns|cellDel|\w+Change)\b/u;

const put = new Set(["ins", "moveTo"]);
const taken = new Set(["del", "moveFrom"]);
/** What is kept of a formatting that a change replaces: its own marks, and what a change doesn't tell of. */
const stays = { pPrChange: ["rPr", "sectPr"], sectPrChange: ["headerReference", "footerReference"], rPrChange: ["ins", "del", "moveFrom", "moveTo"], trPrChange: ["ins", "del"] };

const child = (at, name) => [...(at?.children ?? [])].find((one) => one.namespaceURI === W && one.localName === name);
const unwrap = (at) => at.replaceWith(...at.childNodes);
/** The paragraph right after one, past what holds a place between them. */
const next = (paragraph) => {
  let at = paragraph.nextElementSibling;
  while (at && at.namespaceURI === W && /^(?:bookmark|comment|perm|move|proof)/u.test(at.localName)) at = at.nextElementSibling;
  return at?.localName === "p" && at.namespaceURI === W ? at : null;
};

/** Joins the paragraph after `paragraph` to it, as where the mark between them goes: one left empty goes whole. */
function join(paragraph) {
  const after = next(paragraph);
  const empty = [...paragraph.children].every((one) => one.localName === "pPr");
  if (!after) {
    // One with none after it goes too, but for the last one of a cell or a page, and one that keeps two tables apart.
    const [before, behind] = [paragraph.previousElementSibling, paragraph.nextElementSibling];
    const others = [...paragraph.parentElement.children].some((one) => one !== paragraph && one.localName === "p");
    if (empty && others && !(before?.localName === "tbl" && behind?.localName === "tbl")) paragraph.remove();
    return;
  }
  if (empty) return paragraph.remove();
  // The last of the two marks is the joined paragraph's, and the section that ends with it.
  const section = child(child(after, "pPr"), "sectPr");
  if (section) {
    let props = child(paragraph, "pPr");
    if (!props) paragraph.prepend((props = paragraph.ownerDocument.createElementNS(W, `${paragraph.prefix ? `${paragraph.prefix}:` : ""}pPr`)));
    child(props, "sectPr")?.remove();
    props.append(section);
  }
  paragraph.append(...[...after.childNodes].filter((one) => one.localName !== "pPr"));
  after.remove();
}

/** A part of a Word file, its XML as written, with its suggested changes "accepted" or "rejected"; as it came where it has none. */
export function settled(xml, way) {
  if (!changed.test(xml)) return xml;
  const doc = new DOMParser().parseFromString(xml, "application/xml");
  if (doc.querySelector("parsererror")) return xml;
  const [goes, comes] = way === "rejected" ? [put, taken] : [taken, put];
  const all = [...doc.getElementsByTagNameNS(W, "*")];
  // How things were formatted, or are now.
  for (const at of all) {
    if (!at.localName.endsWith("Change") || !at.parentElement) continue;
    const props = at.parentElement;
    const before = way === "rejected" ? at.firstElementChild : null;
    if (before) {
      const kept = stays[at.localName] ?? [];
      for (const one of [...props.children]) if (one !== at && !kept.includes(one.localName)) one.remove();
      props.append(...[...before.children].filter((one) => !(kept.includes(one.localName) && child(props, one.localName))));
    }
    at.remove();
  }
  // The rows put in or taken out, and a table left with none.
  for (const row of all.filter(({ localName }) => localName === "tr")) {
    const props = child(row, "trPr");
    if (!props || ![...goes].some((name) => child(props, name))) continue;
    const table = row.parentElement;
    row.remove();
    if (table?.localName === "tbl" && !table.getElementsByTagNameNS(W, "tr").length) table.remove();
  }
  // Single cells so, those after one in its row coming nearer, and a row or a table left with none.
  for (const cell of all.filter(({ localName }) => localName === "tc")) {
    if (!child(child(cell, "tcPr"), way === "rejected" ? "cellIns" : "cellDel")) continue;
    const [row, table] = [cell.parentElement, cell.parentElement?.parentElement];
    cell.remove();
    if (row?.localName !== "tr" || child(row, "tc")) continue;
    row.remove();
    if (table?.localName === "tbl" && !child(table, "tr")) table.remove();
  }
  // The words put in or taken out; the paragraphs whose marks go, last to first, so that each has the next one whole.
  const joined = [];
  for (const at of all) {
    if (!(put.has(at.localName) || taken.has(at.localName)) || !at.parentElement) continue;
    const of = at.parentElement.localName;
    if (of === "rPr" && at.parentElement.parentElement?.localName === "pPr") {
      if (goes.has(at.localName)) joined.push(at.parentElement.parentElement.parentElement);
      at.remove();
    } else if (/Pr$/u.test(of)) at.remove();
    else if (goes.has(at.localName)) at.remove();
    else unwrap(at);
  }
  for (const paragraph of new Set(joined.reverse())) if (paragraph?.isConnected) join(paragraph);
  let out = new XMLSerializer().serializeToString(doc);
  // Words that were taken out are words again.
  if (comes === taken) out = out.replace(/(<\/?\w+:)del(Text|InstrText)\b/gu, (_, open, name) => `${open}${name === "Text" ? "t" : "instrText"}`);
  return out;
}

export const CHANGE = /<\w+:(?:ins|del|moveFrom|moveTo)\b[^>]*[^/]>/u;
const PLACED = /<\w+:tab\s*\/>|<\w+:br\b[^>]*:type="page"/u;
/** Whether a paragraph with words put in or taken out has a tab, as wide as they leave it, or ends a page. */
const placedByWords = (xml) => PLACED.test(xml) && xml.split(/<\/\w+:p>/u).some((paragraph) => PLACED.test(paragraph) && CHANGE.test(paragraph));

/** Whether a part's changes are more than words put in and taken out, which a page shows or hides as they are drawn. */
export const moreThanWords = (xml) => placedByWords(xml) || /<\w+:(?:trPr|rPr)\b[^>]*>(?:(?!<\/\w+:(?:trPr|rPr)>)[^])*?<\w+:(?:ins|del|moveFrom|moveTo)\b/u.test(xml) || /<\w+:(?:cellIns|cellDel|\w+Change)\b/u.test(xml);
