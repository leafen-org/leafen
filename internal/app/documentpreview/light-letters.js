// What a Word file's text holds besides plain words, for the light view (light.js), which docx-preview passes over with
// the words in it: words with others over them (ruby), a hyphen that keeps the words it joins on one line and one shown
// only where a line breaks, the letters of a symbol font, what stands in a frame of its own — a content control round a
// table's rows or in its cells, or in a link, a tag, the other way round (bdo, dir) —, words moved, a field written as
// one run with the words it shows, and the picture of another program's file. So before docx-preview reads the file each
// is said in what it keeps (lettered), and words over others are put together again in the document it read (rubies) and
// stood over them (standRubies).

const W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
// Letters no file has, each a run of its own: words with others over them begin, their own words, those over them.
const RUBY = "\ue0f2";
const OWN = "\ue0f3";
const OVER = "\ue0f4";
const SOFT = "\u00ad";

// The Symbol font's letters by its own places, and those of Wingdings files use most: no browser's face has them there.
const SYMBOL = {
  32: " !∀#∃%&∋()∗+,−./0123456789:;<=>?≅ΑΒΧΔΕΦΓΗΙϑΚΛΜΝΟΠΘΡΣΤΥςΩΞΨΖ[∴]⊥_‾αβχδεφγηιϕκλμνοπθρστυϖωξψζ{|}∼",
  160: "€ϒ′≤⁄∞ƒ♣♦♥♠↔←↑→↓°±″≥×∝∂•÷≠≡≈…⏐⎯↵ℵℑℜ℘⊗⊕∅∩∪⊃⊇⊄⊂⊆∈∉∠∇®©™∏√⋅¬∧∨⇔⇐⇑⇒⇓◊〈®©™∑⎛⎜⎝⎡⎢⎣⎧⎨⎩⎪",
  241: "〉∫⌠⎮⌡⎞⎟⎠⎤⎥⎦⎫⎬⎭",
};
const WINGDINGS = { 0x4a: "☺", 0x4c: "☹", 0x6c: "●", 0x6e: "■", 0x6f: "□", 0x71: "❑", 0x76: "❖", 0x9f: "•", 0xa7: "▪", 0xa8: "◻", 0xd8: "➢", 0xdf: "←", 0xe0: "→", 0xe1: "↑", 0xe2: "↓", 0xe8: "➔", 0xfb: "✗", 0xfc: "✓", 0xfd: "☒", 0xfe: "☑" };

/** The letter a symbol font has at a place of its own (0–255), "" where none is known. */
export function symbolLetter(font, place) {
  const name = font.trim().toLowerCase();
  if (name === "wingdings") return WINGDINGS[place] ?? "";
  if (name !== "symbol") return "";
  const from = [241, 160, 32].find((first) => place >= first);
  return from === undefined ? "" : [...SYMBOL[from]][place - from] ?? "";
}

const symbol = (tag, w) => {
  const [font, place] = ["font", "char"].map((name) => new RegExp(`:${name}="([^"]*)"`, "u").exec(tag)?.[1] ?? "");
  const letter = symbolLetter(font, parseInt(place, 16) & 0xff);
  return letter ? `<${w}:t>${letter.replace("&", "&amp;").replace("<", "&lt;")}</${w}:t>` : tag;
};

// What the words in a frame are kept without: the frame, and what is said of it.
const FRAMES = /<(\w+):(sdtPr|sdtEndPr|smartTagPr|customXmlPr)\b(?:[^>]*\/>|[^>]*>[^]*?<\/\1:\2>)|<\/?\w+:(?:sdt|sdtContent|smartTag|customXml)(?:\s[^>]*)?>/gu;
const LINK = /(<(\w+):hyperlink\b[^>]*[^/]>)([^]*?)(<\/\2:hyperlink>)/gu;
const HOLDS = /:(?:noBreakHyphen|softHyphen|cr|ptab|object|sym|sdt|smartTag|customXml|dir|bdo|moveFrom|moveTo|ruby|fldChar|hyperlink)\b/u;
const TURNS = { ltr: ["\u202a", "\u202d"], rtl: ["\u202b", "\u202e"] };

/** A part of a Word file, its XML as written, with what docx-preview passes over said in what it keeps; `changes`, whose words moved are drawn as put in and taken out. */
export function lettered(given, changes) {
  if (!HOLDS.test(given)) return given;
  let xml = given;
  const say = (has, what, as) => {
    if (xml.includes(has)) xml = xml.replace(what, as);
  };
  say(":noBreakHyphen", /<(\w+):noBreakHyphen\s*\/>/gu, "<$1:t>\u2011</$1:t>");
  say(":softHyphen", /<(\w+):softHyphen\s*\/>/gu, `<$1:t>${SOFT}</$1:t>`);
  say(":cr", /<(\w+):cr\s*\/>/gu, "<$1:br/>");
  say(":ptab", /<(\w+):ptab\b[^>]*\/>/gu, "<$1:tab/>");
  // Another program's file set in the text, by the picture it keeps of it.
  say(":object", /<(\/?)(\w+):object(?:\s[^>]*)?>/gu, "<$1$2:pict>");
  say(":sym", /<(\w+):sym\s[^>]*\/>/gu, symbol);
  if (/:(?:sdt|smartTag|customXml)\b/u.test(xml)) xml = xml.replace(FRAMES, "");
  // The other way round: by the letters that say so.
  for (const [at, name] of ["dir", "bdo"].entries()) {
    say(`:${name}`, new RegExp(`<(\\w+):${name}\\b([^>]*)>|</(\\w+):${name}>`, "gu"), (_, w, said, ends) => {
      const letter = ends ? "\u202c" : TURNS[/:val="rtl"/u.test(said) ? "rtl" : "ltr"][at];
      return said?.endsWith("/") ? "" : `<${w ?? ends}:r><${w ?? ends}:t>${letter}</${w ?? ends}:t></${w ?? ends}:r>`;
    });
  }
  if (changes) {
    say(":moveFrom", /(<\/?\w+:)moveFrom(?=[\s>])/gu, "$1del");
    say(":moveTo", /(<\/?\w+:)moveTo(?=[\s>])/gu, "$1ins");
    // A change in a link: the link in the change, on each side of it.
    if (/:(?:ins|del)\b/u.test(xml)) say(":hyperlink", LINK, (link, begins, w, inside, ends) => (!/<\w+:(?:ins|del)\b/u.test(inside) ? link
      : `${begins}${inside.replace(/<\w+:(?:ins|del)\s[^>]*[^/]>/gu, `${ends}$&${begins}`).replace(/<\/\w+:(?:ins|del)>/gu, `${ends}$&${begins}`)}${ends}`));
  }
  const ruby = xml.includes(":ruby");
  const together = /:fldChar\b[^>]*\/>\s*<\w+:|:fldChar>\s*<\w+:|:instrText>\s*<\w+:/u.test(xml);
  return ruby || together ? apart(xml, ruby, together) : xml;
}

const own = (element, name) => [...(element?.children ?? [])].find((child) => child.namespaceURI === W && child.localName === name);
const said = (element, name) => own(element, name)?.getAttributeNS(W, "val") ?? "";
const FIELD = new Set(["fldChar", "instrText"]);

/** Has each run that holds words with others over them, or a field's marks and its words, be several, each with the run's own look. */
function apart(xml, ruby, together) {
  const doc = new DOMParser().parseFromString(xml, "application/xml");
  if (doc.querySelector("parsererror")) return xml;
  const make = (from, name) => doc.createElementNS(W, `${from.prefix ? `${from.prefix}:` : ""}${name}`);
  const like = (run, ...children) => {
    const made = make(run, "r");
    const look = own(run, "rPr");
    made.append(...(look ? [look.cloneNode(true)] : []), ...children);
    return made;
  };
  // With no look: the words' own runs have it.
  const mark = (run, letters) => {
    const [made, text] = [make(run, "r"), make(run, "t")];
    text.textContent = letters;
    made.append(text);
    return made;
  };
  // A ruby's words are runs themselves: those inside come first, whole when the one round them is taken apart.
  for (const run of [...doc.getElementsByTagNameNS(W, "r")].reverse()) {
    const children = [...run.children].filter((child) => child.localName !== "rPr");
    const kindOf = (child) => (ruby && child.localName === "ruby" ? "ruby" : together && FIELD.has(child.localName) ? "field" : "words");
    const kinds = new Set(children.map(kindOf));
    if (!kinds.has("ruby") && kinds.size < 2) continue;
    const parts = [];
    let words = null;
    for (const child of children) {
      const kind = kindOf(child);
      if (kind !== "ruby") {
        if (words?.kind !== kind) parts.push((words = Object.assign(like(run), { kind })));
        words.append(child);
        continue;
      }
      words = null;
      const props = own(child, "rubyPr");
      const [under, over] = ["rubyBase", "rt"].map((name) => [...(own(child, name)?.children ?? [])].filter((one) => one.localName === "r"));
      if (!under.length) continue;
      // Each has what the run round them says of its look and it doesn't itself, and those over the others their own size.
      const size = make(run, "sz");
      size.setAttributeNS(W, `${run.prefix ? `${run.prefix}:` : ""}val`, said(props, "hps"));
      for (const one of [...under, ...over]) {
        let look = own(one, "rPr");
        if (!look) one.prepend((look = make(one, "rPr")));
        const given = [...(own(run, "rPr")?.children ?? [])].map((each) => each.cloneNode(true));
        if (over.includes(one) && said(props, "hps")) given.unshift(size.cloneNode(true));
        for (const each of given) if (!own(look, each.localName)) look.append(each);
      }
      parts.push(mark(run, [RUBY, under.length, over.length, said(props, "rubyAlign"), Number(said(props, "hpsRaise")) / 2].join("|")),
        mark(run, OWN), ...under, mark(run, OVER), ...over);
    }
    run.replaceWith(...parts);
  }
  return new XMLSerializer().serializeToString(doc);
}

const isSoft = ({ type, children }) => type === "smartTag" && !children.length;
const letterOf = (run) => (run.type === "run" ? run.children?.find(({ type }) => type === "text")?.text ?? "" : "");

/**
 * Puts words and those over them (lettered) together in what docx-preview read, as many runs as the file then has, in its
 * order; and an optional hyphen in a place of its own (light.css), which is none of the words found or copied.
 */
export function rubies(element) {
  element.children = element.children?.map((child) => (child.type === "text" && child.text === SOFT ? { type: "smartTag", children: [] } : child));
  const children = element.children ?? [];
  children.forEach(rubies);
  // One in a run by itself goes with the words before it: moved up or down in its line alone (light-lines.js), a browser
  // left it out where the line ended.
  children.forEach((run, at) => {
    const before = children[at - 1];
    if (run.type !== "run" || !run.children?.length || !run.children.every(isSoft) || before?.type !== "run" || !before.children?.length || before.fieldRun) return;
    before.children.push(...run.children.splice(0));
  });
  if (!children.some((child) => letterOf(child).startsWith(RUBY))) return;
  element.children = [];
  for (let at = 0; at < children.length; at += 1) {
    const child = children[at];
    if (!letterOf(child).startsWith(RUBY)) {
      element.children.push(child);
      continue;
    }
    const [, under, over, side, raise] = letterOf(child).split("|");
    const [first, second] = [at + 2, at + 3 + Number(under)];
    const box = (run, name, inside) => Object.assign(run, { className: [run.className, name].filter(Boolean).join(" "), children: inside });
    element.children.push(box(child, `ruby ruby-${side || "center"} ruby-raise-${raise || 0}`, [
      box(children[at + 1], "ruby-own", children.slice(first, first + Number(under))),
      box(children[second - 1], "ruby-over", children.slice(second, second + Number(over))),
    ]));
    at = second + Number(over) - 1;
  }
}

const POINT = 4 / 3;

/** How far over the baseline of the words under them words over others stand, in pixels, as the file has it; undefined for any other run. */
export function raiseOf(run) {
  const box = run.closest(".ruby-over")?.parentElement;
  return box ? Number(/ruby-raise-([\d.]+)/u.exec(box.className)?.[1]) * POINT || 0 : undefined;
}

/**
 * Stands the words over others in a paragraph's lines as far over them as they are raised, and has their line as high as
 * Word has it: as if they and the ones under them were one run, but where a line is of an exact height. Each run is given
 * with its font's reach, its line's height and how the browser stands it, the paragraph's spacing and how far its words go
 * up from where the browser has them (light-lines.js lineOf).
 */
export function standRubies(runs, { rule, value }, up) {
  const boxes = new Map();
  for (const one of runs) {
    const box = one.run.closest(".ruby");
    if (box) boxes.set(box, [...(boxes.get(box) ?? []), one]);
  }
  const most = (all, what) => Math.max(...all.map(what));
  const topOf = ({ height, above, below }) => (height + above - below) / 2;
  const footOf = ({ height, above, below }) => (height - above + below) / 2;
  for (const [box, all] of boxes) {
    const [own, others] = [false, true].map((raised) => all.filter(({ raise }) => (raise !== undefined) === raised));
    if (!own.length || !others.length) continue;
    const raise = others[0].raise || most(own, ({ over }) => over) + most(others, ({ under }) => under);
    box.lastElementChild.style.marginBlockEnd = `${(raise - most(own, topOf) - most(others, footOf)).toFixed(3)}px`;
    const over = Math.max(raise + most(others, (one) => one.over), most(own, (one) => one.over));
    const under = most(own, (one) => one.under);
    const high = rule === "many" ? (over + under) * value : rule === "least" ? Math.max(over + under, value) : value;
    // From the browser's baseline to the line's top, and to its foot.
    const top = up + (rule === "many" ? over * Math.min(value, 1) : high - under);
    box.style.marginBlock = `${(top - raise - most(others, topOf)).toFixed(3)}px ${(high - top - most(own, footOf)).toFixed(3)}px`;
  }
}

/**
 * Stands words over others and those under them on one middle, the wider as wide as they are, and spreads the ones over
 * them where the file says so: to both ends, or with half as much room there as between two letters.
 */
export function spreadRubies(root) {
  const boxes = [...root.querySelectorAll(".ruby")].map((box) => ({ box, own: box.firstElementChild, over: box.lastElementChild }));
  const space = ({ own, over }, wide, between, before) => {
    own.style.width = wide;
    for (const run of over.children) run.style.letterSpacing = between;
    [over.style.marginInlineStart, over.style.marginInlineEnd] = [before, between && `calc(${before || "0px"} - ${between})`];
  };
  for (const one of boxes) space(one, "", "", "");
  // As wide as their words are, whatever size the page is drawn at.
  const widths = boxes.map(({ box }) => {
    const scale = box.getBoundingClientRect().width / box.offsetWidth || 1;
    return [...box.children].map((words) => [...words.children].reduce((all, run) => all + run.getBoundingClientRect().width, 0) / scale);
  });
  boxes.forEach((one, at) => {
    const [wide, over] = widths[at];
    if (over > wide) return space(one, `${over.toFixed(3)}px`, "", "");
    const letters = [...one.over.textContent].length;
    const ends = one.box.classList.contains("ruby-distributeLetter");
    if (over === wide || (ends && letters < 2) || !(ends || one.box.classList.contains("ruby-distributeSpace"))) return;
    const between = (wide - over) / (ends ? letters - 1 : letters);
    space(one, "", `${between.toFixed(3)}px`, ends ? "" : `${(between / 2).toFixed(3)}px`);
  });
}
