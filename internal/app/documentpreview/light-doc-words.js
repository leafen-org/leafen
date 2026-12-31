// The words of a Word document's shape (light-doc-shapes.js) as a deck says words. They are the document's own
// paragraphs: what of their looks isn't said in them is in its styles, and what stands before one in a list is in its
// lists, so a deck, which has neither, is told each run's and each paragraph's in full. What a deck has no word for, a
// table round paragraphs, a picture among them or a page's number, is told apart (light-doc-boxes.js).
import { pictureLetter, tellTable } from "./light-doc-boxes.js";
import { symbolLetter } from "./light-letters.js";
import { letterOf } from "./light-page-heads.js";
import { attributeOf, childOf, childrenOf } from "./light-sheet-parts.js";

const SCHEMAS = "http://schemas.openxmlformats.org/";
const [MAIN, DECK] = [`${SCHEMAS}drawingml/2006/main`, `${SCHEMAS}presentationml/2006/main`];
/** A twentieth of a point, which a document counts in, in a deck's units. */
const TWIP = 635;

/**
 * What a height a line has at least is told as more than one it has exactly, in hundredths of a point: a deck knows only
 * the latter, and a document says no height so fine (spaceShapeLines, light-lines.js).
 */
const LEAST = 1;

/** An element of a deck (a: or p:, by its name), with the attributes and the children that are something. */
export function made(doc, name, attributes = {}, ...children) {
  const element = doc.createElementNS(name.startsWith("p:") ? DECK : MAIN, name);
  for (const [key, value] of Object.entries(attributes)) if (value !== undefined && value !== null) element.setAttribute(key, String(value));
  element.append(...children.filter(Boolean));
  return element;
}

/** What an element says in an attribute of the document's (w:val), or its child of a name. */
const value = (element, name = "val") => attributeOf(element, name) ?? element?.getAttribute(name) ?? undefined;
const said = (element, name, key) => value(childOf(element, name), key);
/** Whether what is on or off is on; undefined where it isn't said. */
const on = (element, name) => {
  const one = childOf(element, name);
  return one ? !["0", "false", "off", "none"].includes(value(one) ?? "1") : undefined;
};
/** What the first of all that says something says. */
const nearest = (all, ask) => {
  for (const one of all) {
    const found = ask(one);
    if (found !== undefined && found !== null) return found;
  }
  return undefined;
};

/** What the root of word/styles.xml says of how a paragraph looks (`ofWords`: of its lines, and of a run's letters), and a table (`ofTable`): all that says it, the nearest first. */
export function wordStyles(root) {
  const defaults = childOf(root, "docDefaults");
  const [letters, lines] = [childOf(defaults, "rPrDefault", "rPr"), childOf(defaults, "pPrDefault", "pPr")];
  const all = childrenOf(root, "style");
  const named = new Map(all.map((style) => [value(style, "styleId"), style]));
  const usual = value(all.find((style) => value(style, "type") === "paragraph" && ["1", "true"].includes(value(style, "default"))), "styleId");
  const chain = (id) => {
    const found = [];
    for (let style = named.get(id); style && !found.includes(style); style = named.get(said(style, "basedOn"))) found.push(style);
    return found;
  };
  const ofTable = (table) => chain(said(childOf(table, "tblPr"), "tblStyle")).map((style) => childOf(style, "tblPr"));
  const ofWords = (paragraph) => {
    const own = childOf(paragraph, "pPr");
    const name = said(own, "pStyle") ?? usual;
    const styles = chain(name);
    return {
      name,
      lines: [own, ...styles.map((style) => childOf(style, "pPr")), lines].filter(Boolean),
      letters: (run) => {
        const mine = childOf(run, "rPr");
        return [mine, ...[...chain(said(mine, "rStyle")), ...styles].map((style) => childOf(style, "rPr")), letters].filter(Boolean);
      },
    };
  };
  return { ofTable, ofWords };
}

/** Given the root of word/numbering.xml, answers what stands before a paragraph in a list, as a deck says it, and how far in the list's level has it; null for one in none. */
export function wordLists(root) {
  const kinds = { decimal: "arabic", lowerLetter: "alphaLc", upperLetter: "alphaUc", lowerRoman: "romanLc", upperRoman: "romanUc" };
  const nums = new Map(childrenOf(root, "num").map((num) => [value(num, "numId"), said(num, "abstractNumId")]));
  const levels = new Map(childrenOf(root, "abstractNum").map((one) => [value(one, "abstractNumId"), childrenOf(one, "lvl")]));
  return (doc, lines) => {
    const [id, at] = ["numId", "ilvl"].map((name) => nearest(lines, (one) => value(childOf(one, "numPr", name))));
    const level = levels.get(nums.get(id))?.find((one) => value(one, "ilvl") === (at ?? "0"));
    if (!level) return null;
    const [kind, words, inward] = [said(level, "numFmt"), said(level, "lvlText") ?? "", childOf(level, "pPr", "ind")];
    if (kind === "bullet") {
      const letter = [...words][0] ?? "•";
      const own = /[\uf020-\uf0ff]/u.test(letter);
      return { inward, element: made(doc, "a:buChar", { char: own ? symbolLetter(value(childOf(level, "rPr", "rFonts"), "ascii") ?? "", letter.charCodeAt(0) & 0xff) || "•" : letter }) };
    }
    if (!kinds[kind]) return null;
    const ends = words.startsWith("(") ? "ParenBoth" : words.endsWith(")") ? "ParenR" : words.endsWith(".") || kind !== "decimal" ? "Period" : "Plain";
    return { inward, element: made(doc, "a:buAutoNum", { type: `${kinds[kind]}${ends}` }) };
  };
}

const THEMED = { minorHAnsi: "+mn-lt", minorAscii: "+mn-lt", majorHAnsi: "+mj-lt", majorAscii: "+mj-lt", minorEastAsia: "+mn-ea", majorEastAsia: "+mj-ea", minorBidi: "+mn-cs", majorBidi: "+mj-cs" };
const COLOR = /^[\da-f]{6}$/iu;
const MARKED = {
  yellow: "FFFF00", green: "00FF00", cyan: "00FFFF", magenta: "FF00FF", blue: "0000FF", red: "FF0000", darkBlue: "000080", darkCyan: "008080", darkGreen: "008000",
  darkMagenta: "800080", darkRed: "800000", darkYellow: "808000", darkGray: "808080", lightGray: "C0C0C0", black: "000000", white: "FFFFFF",
};

/** The color behind letters, or a paragraph (`all` that says it); undefined for none. */
const groundSaid = (all) => [nearest(all, (one) => said(one, "shd", "fill"))].find((fill) => COLOR.test(fill ?? ""));

/** Where a paragraph's tabs go to (`all` that says it), as a deck says it: each where the nearest that names it has it, or has none. */
function tabsSaid(doc, all) {
  const kinds = { left: "l", start: "l", num: "l", center: "ctr", right: "r", end: "r", decimal: "dec" };
  const stops = new Map([...all].reverse().flatMap((one) => childrenOf(childOf(one, "tabs"), "tab")).map((tab) => [value(tab, "pos"), kinds[value(tab)]]));
  const tabs = [...stops].filter(([, kind]) => kind).map(([at, kind]) => made(doc, "a:tab", { pos: Number(at) * TWIP, algn: kind }));
  return tabs.length > 0 && made(doc, "a:tabLst", {}, ...tabs);
}

/** How letters look (`all` that says it), as a deck says it in a run's a:rPr, or a paragraph's end's. */
function lettersSaid(doc, name, all) {
  const face = (...keys) => nearest(all, (one) => {
    const fonts = childOf(one, "rFonts");
    return keys.map((key) => THEMED[value(fonts, `${key}Theme`) ?? value(fonts, "cstheme")] ?? value(fonts, key)).find(Boolean);
  });
  const says = (key) => nearest(all, (one) => said(one, key));
  const is = (key) => nearest(all, (one) => on(one, key));
  const [color, line, mark, apart] = ["color", "u", "highlight", "spacing"].map(says);
  const typeface = (tag, called) => called && made(doc, tag, { typeface: called });
  const written = color === "auto" ? made(doc, "a:schemeClr", { val: "tx1" }) : COLOR.test(color ?? "") && made(doc, "a:srgbClr", { val: color });
  const ground = MARKED[mark] ?? groundSaid(all);
  return made(doc, name, {
    // Half points, 10 of them where none is said.
    sz: Math.round((Number(says("sz")) || 20) * 50), b: is("b") ? 1 : 0, i: is("i") ? 1 : 0,
    u: line && line !== "none" ? (line === "double" ? "dbl" : "sng") : null,
    strike: is("dstrike") ? "dblStrike" : is("strike") ? "sngStrike" : null,
    cap: is("caps") ? "all" : is("smallCaps") ? "small" : null,
    baseline: { superscript: 30000, subscript: -25000 }[says("vertAlign")], spc: Number(apart) ? Number(apart) * 5 : null,
  }, written && made(doc, "a:solidFill", {}, written), ground && made(doc, "a:highlight", {}, made(doc, "a:srgbClr", { val: ground })),
  typeface("a:latin", face("ascii", "hAnsi")), typeface("a:ea", face("eastAsia")), typeface("a:cs", face("cs")));
}

/** How a paragraph's lines stand (`all` that says it), as a deck says it: `list` is what it has before it, `near` whether the one before and the one after are of its style, `tab` how far apart its tabs go where it doesn't say. */
function linesSaid(doc, all, list, near, tab) {
  const right = nearest(all, (one) => on(one, "bidi"));
  const spacing = (key) => nearest(all, (one) => said(one, "spacing", key));
  // What a list says of how far in it is comes after the paragraph's own, and before its styles.
  const ins = [all[0], list && { children: [list.inward].filter(Boolean) }, ...all.slice(1)].filter(Boolean);
  const inward = (...keys) => Number(nearest(ins, (one) => keys.map((key) => said(one, "ind", key)).find((found) => found !== undefined)) ?? 0);
  const [start, end] = right ? ["r", "l"] : ["l", "r"];
  const points = (twips, more = 0) => made(doc, "a:spcPts", { val: Math.round(Number(twips) * 5) + more });
  const together = nearest(all, (one) => on(one, "contextualSpacing"));
  const room = (tag, twips, joined) => made(doc, tag, {}, points(together && joined ? 0 : twips ?? 0));
  const [line, rule, hangs] = [Number(spacing("line")), spacing("lineRule"), inward("hanging")];
  return made(doc, "a:pPr", {
    algn: { center: "ctr", both: "just", distribute: "dist", right: end, end, left: start, start }[nearest(all, (one) => said(one, "jc"))], rtl: right ? 1 : null,
    defTabSz: tab * TWIP, marL: inward("left", "start") * TWIP, marR: inward("right", "end") * TWIP, indent: (hangs ? -hangs : inward("firstLine")) * TWIP,
  }, line > 0 && made(doc, "a:lnSpc", {}, rule === "exact" ? points(line) : rule === "atLeast" ? points(line, LEAST) : made(doc, "a:spcPct", { val: Math.round((line / 240) * 100_000) })),
  room("a:spcBef", spacing("before"), near[0]), room("a:spcAft", spacing("after"), near[1]), list?.element ?? made(doc, "a:buNone"), tabsSaid(doc, all));
}

/** The paragraphs under an element, in their order, and in those a table's cells', the table told of; one in a cell isn't. */
function paragraphsIn(element, { styles, held }, found = [], inCell = false) {
  for (const child of element.children) {
    if (child.localName === "p") held.paragraphs = found.push(child) && held.paragraphs + 1;
    else if (child.localName === "tbl" && !inCell) tellTable(child, held, styles.ofTable(child), (cell) => paragraphsIn(cell, { styles, held }, found, true));
    else paragraphsIn(child, { styles, held }, found, inCell);
  }
  return found;
}

const LETTERS = { tab: "\t", noBreakHyphen: "\u2011", softHyphen: "\u00ad", br: "\n", cr: "\n" };

/** A paragraph's runs that are read, each with its words, "\n" where a line of them ends; `held` is told of the pictures and the numbers of pages among them. */
function runsOf(paragraph, held) {
  const runs = [];
  // The fields begun and not ended, the innermost last: what each says it is, whether what it shows has begun, and, of
  // one that counts pages, whether the letter that stands for that is told.
  const fields = [];
  const counted = (field) => {
    if (!field || field.told || !letterOf(field.says) || fields.some((one) => one !== field && !one.shows)) return "";
    field.told = held.numbers = true;
    return letterOf(field.says);
  };
  const walk = (element) => {
    for (const child of element.children) {
      if (["del", "moveFrom", "pPr"].includes(child.localName)) continue;
      const number = child.localName === "fldSimple" && counted({ says: value(child, "instr") });
      if (number) {
        runs.push({ run: childOf(child, "r"), words: number });
        continue;
      }
      if (child.localName !== "r") {
        walk(child);
        continue;
      }
      let words = "";
      for (const part of child.children) {
        const kind = part.localName === "fldChar" ? value(part, "fldCharType") : "";
        if (kind === "begin") fields.push({ says: "", shows: false });
        else if (kind === "separate" && fields.length) fields.at(-1).shows = true;
        else if (kind === "end") words += counted(fields.pop());
        else if (part.localName === "instrText" && fields.length) fields.at(-1).says += part.textContent;
        else if (fields.some(({ shows }) => !shows)) continue;
        else if (fields.some(({ says }) => letterOf(says))) words += counted(fields.find(({ says }) => letterOf(says)));
        else if (part.localName === "t") words += part.textContent;
        else if (part.localName === "sym") words += symbolLetter(value(part, "font") ?? "", parseInt(value(part, "char"), 16) & 0xff);
        else if (part.localName === "drawing") words += pictureLetter(part, held);
        else words += LETTERS[part.localName] ?? "";
      }
      if (words && !on(childOf(child, "rPr"), "vanish")) runs.push({ run: child, words });
    }
  };
  walk(paragraph);
  return runs;
}

/** A document's paragraphs (those in `content`) as a deck's; `styles` and `lists` are as wordStyles and wordLists answer them, `tab` how far apart its tabs go, and `held` is told what a deck has none of (light-doc-boxes.js). */
export function wordsSaid(doc, content, { styles, lists, tab, held }) {
  const before = held.paragraphs;
  const all = paragraphsIn(content, { styles, held }).map((paragraph) => ({ paragraph, ...styles.ofWords(paragraph) }));
  return all.map(({ paragraph, name, lines, letters }, at) => {
    const runs = runsOf(paragraph, held).flatMap(({ run, words }) => words.split(/(\n)/u).filter(Boolean).map((part) => {
      const looks = lettersSaid(doc, "a:rPr", letters(run));
      return part === "\n" ? made(doc, "a:br", {}, looks) : made(doc, "a:r", {}, looks, Object.assign(made(doc, "a:t"), { textContent: part }));
    }));
    const near = [at > 0 && all[at - 1].name === name, all[at + 1]?.name === name];
    const ground = groundSaid(lines);
    if (ground) held.grounds.set(before + at, `#${ground}`);
    return made(doc, "a:p", {}, linesSaid(doc, lines, lists(doc, lines), near, tab), ...runs, lettersSaid(doc, "a:endParaRPr", letters(childOf(paragraph, "pPr"))));
  });
}
