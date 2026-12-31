// Where a Word file says a page starts, for the light view (light.js), as Word and the file's editor have it. Of the page
// breaks in a paragraph docx-preview sees the first alone, and none in a link or a suggested change; it takes the words of
// a run that ends with one along to the next page, starts a page before a paragraph that is to start one even where it
// stands first on its page, and has every section start a page, those too that go on where the one before ended. So the
// document it read is said again in what it keeps before it is drawn: each paragraph that goes on past a page break in two,
// with the break last in the first of them.

const HOLDERS = new Set(["hyperlink", "inserted", "smartTag"]);
// What stands between words and draws nothing: with a page break it stays on the break's own page.
const UNSEEN = /^(?:bookmark|comment)/u;
// What a paragraph goes on after: a page's break, or a column's that ends the page.
const GOES_ON = { page: "goes-on", column: "goes-on-from-column" };
const IN_CHANGE = "goes-on-in-change";
const BEGINS = "begins-after-break";
const LEADS_ON = "leads-on"; // the last paragraph of a section the next one goes on from

const breakRun = (was = "page") => ({ type: "run", was, children: [{ type: "break", break: "page" }] });
const endsPage = (parts) => parts.length > 1;
/** Whether any of them draws something, what a link or a change holds: a change of nothing but the paragraph's end draws nothing (light-unseen.js). */
const seen = (children) => children.some(({ type, children: inner }) => (HOLDERS.has(type) || type === "deleted" ? seen(inner ?? []) : !UNSEEN.test(type) && (type !== "run" || inner?.length)));
const named = (element, name) => { element.className = [element.className, name].filter(Boolean).join(" "); };

const inColumns = ({ columns } = {}) => columns?.numberOfColumns > 1;

/**
 * What a paragraph holds, or a link or a change in it, cut after each page break: the break, a run of its own, ends each
 * part but the last. Where words stand in no columns, one of a column is a page's.
 */
function partsOf(children, columns) {
  const parts = [[]];
  const cut = (holder, inner) => {
    inner.forEach((part, at) => {
      if (at) parts.push([]);
      const held = at < inner.length - 1 ? part.slice(0, -1) : part;
      if (held.length) parts.at(-1).push(inner.length > 1 ? { ...holder, children: held, cut: at > 0 } : holder);
      if (at < inner.length - 1) parts.at(-1).push(breakRun(part.at(-1).was ?? part.at(-1).break));
    });
  };
  for (const child of children) {
    if (child.type === "run" && child.children?.some(({ type }) => type === "break")) {
      const inner = [[]];
      for (const one of child.children) {
        if (one.type === "break" && one.break === "lastRenderedPageBreak") continue;
        inner.at(-1).push(one);
        if (one.type === "break" && (one.break === "page" || (one.break === "column" && !columns))) inner.push([]);
      }
      cut({ ...child, children: inner[0] }, inner);
    } else if (HOLDERS.has(child.type) && child.children) cut(child, partsOf(child.children, columns));
    else parts.at(-1).push(child);
  }
  return parts;
}

/** Whether a section goes on, on the same page, where the one before it ended: columns beside one another are drawn as a page of their own. */
const goesOnFrom = (before, props) => props.type === "continuous" && ![before, props].some(inColumns)
  && ["width", "height"].every((side) => before.pageSize?.[side] === props.pageSize?.[side])
  && ["left", "right"].every((side) => before.pageMargins?.[side] === props.pageMargins?.[side]);

/**
 * Has a document docx-preview read, and is to draw with `ignoreLastRenderedPageBreak` off, end its pages where the file
 * says. The paragraphs that go on from the page before are named for standParts.
 */
export function partPages(model) {
  const { body } = model.documentPart;
  const styles = new Map((model.stylesPart?.styles ?? []).map((style) => [style.id, style]));
  const starts = (id, tried = new Set()) => {
    const style = styles.get(id);
    if (!style || tried.has(id)) return false;
    tried.add(id);
    return style.paragraphProps?.pageBreakBefore ?? starts(style.basedOn, tried);
  };
  const sections = [...body.children.map(({ sectionProps }) => sectionProps), body.props].filter(Boolean);
  let ended = true; // the page before, or there is none
  let section = 0;
  const children = [];
  for (const element of body.children) {
    if (element.type !== "paragraph") {
      children.push(element);
      ended = false;
      continue;
    }
    const startsPage = element.pageBreakBefore ?? starts(element.styleName);
    element.pageBreakBefore = startsPage && !ended;
    const parts = partsOf(element.children ?? [], inColumns(sections[section]));
    // Nothing goes on where the last break ends the paragraph.
    if (endsPage(parts) && !seen(parts.at(-1))) {
      const left = parts.pop();
      parts.at(-1).splice(-1, 0, ...left);
      ended = true;
    } else ended = false;
    const { sectionProps } = element;
    let begun = false; // its words
    const drawn = parts.map((part, at) => {
      const own = at ? { ...element, pageBreakBefore: false } : element;
      own.children = part;
      const goesOn = at && GOES_ON[parts[at - 1].at(-1).was];
      if (at) named(own, begun ? goesOn : BEGINS);
      if (at && part.find(({ type }) => type === "inserted" || type === "deleted")?.cut) named(own, IN_CHANGE);
      begun ||= part.slice(0, -1).some((child) => seen([child]));
      own.sectionProps = undefined;
      return own;
    });
    if (sectionProps) {
      section += 1;
      const next = sections[section];
      drawn.at(-1).sectionProps = sectionProps;
      ended ||= !next || !goesOnFrom(sectionProps, next);
      if (!ended) named(drawn.at(-1), LEADS_ON);
      else if (drawn.at(-1).children.at(-1)?.children?.at(-1)?.break !== "page") drawn.at(-1).children.push(breakRun());
    }
    children.push(...drawn);
  }
  body.children = children;
  // Said by each paragraph now.
  for (const style of styles.values()) if (style.paragraphProps) delete style.paragraphProps.pageBreakBefore;
}

/**
 * Has a section that goes on where the one before it ended stand on its page, in the pages drawn, and answers those left.
 * docx-preview ends a page after the first section of another size than the one before, too, whatever comes after it.
 */
export function joinSections(pages) {
  const left = [...pages];
  for (const paragraph of pages.flatMap((page) => [...page.querySelectorAll(`p.${LEADS_ON}`)])) {
    paragraph.classList.remove(LEADS_ON);
    const page = paragraph.closest("section.docx");
    const next = left[left.indexOf(page) + 1];
    const own = (from, tag) => [...from.children].filter(({ tagName }) => tagName === tag);
    const last = own(page, "ARTICLE").at(-1);
    if (!next || !last.contains(paragraph)) continue;
    last.after(...own(next, "ARTICLE"));
    const [notes] = own(page, "OL");
    const [more] = own(next, "OL");
    if (notes && more) notes.append(...more.children);
    else if (more) own(page, "ARTICLE").at(-1).after(more);
    // A page's footer is of the section it ends in, as docx-preview has it.
    own(page, "FOOTER").forEach((foot) => foot.remove());
    page.append(...own(next, "FOOTER"));
    next.remove();
    left.splice(left.indexOf(next), 1);
  }
  return left;
}

/**
 * Stands the paragraphs drawn in root that go on from the page before so: with no number, set in or space over them anew.
 * One with nothing but a break on that page has its words here alone, and is the paragraph its readers look for. Which
 * break it goes on after is said for those who read the file's own text beside it, a page's being a letter of that.
 */
export function standParts(root) {
  for (const paragraph of root.querySelectorAll(`section.docx p:is(.${GOES_ON.page}, .${GOES_ON.column}, .${BEGINS})`)) {
    if (paragraph.classList.contains(IN_CHANGE)) paragraph.querySelector("ins, del")?.setAttribute("data-continued", "1");
    if (!paragraph.classList.contains(BEGINS)) paragraph.dataset.continued = paragraph.classList.contains(GOES_ON.page) ? "page" : "column";
    paragraph.classList.remove(...Object.values(GOES_ON), IN_CHANGE, BEGINS);
    Object.assign(paragraph.style, { textIndent: "0", marginTop: "0" });
  }
}
