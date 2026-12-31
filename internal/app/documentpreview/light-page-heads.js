// What stands on a Word document's pages besides their text, where they are cut (light-pages.js): which header and
// footer each page has — a section's first page and even pages may have their own —, the page's number in them, and
// which footnotes are named where. docx-preview draws these for the pages it makes itself, and the number the file
// was last saved with; what it needs told is marked in the document it read before it draws it (markModel).
import { directed, layDirections } from "./light-direction.js";
import { standDrawn } from "./light-doc-charts.js";
import { tellFloats } from "./light-doc-floats.js";
import { latinNamer } from "./light-latin.js";
import { lettered, rubies } from "./light-letters.js";
import { linksAsWord } from "./light-links.js";
import { footnotesOf, markNotes, numbersHeld, written } from "./light-notes.js";
import { bordersSaid, wearBorders } from "./light-page-borders.js";
import { linkPictures, picturesLinked } from "./light-picture-links.js";
import { CHANGE, moreThanWords, settled } from "./light-settled.js";
import { markTabs, standTabs } from "./light-tabs.js";
import { endsSaid, markUnseen } from "./light-unseen.js";

// Letters no file has, standing where a page's number, or how many pages there are, is to be.
export const PAGE = "\ue0f0";
export const PAGES = "\ue0f1";

const add = (element, name) => { element.className = [element.className, name].filter(Boolean).join(" "); };

/** The sections' properties of a document, in their order. */
const propsOf = ({ documentPart: { body } }) => [...body.children.map((child) => child.sectionProps), body.props].filter(Boolean);

/** Marks, in a document docx-preview read and is to draw, what its pages are cut by; `tableStyle` its table styles (light-table-look.js), `worn` where its cells' looks are put (light-cell-looks.js). */
export function markModel(model, tableStyle, worn) {
  // A section that names no header or footer of a kind has the one before its own, which docx-preview leaves out.
  propsOf(model).reduce((before, props) => {
    for (const kind of ["headerRefs", "footerRefs"]) {
      const own = props[kind] ?? [];
      props[kind] = [...own, ...(before[kind] ?? []).filter(({ type }) => !own.some((ref) => ref.type === type))];
    }
    return props;
  }, {});
  // A paragraph's style linked to one for letters (Title and Title Char) are each what it says itself: docx-preview
  // draws either with the other's letters over its own, where a program changed the one and left the other.
  for (const style of model.stylesPart?.styles ?? []) style.linked = null;
  // A first page of its own that names none has none, which docx-preview gives the other pages'.
  for (const props of propsOf(model)) {
    for (const kind of props.titlePage ? ["headerRefs", "footerRefs"] : []) if (!props[kind].some(({ type }) => type === "first")) props[kind].push({ type: "first", id: "" });
  }
  const styles = new Map((model.stylesPart?.styles ?? []).map((style) => [style.id, style]));
  const keeps = (id, seen = new Set()) => {
    const style = styles.get(id);
    if (!style || seen.has(id)) return false;
    seen.add(id);
    return style.paragraphProps?.keepNext ?? keeps(style.basedOn, seen);
  };
  const mark = (element) => {
    if (element.type === "paragraph" && (element.keepNext ?? keeps(element.styleName))) add(element, "kept-with-next");
    // Said without a value (<w:tblHeader/>), as Word writes it, docx-preview reads it as null.
    if (element.type === "row" && "isHeader" in element && element.isHeader !== false) add(element, "heading-row");
    if (element.type === "run" && element.children?.some(({ type }) => type === "footnoteReference" || type === "endnoteReference")) {
      // A note's mark stands raised by itself: a run that says so too is drawn, and its note listed, twice.
      delete element.verticalAlign;
      add(element, element.children.some(({ type }) => type === "footnoteReference") ? "footnote-mark" : "endnote-mark");
    }
    element.children?.forEach(mark);
  };
  const around = model.parts.map((part) => part.rootElement).filter((element) => ["header", "footer"].includes(element?.type));
  const notes = [model.footnotesPart, model.endnotesPart].flatMap((part) => part?.notes ?? []);
  for (const element of [model.documentPart.body, ...around, ...notes]) rubies(element);
  linksAsWord(model);
  for (const element of [model.documentPart.body, ...around, ...notes]) markUnseen(element);
  mark(model.documentPart.body);
  markNotes(model);
  markTabs(model, [model.documentPart.body, ...around, ...notes]);
  layDirections(model, tableStyle, worn);
  around.forEach(markNumbers);
}

// markNumbers puts the mark of a number where a field says the page's, in the first of the runs that show it as it was
// when the file was saved, or in one of its own where the file keeps none.
function markNumbers(element) {
  for (const child of element.children ?? []) markNumbers(child);
  if (element.type !== "paragraph") return;
  const runs = [];
  let field = null;
  for (const run of element.children ?? []) {
    let shown = false;
    for (const part of run.type === "run" ? run.children : []) {
      if (part.type === "complexField" && part.charType === "begin") field = { says: "", outer: field, open: false };
      else if (part.type === "instruction" && field && !field.open) field.says += part.text;
      else if (part.type === "complexField" && part.charType === "separate" && field) field.open = true;
      else if (part.type === "complexField" && part.charType === "end" && field) {
        const letter = letterOf(field.says);
        if (letter && !field.told) runs.push({ type: "run", cssStyle: run.cssStyle, styleName: run.styleName, children: [{ type: "text", text: letter }] });
        field = field.outer;
      } else if (part.type === "text" && field?.open && !run.fieldRun && letterOf(field.says)) {
        part.text = field.told ? "" : letterOf(field.says);
        field.told = true;
      }
      shown = true;
    }
    if (shown || run.type !== "run") runs.push(run);
  }
  element.children = runs;
}

const simpleField = /<(\w+):fldSimple((?:\s+[\w:]+=(?:"[^"]*"|'[^']*'))*)\s*(\/?)>/gu;

/**
 * A Word file whose fields are each written the long way, as runs that begin it, say what it is and end it, round the
 * words it last showed: docx-preview leaves out one written the short way (<w:fldSimple>), words and all; whose letters
 * it would leave out are said in ones it keeps (light-letters.js); whose text says which font its Latin letters go on in
 * (light-latin.js), and which way it reads, in words docx-preview keeps (light-direction.js); whose linked pictures are
 * what a link shows (light-picture-links.js); whose paragraphs' ends put in or taken out are said in them (light-unseen.js);
 * whose charts and shapes are clear pictures, `told` of what is to be drawn there (light-doc-charts.js), and of what floats, by its number there (light-doc-floats.js);
 * and, with `way`, whose suggested changes are all accepted or rejected (light-settled.js), `told` where they are more
 * than words, and its styles as they are written. The bytes as they came where nothing is to change.
 */
export async function wholeFields(data, way = null, told = {}) {
  const zip = await globalThis.JSZip.loadAsync(data);
  let found = false;
  const latin = await latinNamer(zip, () => (found = true));
  const asSettled = (xml) => (way ? settled(xml, way) : xml);
  const styles = (await zip.file("word/styles.xml")?.async("string")) ?? "";
  const dressed = directed(asSettled(styles), true);
  told.styles = dressed;
  if (dressed !== styles) {
    found = true;
    zip.file("word/styles.xml", dressed);
  }
  for (const { name } of zip.file(/^word\/(?:document|header\d*|footer\d*|footnotes|endnotes)\.xml$/u)) {
    const written = await zip.file(name).async("string");
    if (!way) told.more ||= moreThanWords(written);
    const whole = asSettled(written);
    if (name === "word/document.xml") told.borders = bordersSaid(whole, whole.includes(":pgBorders") ? await zip.file("word/settings.xml")?.async("string") : "");
    const linked = picturesLinked(whole) ? linkPictures(whole, await zip.file(name.replace(/([^/]+)$/u, "_rels/$1.rels"))?.async("string")) : whole;
    // What else is said of the words is for docx-preview, which a shape's are not drawn by.
    const drawn = tellFloats(await standDrawn(zip, name, linked, told.drawings ??= []), told.floats ??= []);
    const held = lettered(name.endsWith("notes.xml") ? numbersHeld(drawn) : drawn, !way);
    const xml = directed(await latin(way ? held : endsSaid(held)));
    if (xml !== written) {
      found = true;
      zip.file(name, xml);
    }
    if (!xml.includes(":fldSimple")) continue;
    found = true;
    const mark = (w, kind) => `<${w}:r><${w}:fldChar ${w}:fldCharType="${kind}"/></${w}:r>`;
    zip.file(name, xml.replace(simpleField, (_, w, attributes, empty) => {
      const says = /:instr=(?:"([^"]*)"|'([^']*)')/u.exec(attributes);
      const begun = `${mark(w, "begin")}<${w}:r><${w}:instrText xml:space="preserve">${says?.[1] ?? says?.[2] ?? ""}</${w}:instrText></${w}:r>${mark(w, "separate")}`;
      return empty ? begun + mark(w, "end") : begun;
    }).replace(/<\/(\w+):fldSimple>/gu, (_, w) => mark(w, "end")));
  }
  // A shape's words are drawn as they are once settled.
  if (!way) told.more ||= told.drawings?.some(({ written }) => CHANGE.test(written ?? ""));
  return found ? zip.generateAsync({ type: "uint8array", compression: "STORE" }) : data;
}

/** The letter that stands for what a field, by what it says it is, counts; "" for another. */
export function letterOf(says) {
  const name = /^\s*([a-z]+)/iu.exec(says)?.[1].toUpperCase();
  return name === "PAGE" ? PAGE : name === "NUMPAGES" ? PAGES : "";
}

const breaksPage = (run) => run.type === "run" && run.children?.some((child) => child.type === "break" && child.break === "page");

// bare leaves of a document only what makes its pages, so that it draws as many with nothing on them but their headers
// and footers; each section's props are told apart by its left margin, which is its place among them.
function bare(model, choose) {
  const { body } = model.documentPart;
  const props = [];
  body.children = body.children.filter((child) => child.type === "paragraph");
  for (const paragraph of body.children) {
    paragraph.children = paragraph.children?.filter(breaksPage);
    if (paragraph.sectionProps) props.push(paragraph.sectionProps);
  }
  props.push(body.props);
  props.forEach((one, at) => {
    one.titlePage = false;
    one.pageMargins = { ...one.pageMargins, left: `${at}px` };
    for (const kind of ["headerRefs", "footerRefs"]) if (one[kind]) one[kind] = choose(one[kind]);
  });
  if (model.settingsPart?.settings) model.settingsPart.settings.evenAndOddHeaders = false;
  return props;
}

const usualOf = (refs) => refs.filter((ref) => ref.type === "default");
const evenOf = (refs) => refs.filter((ref) => ref.type === "even").map((ref) => ({ ...ref, type: "default" }));

const headOf = (page) => [...page.children].find((child) => child.tagName === "HEADER");
const footOf = (page) => [...page.children].find((child) => child.tagName === "FOOTER");

/**
 * The headers and footers of the pages drawn in root, of the document model says. again reads the document anew, has it
 * changed by the function given, and answers the pages it then draws. `borders` are what its sections have round their
 * pages (light-page-borders.js).
 */
export async function pageHeads(model, root, again, borders = []) {
  const sections = [...root.querySelectorAll("section.docx")];
  const all = propsOf(model);
  const evenly = Boolean(model.settingsPart?.settings?.evenAndOddHeaders);
  const counted = all.some(({ pageNumber }) => pageNumber);
  // A first page's own header, an even page's, or numbers that start again: what the pages made have is asked of the file.
  let props = [];
  let usual = null;
  let even = null;
  if (evenly || counted || all.some(({ titlePage }) => titlePage)) {
    usual = await again((read) => { props = bare(read, usualOf); });
    if (evenly) even = await again((read) => void bare(read, evenOf));
    if (usual.length !== sections.length) usual = even = null;
  }
  const own = sections.map((page) => [headOf(page), footOf(page)]);
  // Which of the file's sections each page drawn is of, by its left margin, and whether it is that one's first.
  const places = sections.map((page, at) => parseInt(usual?.[at].style.paddingLeft ?? "0", 10));
  const starts = places.map((place, at) => place !== places[at - 1]);
  const numbers = places.map((place) => props[place]?.pageNumber);
  const firsts = new Set(sections.filter((page, at) => starts[at] && usual && all[places[at]]?.titlePage));
  for (const page of [...sections, ...(usual ?? []), ...(even ?? [])]) boxNumbers(page);
  const ofPage = (at, number) => {
    const page = (number % 2 === 0 && even ? even : usual)?.[at];
    return page ? [headOf(page), footOf(page)] : own[at];
  };
  const wear = (page, [head, foot]) => {
    headOf(page)?.remove();
    footOf(page)?.remove();
    if (head) page.prepend(head.cloneNode(true));
    if (foot) page.append(foot.cloneNode(true));
  };
  return {
    sections,
    /** How much more than a section's first page the pages after it give to their header and footer, at the pages' size. */
    roomTaken(at) {
      if (!usual) return 0;
      const height = (parts) => {
        const page = sections[at].cloneNode(false);
        page.style.cssText += "; position: absolute; visibility: hidden; min-height: 0;";
        wear(page, parts);
        sections[at].after(page);
        const { offsetHeight } = page;
        page.remove();
        return offsetHeight;
      };
      return Math.max(height(ofPage(at, 1)), height(ofPage(at, 2))) - height(own[at]);
    },
    /** Gives every page its header and footer, and each its number; from(page) is the section it was cut from. */
    dress(pages, from) {
      let number = 0;
      pages.forEach((page) => {
        const at = sections.indexOf(from(page));
        const first = page === sections[at];
        number += 1;
        if (first && starts[at] && numbers[at]?.start != null) number = numbers[at].start;
        // Told by the page too, for the shapes on it (light-doc-charts.js).
        const counted = { page: written(number, numbers[at]?.format), pages: String(pages.length) };
        Object.assign(page.dataset, { countedPage: counted.page, countedPages: counted.pages });
        // An even page is one of an even number, whatever its place among the pages.
        if (!first || (even && !firsts.has(page))) wear(page, ofPage(at, number));
        for (const part of [headOf(page), footOf(page)]) {
          for (const place of part?.querySelectorAll("[data-counts]") ?? []) {
            place.textContent = counted[place.dataset.counts];
          }
        }
      });
      standTabs(pages.flatMap((page) => [headOf(page), footOf(page)].filter(Boolean)));
      wearBorders(pages, borders);
    },
    /** A section's footnotes: each one's mark in the text, and its words under it, in their order. */
    footnotesOf(section) {
      const notes = footnotesOf(section);
      for (const { item } of notes) item.dataset.named = "1"; // by a mark on one of the pages: it stands there
      return notes;
    },
  };
}

// boxNumbers puts each mark of a number in a box of its own, to be written again as the pages change.
function boxNumbers(page) {
  for (const part of [headOf(page), footOf(page)].filter(Boolean)) {
    const walker = document.createTreeWalker(part, NodeFilter.SHOW_TEXT);
    const found = [];
    while (walker.nextNode()) if ([PAGE, PAGES].includes(walker.currentNode.data)) found.push(walker.currentNode);
    for (const text of found) {
      const box = document.createElement("span");
      box.dataset.counts = text.data === PAGE ? "page" : "pages";
      text.replaceWith(box);
    }
  }
}
