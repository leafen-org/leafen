// The lines of a Word file's paragraphs in the light view (light.js), as high as Word lays them and with the words where
// Word stands them in them, so that nothing moves as the file's editor takes the light view's place.
//
// A line is as high as its letters' own font says — how far it reaches over the baseline, the gap it asks for with it,
// and under it —, the farthest of the fonts on it each way, times the paragraph's spacing where that is so many lines:
// what is over one line stands under the words. A line of an exact height, or of one at least, has its words at its foot.
// docx-preview gives a paragraph the spacing times its letters' size, with the words in the middle of it, and the
// paragraph's own font, the page's, stands in each line beside its words', so that every line came out higher than
// either. Here each run of words is given its line's height and the paragraph none of its own, and the words are moved up
// or down in it by what the middle is off (--line-up, light.css).
import { giveUnder, underLast } from "./light-cell-looks.js";
import { raiseOf, spreadRubies, standRubies } from "./light-letters.js";
import { partWide } from "./light-wide.js";

const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
const EAST_ASIAN = /[\u1100-\u11ff\u2e80-\u2fdf\u3000-\u31ff\u3400-\u4dbf\u4e00-\u9fff\ua960-\ua97f\uac00-\ud7ff\uf900-\ufaff\ufe30-\ufe4f\uff00-\uffef]/u; // as light-fonts.js has them
const LATIN = /^[\u0000-\u024F\u2000-\u20CF]*$/u;
// How many letters without an East Asian one among them may fill a line of their own, lower than one with any.
const LONG = 40;
// A picture, or a chart's place, in its paragraph's lines, as docx-preview draws one.
const IN_LINE = "div[style*='inline-block']";
const PER_EM = 1000;
const POINT = 4 / 3;
// What the parts of a file are read for: rules over or under paragraphs, letters set apart — a paragraph's spacing has no
// value of its own —, letters kerned, narrower or wider ones, and those struck through twice or with marks over or under each.
const LEFT_OUT = /<\w+:(?:pBdr\b|kern\s|w\s|dstrike\b|em\s|spacing\s[^>]*:val=)/u;
const MARKS = { dot: "filled dot", comma: "filled sesame", circle: "open circle", underDot: "filled dot" };

const endsPage = ({ type, children = [] } = {}) => {
  const last = type === "paragraph" ? children.filter(({ type, children }) => type !== "run" || children?.length).at(-1) : null;
  const end = last?.type === "run" ? last.children.at(-1) : null;
  return end?.type === "break" && end.break === "page";
};

/**
 * Gives the paragraphs of a document docx-preview read (`model`, of the file `data`), and is to draw, what it leaves out of
 * them that their lines are made of: the room between a paragraph's words and its rule over or under them, spacing that
 * names no kind, which is so many lines, that the first after one that ends its page has no space over it, how far apart
 * letters are set, from which size on they are kerned, how wide they are, and those struck through twice or marked each.
 */
export async function spacedWhole(model, data) {
  const styles = model.stylesPart?.styles ?? [];
  const allOf = (type, element, found = []) => {
    if (element.type === type) found.push(element);
    element.children?.forEach((child) => allOf(type, child, found));
    return found;
  };
  const paragraphsOf = (element) => allOf("paragraph", element);
  const paragraphs = paragraphsOf(model.documentPart.body);
  const around = model.parts.filter(({ rootElement }) => ["header", "footer"].includes(rootElement?.type)).flatMap(({ rootElement }) => paragraphsOf(rootElement));
  model.documentPart.body.children?.forEach((element, at, all) => {
    if (at && element.type === "paragraph" && endsPage(all[at - 1])) element.className = [element.className, "after-page"].filter(Boolean).join(" ");
  });
  const valuesOf = (style) => style.styles.find(({ target }) => target === "p")?.values;
  const spaced = [...styles.map((style) => [style.paragraphProps, valuesOf(style)]), ...[...paragraphs, ...around].map((paragraph) => [paragraph, paragraph.cssStyle])];
  for (const [props, values] of spaced) {
    const { line, lineRule } = props?.lineSpacing ?? {};
    if (!line || lineRule || !values) continue;
    values["line-height"] = (line / 240).toFixed(2);
    delete values["min-height"];
  }
  const zip = await globalThis.JSZip.loadAsync(data);
  const read = async (name) => {
    const written = await zip.file(name)?.async("string");
    return written && LEFT_OUT.test(written) ? new DOMParser().parseFromString(written, "application/xml") : null;
  };
  const [stylesPart, body] = await Promise.all([read("word/styles.xml"), read("word/document.xml")]);
  const own = (element, name) => [...(element?.children ?? [])].find((child) => child.namespaceURI === W && child.localName === name);
  const give = (properties, values) => {
    for (const side of ["top", "bottom"]) {
      const rule = own(own(properties, "pBdr"), side);
      const space = Number(rule?.getAttributeNS(W, "space"));
      if (space > 0 && !["nil", "none"].includes(rule.getAttributeNS(W, "val")) && values) values[`padding-${side}`] = `${space}pt`;
    }
  };
  const lettersOf = (element) => {
    const said = (name) => own(own(element, "rPr"), name)?.getAttributeNS(W, "val");
    const [apart, kerned, wide, marks] = [Number(said("spacing")) / 20, said("kern"), parseInt(said("w"), 10), said("em")];
    const twice = own(own(element, "rPr"), "dstrike");
    return {
      ...(apart ? { "letter-spacing": `${apart}pt` } : {}), ...(kerned ? { "--kern-from": Number(kerned) / 2 || "none" } : {}),
      ...(wide > 0 ? { "--wide": wide } : {}),
      ...(twice && !/^(?:0|false|off)$/u.test(said("dstrike") ?? "") ? { "text-decoration": "line-through double" } : {}),
      ...(marks ? { "text-emphasis": MARKS[marks] ?? "none", "text-emphasis-position": marks === "underDot" ? "under right" : "over right" } : {}),
    };
  };
  const wear = (style, letters) => {
    const values = style?.styles.find(({ target }) => target === "span")?.values;
    if (values) Object.assign(values, letters);
    else if (Object.keys(letters).length) style?.styles.push({ target: "span", values: letters });
  };
  wear(styles.find(({ id }) => id == null), lettersOf(stylesPart?.getElementsByTagNameNS(W, "rPrDefault")[0]));
  for (const style of stylesPart?.getElementsByTagNameNS(W, "style") ?? []) {
    const known = styles.find(({ id }) => id === style.getAttributeNS(W, "styleId"));
    if (!known) continue;
    give(own(style, "pPr"), valuesOf(known));
    wear(known, lettersOf(style));
  }
  // The paragraphs with rules of their own, in their order: told only where the file has as many as were read.
  const ruled = [...(body?.getElementsByTagNameNS(W, "pBdr") ?? [])].map((rules) => rules.parentElement).filter((properties) => properties.parentElement.localName === "p");
  const drawn = paragraphs.filter(({ cssStyle }) => cssStyle && Object.keys(cssStyle).some((name) => name.startsWith("border-")));
  if (ruled.length === drawn.length) ruled.forEach((properties, index) => give(properties, drawn[index].cssStyle));
  // And its runs so.
  const written = [...(body?.getElementsByTagNameNS(W, "r") ?? [])];
  const runs = written.length ? allOf("run", model.documentPart.body) : [];
  if (written.length !== runs.length) return;
  written.forEach((run, index) => {
    const { "--kern-from": from, "--wide": wide, ...letters } = lettersOf(run);
    const line = runs[index].cssStyle?.["text-decoration"];
    if (letters["text-decoration"] && line && line !== "none") letters["text-decoration"] = `${line} line-through`;
    runs[index].cssStyle = Object.assign(runs[index].cssStyle ?? {}, letters);
    // Said by a class, as docx-preview gives an element no property of a page's own (spaceLinesAsWord).
    runs[index].className = [runs[index].className, from !== undefined && `kern-from-${from}`, wide && `wide-${wide}`].filter(Boolean).join(" ") || undefined;
  });
}

/**
 * Whether a document says that its lines are as high as the fonts its runs name, by a document variable of its own, as a
 * new one does: Hangul drawn in another font than its run's leaves its line as high as it was, as the editor has it.
 */
export async function linesFromRunFonts(data) {
  const settings = await (await globalThis.JSZip.loadAsync(data)).file("word/settings.xml")?.async("string");
  return /<\w+:docVar\s(?=[^>]*:name="LeafenLineHeightFromRunFont")(?=[^>]*:val="1")/u.test(settings ?? "");
}

/**
 * Stands the lines of the document drawn in root as Word's. A face still to come counts by what is known of it (`ahead`,
 * light-fonts.js linesAhead), so that the lines stand where they will: measured by what had come, they went apart each
 * time another did. With `fromRunFonts` (linesFromRunFonts) East Asian letters count as their run's Latin ones. Answers
 * what does it again, once other faces draw them.
 */
export function spaceLinesAsWord(root, ahead, fromRunFonts = false) {
  for (const sheet of [...root.querySelectorAll("style")].map((element) => element.sheet).filter(Boolean)) {
    for (const rule of sheet.cssRules) if (rule.style) keepSpacing(rule.style);
  }
  for (const element of root.querySelectorAll("section.docx [style*='line-height']")) keepSpacing(element.style);
  for (const run of root.querySelectorAll("[class*='kern-from-']")) run.style.setProperty("--kern-from", /kern-from-(\S+)/u.exec(run.className)[1]);
  partLatin(root);
  const wide = partWide(root);
  const space = () => (spaceLines(root, ahead, fromRunFonts), wide());
  space();
  return space;
}

/**
 * Has the words of paragraphs that name no style in the letters of the document's own (Normal), as Word has them:
 * docx-preview gives those to such a paragraph itself, and its words go on in what the document's defaults say.
 */
export function wearUsual(root) {
  for (const { sheet } of [...root.querySelectorAll("style")].filter((element) => element.sheet)) {
    const rules = [...sheet.cssRules];
    const defaults = rules.findLastIndex((rule) => rule.selectorText === ".docx span");
    for (const rule of rules) {
      const own = /^\.docx p, (p\.[^\s,]+ span)$/u.exec(rule.selectorText ?? "")?.[1];
      if (!own) continue;
      // Right after the defaults, and no weightier: a style of letters, wherever the file has it, is over it.
      sheet.insertRule(`.docx :where(p) span { ${rule.style.cssText} }`, defaults + 1);
      rule.selectorText = own;
    }
  }
}

// keepSpacing keeps, beside a height docx-preview wrote, the spacing it wrote it for: so many lines, exactly so high or
// at least so high.
function keepSpacing(style) {
  const written = style.lineHeight;
  const many = /^\d*\.?\d+$/u.exec(written)?.[0];
  const [, least, exact, unit] = /^(?:calc\(100% \+ ([\d.]+)(?=p[tx]\))|([\d.]+)(?=p[tx]$))(p[tx])/u.exec(written) ?? [];
  const said = many ? `many ${many}` : unit ? `${least ? "least" : "exact"} ${(least ?? exact) * (unit === "pt" ? POINT : 1)}` : "";
  if (said) style.setProperty("--line", said);
}

const spacingOf = (style) => {
  const [rule, value] = style.getPropertyValue("--line").trim().split(" ");
  return Number(value) > 0 ? { rule, value: Number(value) } : { rule: "many", value: 1 };
};

/**
 * The words of a paragraph, by what they are drawn in: each element with some of its own. Raised and lowered letters, a
 * note's number among them, count as their run's: their line is as high as it would be with them neither raised nor small.
 */
function runsOf(paragraph) {
  const runs = new Map();
  const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const run = node.parentElement.closest("sup, sub")?.parentElement ?? node.parentElement;
    if (!node.data || run === paragraph || run.closest("p") !== paragraph) continue;
    runs.set(run, (runs.get(run) ?? "") + node.data);
  }
  return runs;
}

// partLatin has the stretches of a run without East Asian letters that may have a line of their own — long ones, and a
// paragraph's last words — in a run of their own: a line that holds nothing else is as high as they are, not as those are
// that stand in the others. Not in a span, which takes the letters the document gives every one of them, not its run's.
const latinOnly = `[^${EAST_ASIAN.source.slice(1, -1)}]`;
const PARTS = new RegExp(`${latinOnly}{${LONG},}|(?:(?!${latinOnly}{${LONG},})[^])+`, "gu");
const LAST_WORDS = new RegExp(`(?<=\\s)${latinOnly}*${latinOnly.replace("]", "\\s]")}${latinOnly}*$`, "u");
function partLatin(root) {
  const mixed = [];
  for (const paragraph of root.querySelectorAll("section.docx p")) {
    const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
    let last = null;
    while (walker.nextNode()) {
      const node = walker.currentNode;
      if (!node.data.trim() || node.parentElement === paragraph || node.parentElement.closest("p") !== paragraph) continue;
      if (last && last.data.length > LONG && EAST_ASIAN.test(last.data)) mixed.push([last, false]);
      last = node;
    }
    if (last && EAST_ASIAN.test(last.data)) mixed.push([last, true]);
  }
  for (const [node, ends] of mixed) {
    const parts = node.data.match(PARTS);
    const tail = ends && EAST_ASIAN.test(parts.at(-1)) ? LAST_WORDS.exec(parts.at(-1)) : null;
    if (tail) parts.splice(-1, 1, parts.at(-1).slice(0, tail.index), tail[0]);
    if (parts.length > 1) node.replaceWith(...parts.map((part) => Object.assign(document.createElement("run-part"), { textContent: part })));
  }
}

// spaceLines gives every paragraph its lines' height, all of them measured before any is written.
function spaceLines(root, ahead, fromRunFonts) {
  const measured = measurer(root, ahead, fromRunFonts);
  const paragraphs = [...root.querySelectorAll("section.docx p")].map((paragraph) => {
    const spacing = spacingOf(getComputedStyle(paragraph));
    const runs = [...runsOf(paragraph)];
    // One with no words is as high as a line of its mark, in its style's letters.
    const mark = runs.length ? null : paragraph.appendChild(document.createElement("span"));
    return { paragraph, spacing, mark, runs: (mark ? [[mark, "Hg"]] : runs).map(([run, words]) => ({ run, of: measured.ask(run, words), raise: raiseOf(run) })) };
  });
  // Read while the page is laid out for the letters measured: at another time it is laid out, or styled, once more for it.
  const known = new Map();
  const rooms = measured.measure(() => paragraphs.map(({ paragraph }) => underLast(paragraph, known)));
  const lines = paragraphs.map(({ spacing, runs }) => lineOf(spacing, runs.map(({ of, raise }) => ({ ...measured.answer(of), raise }))));
  paragraphs.forEach(({ paragraph, mark, runs, spacing }, index) => {
    const { all, heights, up, high, under } = lines[index];
    mark?.remove();
    // Not laid out, as in a page out of sight, nothing is measured.
    if (!(high > 0)) return;
    paragraph.style.lineHeight = "0";
    if (rooms[index] !== undefined) giveUnder(paragraph, rooms[index]);
    // A line of pictures alone ends where they do, and its spacing's share of a line of its mark is under them.
    if (mark) {
      paragraph.style.minHeight = `${high.toFixed(3)}px`;
      paragraph.classList.toggle("only-pictures", under > 0 && Boolean(paragraph.querySelector(IN_LINE)));
    } else runs.forEach(({ run, of }, at) => Object.assign(run.style, { lineHeight: `${heights[at].toFixed(3)}px`, fontKerning: of.kerned ? "normal" : "" }));
    if (all.some(({ raise }) => raise !== undefined)) standRubies(all.map((one, at) => ({ ...one, run: runs[at].run, height: heights[at] })), spacing, up);
    paragraph.style.setProperty("--line-up", `${up.toFixed(3)}px`);
    // What a page's last line may have past its foot: the room its spacing leaves under its words.
    paragraph.style.setProperty("--line-under", `${under.toFixed(3)}px`);
  });
  spreadRubies(root);
}

/** What a deck's line of so many is told as here (light-doc-shapes.js), more than its letters' size. */
const DECK_LINE = 1.2;

/**
 * Stands the lines of a shape of a document, drawn in `stage` as a deck's words (light-doc-words.js), as spaceLinesAsWord
 * does those of its pages: a deck's are so many times as high as their letters are large, whatever the font.
 */
export function spaceShapeLines(stage, ahead, fromRunFonts = false) {
  const measured = measurer(stage, ahead, fromRunFonts);
  const paragraphs = [...stage.querySelectorAll("[data-words]")].map((paragraph) => {
    const [, value, points] = /^([\d.]+)(pt)?$/u.exec(paragraph.style.lineHeight) ?? [];
    // A hundredth of a point over says that a line may be higher.
    const least = points && Math.round(value * 100) % 5 === 1;
    const spacing = points ? { rule: least ? "least" : "exact", value: value * POINT } : { rule: "many", value: value / DECK_LINE || 1 };
    const runs = [];
    const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const [run, words] = [walker.currentNode.parentElement, walker.currentNode.data];
      const off = run.closest("[style*='vertical-align']"); // raised or lowered
      if (run !== paragraph && words) runs.push({ run, of: measured.ask(run, words), off: parseFloat(off?.style.verticalAlign) ? off : null });
    }
    return { paragraph, spacing, runs };
  }).filter(({ runs }) => runs.some(({ off }) => !off));
  measured.measure(() => undefined);
  for (const { paragraph, spacing, runs } of paragraphs) {
    const { heights, up } = lineOf(spacing, runs.filter(({ off }) => !off).map(({ of }) => measured.answer(of)));
    paragraph.style.lineHeight = "0";
    let at = 0;
    for (const { run, off } of runs) {
      run.style.lineHeight = off ? "0" : `${heights[at++].toFixed(3)}px`;
      // As far off the line as those of the pages (light.css): a share of their own line, which has no height, is none.
      if (off) off.style.verticalAlign = parseFloat(off.style.verticalAlign) > 0 ? ".508em" : "-.215em";
    }
    for (const part of paragraph.children) {
      if (part.style.position !== "absolute") part.style.position = "relative";
      part.style.top = `${-up.toFixed(3)}px`;
    }
  }
}

/**
 * A line of runs, each with its font's reach and how the browser stands it (measurer): how high each run's line is, how
 * far up from the middle its words go, the whole line's height, and what its last run, which ends the paragraph, leaves
 * under it. Words over others (`raise`) are no line of their own: the ones under them make room for them (standRubies).
 */
function lineOf({ rule, value }, all) {
  const runs = all.filter(({ raise }) => raise === undefined);
  const most = (what) => Math.max(...runs.map(what));
  const [over, under] = [most((run) => run.over), most((run) => run.under)];
  const highest = most((run) => run.over + run.under);
  const natural = over + under;
  const many = rule === "many";
  const high = many ? natural + (value - 1) * highest : rule === "least" ? Math.max(natural, value) : value;
  const heightOf = (run) => (many ? (run.over + run.under) * value : rule === "least" ? Math.max(run.over + run.under, value) : value);
  const heights = all.map((run) => (run.raise === undefined ? heightOf(run) : run.over + run.under));
  // The baseline from the line's top: Word's, and the browser's, which halves what is left of the height round the letters.
  const baseline = many ? over * Math.min(value, 1) : high - under;
  const stands = most((run) => (heightOf(run) + run.above - run.below) / 2);
  const last = runs.at(-1);
  return { all, heights, high, up: stands - baseline, under: many ? Math.max(0, (value - 1) * (last.over + last.under)) : 0 };
}

/**
 * Measures the fonts of runs: `ask` with a run and its words, then `measure` once, which gives back what is read
 * `besides` while the page is laid out for them, then `answer` for each asked. A font is measured once however many runs
 * are in it: how far it reaches over and under the baseline for the letters it draws, in pixels at the run's size — as Word
 * has it, by the editor's faces' own files where they are known (`ahead`) —, and how far the browser has its letters over
 * and under it, which it stands them by.
 */
function measurer(root, ahead, fromRunFonts) {
  const fonts = new Map();
  const sizes = new Map();
  const ask = (run, words) => {
    const style = getComputedStyle(run);
    const { fontFamily, fontWeight, fontStyle, fontSize } = style;
    const plain = [...words].filter((letter) => !EAST_ASIAN.test(letter)).join("");
    const asian = fromRunFonts ? "" : EAST_ASIAN.exec(words)?.[0] ?? "";
    // Letters neither Latin nor East Asian are drawn in faces of their own, by the letters.
    const kind = LATIN.test(plain) ? (plain.trim() ? "Hg" : "") : plain.slice(0, LONG);
    const font = `${fontFamily}|${fontWeight}|${fontStyle}`;
    const [key, sized] = [`${font}|${kind}|${asian ? "E" : ""}`, `${font}|${fontSize}`];
    if (!fonts.has(key)) fonts.set(key, { run, style: { fontFamily, fontWeight, fontStyle }, words: `${kind}${asian}` || "Hg" });
    if (!sizes.has(sized)) sizes.set(sized, { style: { fontFamily, fontWeight, fontStyle, fontSize }, words: "Hg" });
    const size = parseFloat(fontSize);
    return { font: fonts.get(key), sized: sizes.get(sized), size, kerned: size >= parseFloat(style.getPropertyValue("--kern-from")) * POINT };
  };
  const probeOf = (words, style) => {
    const probe = document.createElement("div");
    probe.append(words, Object.assign(document.createElement("i"), { style: "display: inline-block" }));
    Object.assign(probe.style, { position: "absolute", visibility: "hidden", whiteSpace: "nowrap", lineHeight: "normal", ...style });
    return probe;
  };
  const measure = (besides) => {
    const known = [...fonts.values()].map((font) => Object.assign(font, { coming: ahead(font.run, font.words, PER_EM) }));
    for (const font of known) font.probe = probeOf(font.coming ? font.coming.left ?? "" : font.words, { ...font.style, fontSize: `${PER_EM / 10}px` });
    for (const sized of sizes.values()) sized.probe = probeOf(sized.words, sized.style);
    const probes = [...known, ...sizes.values()].map(({ probe }) => probe);
    root.append(...probes);
    // Drawn at another size than its own, as a page zoomed is, what is measured is brought back to it.
    const scale = probes[0] ? probes[0].getBoundingClientRect().height / probes[0].offsetHeight || 1 : 1;
    for (const font of known) {
      const { top, bottom } = font.probe.getBoundingClientRect();
      const baseline = font.probe.lastChild.getBoundingClientRect().bottom;
      const drawn = { over: (baseline - top) / scale / (PER_EM / 10), under: (bottom - baseline) / scale / (PER_EM / 10) };
      const reaches = (font.coming?.reaches ?? []).map(({ over, under }) => ({ over: over / PER_EM, under: under / PER_EM }));
      if (!font.coming || font.coming.left !== null) reaches.push(drawn);
      font.over = Math.max(...reaches.map((reach) => reach.over));
      font.under = Math.max(...reaches.map((reach) => reach.under));
    }
    const range = document.createRange();
    for (const sized of sizes.values()) {
      range.selectNodeContents(sized.probe.firstChild);
      const { top, bottom } = range.getBoundingClientRect();
      const baseline = sized.probe.lastChild.getBoundingClientRect().bottom;
      [sized.above, sized.below] = [(baseline - top) / scale, (bottom - baseline) / scale];
    }
    const read = besides();
    probes.forEach((probe) => probe.remove());
    return read;
  };
  const answer = ({ font, sized, size }) => ({ over: font.over * size, under: font.under * size, above: sized.above, below: sized.below });
  return { ask, measure, answer };
}
