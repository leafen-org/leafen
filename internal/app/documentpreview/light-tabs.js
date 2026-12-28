// The tabs of a Word file in the light view (light.js): each as wide as the place it goes to is away, as Word and the
// file's editor have it, with the dots or the line that lead there. docx-preview draws every tab as wide as a letter, so
// that a header's middle and right parts, a contents' page numbers and a form's columns all came right after the words
// before them. Where a paragraph's tabs stop is said in its class, from its own words and its styles' (markTabs); what is
// in it is measured as it is drawn, and drawn again as its letters' own faces come (standTabs).

const NAME = "tabs-at:";
const TAB = "\u2003"; // as docx-preview draws one
const POINT = 4 / 3;
const USUAL = 36; // half an inch, in points
const LEADERS = { dot: ".", hyphen: "-", underscore: "_", heavy: "_", middleDot: "\u00b7" };
const NEAR = 0.05;
// A line is this much short of its full width, that a sum of rounded widths doesn't send its end to the next one.
const SPARE = 0.1;
const ROUNDS_MOST = 40;

const points = (length) => parseFloat(length) || 0;
const holdsTab = (element) => element.type === "tab" || Boolean(element.children?.some(holdsTab));

/** Names, in a document docx-preview read and is to draw, where the tabs of each paragraph that has some stop. */
export function markTabs(model, elements) {
  const styles = new Map((model.stylesPart?.styles ?? []).map((style) => [style.id, style]));
  const usual = [...styles.values()].find((style) => style.isDefault && style.target === "p")?.id;
  const each = points(model.settingsPart?.settings?.defaultTabStop) || USUAL;
  // What a style says is over what the one it is based on does; one said to be cleared is none.
  const stopsOf = (id, tried = new Set()) => {
    const style = styles.get(id);
    if (!style || tried.has(id)) return new Map();
    tried.add(id);
    return over(stopsOf(style.basedOn, tried), style.paragraphProps?.tabs);
  };
  const known = new Map();
  const mark = (element) => {
    if (element.type === "paragraph" && holdsTab(element)) {
      const style = element.styleName ?? usual;
      if (!known.has(style)) known.set(style, stopsOf(style));
      const stops = [...over(known.get(style), element.tabs)].sort(([one], [other]) => one - other);
      const name = NAME + [each, ...stops.map(([at, { kind, leader }]) => `${at}/${kind}/${leader}`)].join(",");
      element.className = [element.className, name].filter(Boolean).join(" ");
    }
    element.children?.forEach(mark);
  };
  elements.forEach(mark);
}

function over(before, tabs) {
  const stops = new Map(before);
  for (const { position, leader, style } of tabs ?? []) {
    const at = points(position);
    if (style === "clear") stops.delete(at);
    else if (style !== "bar") stops.set(at, { kind: style || "left", leader: LEADERS[leader] ? leader : "" });
  }
  return stops;
}

const isTab = (node) => node.data === TAB && node.parentElement.tagName === "SPAN" && !node.nextSibling && !node.previousSibling && /^(?:SPAN|SUP|SUB|RUN-PART)$/u.test(node.parentElement.parentElement.tagName);

/** Has each tab in the holders given go to where it stops: `holders` as pages, or their headers and footers. */
export function standTabs(holders) {
  // Told by a class, as docx-preview gives an element nothing else of a page's own, but no look of the paragraph's.
  for (const holder of holders) for (const paragraph of holder.querySelectorAll(`p[class*="${NAME}"]`)) {
    const name = [...paragraph.classList].find((one) => one.startsWith(NAME));
    paragraph.classList.remove(name);
    paragraph.dataset.tabs = name.slice(NAME.length);
  }
  const lines = holders.flatMap((holder) => [...holder.querySelectorAll("p[data-tabs]")]).map(tabsOf).filter(({ tabs }) => tabs.length);
  if (!lines.length) return;
  const letters = measurer();
  const all = lines.flatMap(({ tabs }) => tabs);
  for (const tab of all) tab.own = letters(tab.span, TAB);
  const read = lines.map(roomOf);
  // Each as good as none, then the first of every paragraph, the second of every: what stands before one is where it is by then.
  for (const { span, own } of all) {
    Object.assign(span.style, { letterSpacing: `${-own}px`, marginInlineEnd: "" });
    span.classList.remove("next-line");
  }
  lines.forEach(({ paragraph }, at) => read[at].justified && (paragraph.style.textAlign = "start"));
  for (let turn = 0; turn < ROUNDS_MOST; turn += 1) {
    const now = lines.flatMap((line, at) => (line.tabs[turn] && read[at].wide > 0 ? [{ line, room: read[at], tab: line.tabs[turn] }] : []));
    if (!now.length) break;
    const found = now.map(({ line, room, tab }) => placeOf(line, room, tab, letters));
    now.forEach(({ tab: { span, own } }, at) => {
      const { wide, kept, lead, from, next } = found[at];
      // Beside letters written joined a browser spaces none, a tab among them: such a one is as wide as it was, and has the rest after it.
      if (kept > NEAR) Object.assign(span.style, { letterSpacing: "", marginInlineEnd: `${(wide - own).toFixed(2)}px` });
      else span.style.letterSpacing = `${(wide - own).toFixed(2)}px`;
      span.classList.add("word-tab");
      if (next) span.classList.add("next-line");
      if (lead) span.dataset.lead = lead;
      else delete span.dataset.lead;
      span.style.setProperty("--lead-from", `${from.toFixed(2)}px`);
    });
  }
  // Words in the middle of their line, or at its end, stand by what is in it: tabs there are left as wide as a letter.
  lines.forEach(({ paragraph, aligned, tabs }, at) => {
    if (read[at].justified) paragraph.style.textAlign = aligned;
    if (!(read[at].wide > 0)) for (const { span } of tabs) span.style.letterSpacing = "";
  });
}

/** A paragraph's tabs in their order, each with the words after it till the next, or a line's end, and where they stop. */
function tabsOf(paragraph) {
  const [each, ...said] = paragraph.dataset.tabs.split(",");
  const stops = said.map((stop) => stop.split("/")).map(([at, kind, leader]) => ({ at: Number(at) * POINT, kind, leader }));
  const tabs = [];
  const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let open = null;
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.nodeType === Node.ELEMENT_NODE) {
      if (node.tagName === "BR") open = null;
      else if (open && /^(?:IMG|SVG|CANVAS)$/iu.test(node.tagName)) open.push(node);
    } else if (isTab(node)) tabs.push({ span: node.parentElement, after: (open = []) });
    else if (node.data) open?.push(node);
  }
  return { paragraph, tabs, each: Number(each) * POINT, stops, aligned: paragraph.style.textAlign };
}

/** Where a paragraph's tabs are counted from — the start of what holds it, whatever it is set in by —, and how far they may go. */
function roomOf({ paragraph }) {
  const holder = paragraph.parentElement;
  const [box, own, style] = [holder.getBoundingClientRect(), getComputedStyle(holder), getComputedStyle(paragraph)];
  const scale = paragraph.offsetWidth ? paragraph.getBoundingClientRect().width / paragraph.offsetWidth : 1;
  const px = (value) => parseFloat(value) || 0;
  const back = style.direction === "rtl";
  const [left, right] = [box.left / scale + px(own.borderLeftWidth) + px(own.paddingLeft), box.right / scale - px(own.borderRightWidth) - px(own.paddingRight)];
  const [before, after] = back ? [style.marginRight, style.marginLeft] : [style.marginLeft, style.marginRight];
  const align = style.textAlign;
  return {
    back, scale, from: back ? right : left,
    wide: align === "center" || align === (back ? "left" : "right") || align === "end" ? 0 : right - left - px(after),
    setIn: px(before), hangs: px(style.textIndent) < 0, justified: align === "justify",
  };
}

const widthOf = (range, node, scale) => {
  if (node.nodeType === Node.TEXT_NODE) range.selectNodeContents(node);
  else range.selectNode(node);
  return [...range.getClientRects()].reduce((sum, { width }) => sum + width, 0) / scale;
};

/** How wide a tab is to be, and what leads over it: so many letters, from its first place in their own steps on. */
function placeOf({ each, stops }, { back, scale, from, wide, setIn, hangs }, { span, after }, letters) {
  const box = span.getBoundingClientRect();
  const start = back ? from - box.right / scale : box.left / scale - from;
  const kept = box.width / scale;
  const stopAfter = (place) => {
    const stop = stops.find(({ at }) => at > place + NEAR);
    // Where the words are set in from a line that starts before is a place of its own.
    if (hangs && place < setIn - NEAR && !(stop?.at <= setIn)) return { at: setIn, kind: "left", leader: "" };
    return stop ?? { at: (Math.floor((place + NEAR) / each) + 1) * each, kind: "left", usual: true };
  };
  const stop = stopAfter(start);
  // One with nowhere left to go on its line goes to the first place of the next.
  if (stop.usual && stop.at > wide + NEAR && start > setIn + NEAR) return { wide: Math.min(stopAfter(setIn).at, wide - SPARE) - setIn, kept, from: 0, next: true };
  let end = Math.min(stop.at, wide - SPARE);
  if (stop.kind !== "left" && stop.kind !== "start" && stop.kind !== "num") {
    const range = document.createRange();
    let words = after.reduce((sum, node) => sum + widthOf(range, node, scale), 0);
    if (stop.kind === "center") {
      // As far as its words still end on the line.
      end = Math.min(stop.at - words / 2, wide - SPARE - words);
      words = 0;
    } else if (stop.kind === "decimal") words = beforePoint(range, after, scale) ?? words;
    end -= words;
  }
  const room = Math.max(0, end - start);
  const letter = LEADERS[stop.leader];
  if (!letter || !room) return { wide: room, kept, from: 0 };
  const step = letters(span, letter);
  const first = Math.ceil((start - NEAR) / step);
  const many = Math.floor((start + room + NEAR) / step) - first;
  return { wide: room, kept, lead: many > 0 ? letter.repeat(many) : "", from: first * step - start };
}

/** How wide the words after a tab are before the point of the number in them; null where they have none. */
function beforePoint(range, after, scale) {
  let words = 0;
  for (const node of after) {
    const at = node.nodeType === Node.TEXT_NODE ? /(?<=\d)\.(?=\d)|(?<=\d)\D*$/u.exec(node.data)?.index : undefined;
    if (at === undefined) {
      words += widthOf(range, node, scale);
      continue;
    }
    range.setStart(node, 0);
    range.setEnd(node, at);
    return words + [...range.getClientRects()].reduce((sum, { width }) => sum + width, 0) / scale;
  }
  return null;
}

/** Answers how wide a letter is in an element's own letters, each kind of them measured once. */
function measurer() {
  const context = document.createElement("canvas").getContext("2d");
  const known = new Map();
  return (element, letter) => {
    const { fontStyle, fontWeight, fontSize, fontFamily } = getComputedStyle(element);
    const font = `${fontStyle} ${fontWeight} ${fontSize} ${fontFamily}`;
    const key = letter + font;
    if (!known.has(key)) {
      context.font = font;
      known.set(key, context.measureText(letter).width || parseFloat(fontSize) / 4);
    }
    return known.get(key);
  };
}
