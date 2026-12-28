// A Word document's pages in the light view (light.js). docx-preview starts a page only where the file says one starts
// — a page break, a section —, so a file without any was one page however long. Here each page it drew is cut where it
// is full, as Word lays one out: a paragraph between two of its lines, two at least on each side; a table between its
// rows, or in one where each of its cells can be; a heading kept with what follows it; the header and the footer again
// on each page, and a footnote on the page that names it. Columns set beside one another are left as they were drawn.
//
// What was cut can be put together again (join): the pages are cut anew once the document's own faces have come, and
// a page that counts the document's paragraphs reads them whole (whole). A part that goes on from the page before is
// marked data-continued: a paragraph's, a table's, a word's put in or taken out.

import { lineBelow } from "./light-cell-looks.js";
import { ruleOf } from "./light-notes.js";

const EDGE = 0.5;
const LINES_KEPT = 2;
const LINE_MOST = 40; // a table's line, 12pt at most, double
const PAGES_MOST = 5000;

const rectOf = (element) => element.getBoundingClientRect();
// The room a paragraph's last line leaves under its words by its spacing (light-lines.js), which a page's last line may
// have past the page's foot, as Word lets it; and where a block ends without it.
const leadingOf = (block) => (block.tagName === "P" ? parseFloat(block.style.getPropertyValue("--line-under")) || 0 : 0);
const endOf = (block, box) => box.bottom - leadingOf(block);
// Over a page's notes neither goes past: a paragraph ends there with all of its last line, and the space under it.
const endOverNotes = (block, box) => box.bottom + (block.tagName === "P" ? parseFloat(getComputedStyle(block).marginBottom) || 0 : 0);
const isText = (node) => node?.nodeType === Node.TEXT_NODE;

/**
 * Cuts the pages drawn in root, each with the header, footer and number heads gives it (light-page-heads.js), and
 * answers what cuts them anew. fit draws the pages at the frame's width again, which a cut, measured at their own size,
 * undoes.
 */
export function cutPages(root, heads, fit) {
  let undo = [];
  const join = () => {
    for (const back of undo.reverse()) back();
    undo = [];
  };
  const cut = () => {
    const plans = heads.sections.map((section, at) => planOf(section, at, heads));
    const cutFrom = new Map();
    const pages = heads.sections.flatMap((section, at) => [section, ...apply(section, plans[at], undo).map((page) => (cutFrom.set(page, section), page))]);
    heads.dress(pages, (page) => cutFrom.get(page) ?? page);
  };
  // At the pages' own size, whatever they are shown at, and the view left where it was.
  const flat = (run) => {
    const scrolled = [];
    for (let at = root; at; at = at.parentElement) if (at.scrollTop) scrolled.push([at, at.scrollTop]);
    for (const box of root.querySelectorAll(".fit")) box.replaceWith(...box.childNodes);
    for (const page of root.querySelectorAll("section.docx")) page.style.transform = page.style.zoom = "";
    const done = run();
    fit();
    for (const [at, top] of scrolled) at.scrollTop = top;
    return done;
  };
  flat(cut);
  return {
    /** Cut anew, what else was measured measured again first (measure). */
    again: (measure) => flat(() => (join(), measure(), cut())),
    whole: (run) => flat(() => {
      join();
      try {
        return run();
      } finally {
        cut();
      }
    }),
  };
}

// planOf finds where a page drawn as one is cut, reading alone: [] for one that is full by no more than its size, or
// isn't laid out.
function planOf(section, at, heads) {
  const articles = [...section.children].filter((child) => child.tagName === "ARTICLE");
  const box = rectOf(section);
  const scale = box.width / section.offsetWidth;
  if (!articles.length || !(scale > 0)) return [];
  const style = getComputedStyle(section);
  const page = parseFloat(style.minHeight) * scale;
  if (!(page > 0) || box.height <= page + 1) return [];
  if (articles.some((article) => Number(getComputedStyle(article).columnCount) > 1)) return [];
  const blocks = articles.flatMap((article) => [...article.children]);
  if (!blocks.length) return [];
  const notes = heads.footnotesOf(section).map((note) => ({ ...note, box: rectOf(note.item), top: rectOf(note.mark).top }));
  const listed = notes.length ? rectOf(notes[0].item.parentElement) : null;
  // Each with the space under it, up to the next; what is over the first of a page's is over them all.
  notes.forEach((note, index) => { note.height = (notes[index + 1]?.box.top ?? listed.bottom) - note.box.top; });
  const overNotes = notes.length ? notes[0].box.top - listed.top : 0;
  // Lists of notes whose marks aren't known, as endnotes, stand after the text, on its last page.
  const lists = [...section.children].filter((child) => child.tagName === "OL").reduce((sum, list) => sum + rectOf(list).height, 0);
  const start = rectOf(articles[0]).top;
  const end = rectOf(articles.at(-1)).bottom;
  const first = page - (box.height - (end - start) - lists);
  const boxes = blocks.map(rectOf);
  const cuts = [];
  const later = first - heads.roomTaken(at) * scale;
  let from = start;
  let begun = 0;
  for (let room = first; room > 0 && cuts.length < PAGES_MOST;) {
    const cutAt = (limit, hangs) => cutIn(blocks, boxes, begun, from, limit, hangs);
    const upTo = (found, note) => !found || found.y > note.top + EDGE;
    let used = 0;
    let found = cutAt(from + room, true);
    // Each note a page names takes its place at its foot, where the line that names it still has its own then; else that
    // line is the next page's, and what is before it stays.
    for (const note of notes) {
      if (note.top < from - EDGE) continue;
      if (!upTo(found, note)) break;
      const more = (used || overNotes) + note.height;
      const shorter = cutAt(from + Math.max(room - more, room / 4), false);
      if (upTo(shorter, note) && more <= room * (3 / 4)) {
        [used, found] = [more, shorter];
        continue;
      }
      const before = cutAt(Math.min(from + room - used, note.top - 2 * EDGE), !used);
      // A note too long for any page stands on its own, longer than its paper.
      found = before && before.y > from + EDGE ? before : shorter;
      break;
    }
    if (!found || found.y <= from + EDGE) break;
    cuts.push({ ...found, notes: notes.filter((note) => note.top >= found.y - EDGE) });
    from = found.y;
    begun = blocks.indexOf(found.at);
    // A table that goes on starts with its heading rows again.
    room = later - (found.inner?.row ? headingRows(found.at).reduce((sum, row) => sum + rectOf(row).height, 0) : 0);
  }
  return cuts;
}

// cutIn finds the cut of a run of blocks, the page's from `begun` on and started at `from`, at `limit`: the block the next
// page starts with, or goes on with (inner), and where that page's content starts as it is drawn now; `hangs` where what a
// last line leaves under its words may go past it. null where they all end above it, or none can go on.
function cutIn(blocks, boxes, begun, from, limit, hangs) {
  let at = begun;
  while (at < blocks.length && (hangs ? endOf(blocks[at], boxes[at]) : boxes[at].bottom) <= limit + EDGE) at += 1;
  if (!hangs && at > begun && endOverNotes(blocks[at - 1], boxes[at - 1]) > limit + EDGE) at -= 1;
  if (at >= blocks.length) return null;
  const inner = cutBlock(blocks[at], from, limit, hangs);
  if (inner) return { at: blocks[at], inner, y: inner.y };
  // It goes to the next page whole, and what is kept with it; what stands first on the page stays, its page longer.
  let next = at;
  while (next > begun && blocks[next - 1].classList.contains("kept-with-next")) next -= 1;
  if (next <= begun) next = at > begun ? at : at + 1;
  return next < blocks.length ? { at: blocks[next], inner: null, y: boxes[next].top } : null;
}

function cutBlock(block, from, limit, hangs) {
  if (rectOf(block).top >= limit) return null;
  if (block.tagName === "P") return cutLines(block, limit, hangs);
  if (block.tagName === "TABLE") return cutRows(block, from, limit, hangs);
  return block.tagName === "DIV" && block.querySelector(":scope > :is(p, table)") ? cutWithin(block, from, limit, hangs) : null;
}

// cutWithin cuts what a box holds, where something of it stays above.
function cutWithin(holder, from, limit, hangs) {
  const blocks = [...holder.children];
  const boxes = blocks.map(rectOf);
  const found = cutIn(blocks, boxes, 0, from, limit, hangs);
  return found && (found.inner || boxes[blocks.indexOf(found.at) - 1].bottom <= limit + EDGE) ? found : null;
}

const headingRows = (table) => {
  const rows = [...table.rows];
  const most = rows.findIndex((row) => !row.classList.contains("heading-row"));
  return rows.slice(0, Math.max(0, most));
};

/** How wide the line under a row is as the file has it, which goes on past it; a table's last has it already. */
const lineUnder = (row) => Math.max(0, ...[...row.cells].map(lineBelow));

// cutRows cuts a table in the first row that reaches past, with the line under it: within it where each cell that does can
// be cut too, else before it — after it where it stands first on the page —, but not after its heading rows alone.
function cutRows(table, from, limit, hangs) {
  const rows = [...table.rows];
  const at = rows.findIndex((row, index) => {
    const { bottom } = rectOf(row);
    return bottom > limit + EDGE || (bottom > limit - LINE_MOST && index < rows.length - 1 && bottom + lineUnder(row) > limit + EDGE / 5);
  });
  if (at < 0) return null;
  const heading = headingRows(table).length;
  const row = rows[at];
  const cells = [...row.cells].map((cell) => {
    if (cell.rowSpan > 1 || !cell.lastElementChild || getComputedStyle(cell).display === "none") return null;
    return rectOf(cell.lastElementChild).bottom <= limit + EDGE ? null : cutWithin(cell, from, limit, hangs) ?? "no";
  });
  if (at >= heading && cells.some(Boolean) && !cells.includes("no")) {
    return { row, cells, y: Math.min(...cells.filter(Boolean).map((cell) => cell.y)) };
  }
  const first = rectOf(row).top <= from + EDGE || (at <= heading && rectOf(table).top <= from + EDGE);
  const next = first ? at + 1 : at;
  return next > heading && next < rows.length ? { row: rows[next], cells: null, y: rectOf(rows[next]).top } : null;
}

// cutLines cuts a paragraph before the first of its lines that reaches past, two of them at least on each page.
function cutLines(paragraph, limit, hangs) {
  const lines = linesOf(paragraph);
  const style = getComputedStyle(paragraph);
  // A line is as tall as its spacing: what the first one has over its words, each has.
  const over = lines.length ? Math.max(0, lines[0].top - rectOf(paragraph).top - parseFloat(style.paddingTop) - parseFloat(style.borderTopWidth)) : 0;
  const under = hangs ? 0 : leadingOf(paragraph);
  let kept = lines.findIndex((line) => line.bottom + under > limit + EDGE);
  // Its lines all stand, but not the space under them.
  if (kept < 0 && !hangs) kept = lines.length - 1;
  if (kept < 0) return null;
  kept = Math.min(kept, lines.length - LINES_KEPT);
  if (kept < LINES_KEPT) return null;
  const line = lines[kept];
  return { ...startOf(line), y: line.top - over, justified: style.textAlign === "justify" };
}

/** A paragraph's lines: how far down each stands, and what it starts with — a text and its first letter there, or a picture. */
function linesOf(paragraph) {
  const lines = [];
  const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  const range = document.createRange();
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const picture = !isText(node) && /^(img|svg|canvas)$/iu.test(node.tagName) && inLine(node, paragraph);
    if (!isText(node) && !picture) continue;
    if (isText(node)) range.selectNodeContents(node);
    const boxes = isText(node) ? range.getClientRects() : [rectOf(node)];
    for (const { top, bottom, height } of boxes) {
      if (!height) continue;
      const last = lines.at(-1);
      const middle = (top + bottom) / 2;
      if (last && middle < last.bottom) {
        last.top = Math.min(last.top, top);
        last.bottom = Math.max(last.bottom, bottom);
      } else lines.push({ top, bottom, node, after: last?.bottom ?? -Infinity });
    }
  }
  return lines;
}

/** Whether a picture stands in its paragraph's lines, not beside them or over them. */
function inLine(picture, paragraph) {
  for (let at = picture; at !== paragraph; at = at.parentElement) {
    const { position, float } = getComputedStyle(at);
    if (position === "absolute" || float !== "none") return false;
  }
  return true;
}

// startOf is the place a line starts at: the text it starts in, and the first letter of it below the line before.
function startOf({ node, after }) {
  if (!isText(node)) return { node, offset: 0 };
  const range = document.createRange();
  const below = (at) => {
    for (let one = at; one < node.length; one += 1) {
      range.setStart(node, one);
      range.setEnd(node, one + 1);
      const { top, bottom, height } = range.getBoundingClientRect();
      if (height) return (top + bottom) / 2 >= after;
    }
    return true;
  };
  let [low, high] = [0, node.length];
  while (low < high) {
    const middle = (low + high) >> 1;
    if (below(middle)) high = middle;
    else low = middle + 1;
  }
  // Not between the two halves of a letter, which the space a line ends with can't be.
  if (/[\udc00-\udfff]/u.test(node.data[low] ?? "")) low -= 1;
  return { node, offset: low };
}

// ending has a page end with a block's words: no space under it, nor what its last line leaves under them, which would
// draw the page longer than its paper.
const ending = (block) => setting(block, "marginBottom", `${-leadingOf(block)}px`);

// apply cuts a page by its plan, the last cut first, so that each block moves once, writing alone: one look at a style here
// would have the whole document's worked out again for each page. Answers the pages made, in order.
function apply(section, cuts, undo) {
  const made = [];
  const last = [...section.children].filter((child) => child.tagName === "ARTICLE").at(-1)?.lastElementChild;
  // The endnotes come after the last, with the space under it over them.
  if (last && leadingOf(last) && !section.querySelector(":scope > ol.ends")) undo.push(ending(last));
  for (const cut of [...cuts].reverse()) {
    const page = section.cloneNode(false);
    page.removeAttribute("id");
    const from = cut.at.parentElement;
    const article = from.cloneNode(false);
    page.append(article);
    moveRest(cut, article, undo);
    const articles = [...section.children].filter((child) => child.tagName === "ARTICLE");
    const later = articles.slice(articles.indexOf(from) + 1);
    page.append(...later);
    undo.push(() => from.after(...later));
    const items = cut.notes.map(({ item }) => item).filter((item) => section.contains(item));
    if (items.length) {
      const list = items[0].parentElement;
      const rest = list.cloneNode(false);
      rest.append(...[ruleOf(list)].filter(Boolean), ...items);
      page.append(rest);
      const gone = list.querySelector(":scope > li") ? undefined : list.nextSibling;
      if (gone !== undefined) list.remove();
      undo.push(() => {
        if (gone !== undefined) section.insertBefore(list, gone);
        list.append(...items);
      });
    }
    // What is left of the lists of notes at the last cut is none of the pages' before it.
    const others = made.length ? [] : [...section.children].filter((child) => child.tagName === "OL" && !child.querySelector(":scope > li[data-named]"));
    if (others.length) {
      const place = others.at(-1).nextSibling;
      page.append(...others);
      undo.push(() => others.forEach((list) => section.insertBefore(list, place)));
    }
    section.after(page);
    undo.push(() => page.remove());
    // Word gives what starts a page no space above it, nor what ends one any under it.
    const [end, top] = [from.lastElementChild, article.firstElementChild];
    if (end) undo.push(ending(end));
    if (top) undo.push(setting(top, "marginTop", "0"));
    made.unshift(page);
  }
  return made;
}

// moveRest moves what a cut sends on into `into`: the block it starts with, or the rest of the one it goes on with, and
// all after it.
function moveRest({ at, inner }, into, undo) {
  const from = at.parentElement;
  const rest = inner ? restOf(at, inner, undo) : null;
  const moved = [];
  for (let node = inner ? at.nextSibling : at; node; node = node.nextSibling) moved.push(node);
  if (rest) into.append(rest);
  into.append(...moved);
  undo.push(() => {
    rest?.remove();
    from.append(...moved);
  });
}

function restOf(block, inner, undo) {
  const rest = block.cloneNode(false);
  rest.removeAttribute("id");
  rest.dataset.continued = "1";
  if (block.tagName === "P") restOfParagraph(block, inner, rest, undo);
  else if (block.tagName === "TABLE") restOfTable(block, inner, rest, undo);
  else moveRest(inner, rest, undo);
  return rest;
}

function restOfParagraph(paragraph, { node, offset, justified }, rest, undo) {
  const range = document.createRange();
  // At a text's start the cut is before what holds it, so that nothing empty is left behind.
  let before = offset ? null : node;
  while (before && !before.previousSibling && before.parentNode !== paragraph) before = before.parentNode;
  if (before) range.setStartBefore(before);
  else range.setStart(node, offset);
  range.setEnd(paragraph, paragraph.childNodes.length);
  const depth = before ? depthOf(before, paragraph) : depthOf(node, paragraph);
  rest.append(range.extractContents());
  // Each element cut in two, outermost first, and the one it went on in.
  const halves = [[paragraph, rest]];
  for (let level = 1; level < depth; level += 1) {
    const [was, now] = halves.at(-1);
    now.firstChild.dataset.continued = "1";
    now.firstChild.removeAttribute("id");
    halves.push([was.lastChild, now.firstChild]);
  }
  undo.push(() => {
    for (const [was, now] of [...halves].reverse()) {
      const [end, start] = [was.lastChild, now.firstChild];
      if (offset && was === halves.at(-1)[0] && isText(end) && isText(start)) {
        end.data += start.data;
        start.remove();
      }
      was.append(...now.childNodes);
      now.remove();
    }
  });
  rest.style.textIndent = "0";
  // The last line on the page isn't the paragraph's last.
  if (justified) undo.push(setting(paragraph, "textAlignLast", "justify"));
}

function depthOf(node, top) {
  let depth = 1;
  for (let at = node.parentNode; at !== top; at = at.parentNode) depth += 1;
  return depth;
}

function restOfTable(table, { row, cells }, rest, undo) {
  const rows = [...table.rows];
  const at = rows.indexOf(row);
  const from = row.parentElement;
  const into = from === table ? rest : rest.appendChild(from.cloneNode(false));
  rest.prepend(...[...table.querySelectorAll(":scope > colgroup")].map((columns) => columns.cloneNode(true)));
  // A table's heading rows stand again at each page's top.
  for (const heading of headingRows(table)) {
    const copy = heading.cloneNode(true);
    copy.dataset.continued = "1";
    into.append(copy);
  }
  let half = null;
  if (cells) {
    half = row.cloneNode(false);
    half.dataset.continued = "1";
    half.style.height = "";
    if (row.style.height) undo.push(setting(row, "height", ""));
    [...row.cells].forEach((cell, index) => {
      const goesOn = cell.cloneNode(false);
      half.append(goesOn);
      if (cells[index]) moveRest(cells[index], goesOn, undo);
    });
    into.append(half);
  }
  goOnCells(rows, at, half, undo);
  const moved = rows.slice(half ? at + 1 : at);
  into.append(...moved);
  undo.push(() => from.append(...moved));
}

// goOnCells has a cell merged down over rows that now stand on two pages go on in the second's: in the place docx-preview
// keeps for it, drawn by nothing, in the first row there — the second half of the row at `at`, or that row.
function goOnCells(rows, at, half, undo) {
  const stay = half ? at + 1 : at;
  rows.slice(0, stay).forEach((row, index) => {
    for (const cell of row.cells) {
      const whole = cell.rowSpan;
      const past = index + whole - at;
      if (whole < 2 || past <= 0) continue;
      const place = [...(half ?? rows[at]).cells].find((one) => columnOf(one) === columnOf(cell));
      cell.rowSpan = stay - index;
      undo.push(() => (cell.rowSpan = whole));
      if (!place) continue;
      const was = place.rowSpan;
      place.rowSpan = past;
      undo.push(() => (place.rowSpan = was), setting(place, "display", ""));
    }
  });
}

const columnOf = (cell) => [...cell.parentElement.cells].slice(0, cell.cellIndex).reduce((sum, one) => sum + one.colSpan, 0);

/** Sets a style of an element and answers what puts it back. */
function setting(element, name, value) {
  const was = element.style[name];
  element.style[name] = value;
  return () => (element.style[name] = was);
}
