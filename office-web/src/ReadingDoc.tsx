// A document only read, laid out as the original's viewer lays it out: its
// pages at their own size, in the middle of the window, and down the left the
// outline of its headings — each going to its heading, the one read marked —,
// which View › the outline line and the sidebar's own buttons fold and unfold.
// View › Show print layout lays the pages out as printed or, off, one after
// another with what is the page's alone (its headers and footers, the margins
// between pages) left out; Show non-printing characters marks the paragraphs'
// ends and the spaces. The person keeps those two as they do in the editors
// (viewKept.ts), and the outline beside them. Nothing of it changes the file:
// it is the light view's drawing (docx-preview), its headings named by the
// file's styles. Word files have no document tabs (the original's 'Tab 1'),
// so the sidebar is the original's outline without them.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { t, type MessageKey } from "./i18n";
import { OutlinePane } from "./OutlinePane";
import { placeRead, sideOf } from "./pagePlace";
import { keepView, keptView, viewFromAccount } from "./menus/viewKept";
import type { Line } from "./menus/types";
import { entriesOf, partOf } from "./zip";
import "./reading-doc.css";

/** The document read, as the light view draws it. */
const place = () => document.querySelector<HTMLElement>(".office-stage > main.light.docx");
/** The sizes the original's zoom offers one who reads. */
const sizes = [50, 75, 90, 100, 125, 150, 200];

/** docx-preview's class for a paragraph style: docx_ and its ID, lowered (its processStyleName). */
const classOf = (id: string) => `docx_${id.replace(/[ .]+/gu, "-").replace(/[&]+/gu, "and").toLowerCase()}`;

/**
 * The file's paragraph styles that are headings, by the class the light view gives them, and each one's level from 0:
 * a style's own outline level or its base's, Heading 1–9 by name, and the Title, which the original lists as a first.
 */
async function headingStyles(bytes: Uint8Array): Promise<Map<string, number>> {
  const entry = entriesOf(bytes)?.find(({ name }) => name === "word/styles.xml");
  if (!entry) return new Map();
  const xml = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
  const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
  const value = (at: Element, name: string) => at.getElementsByTagNameNS(w, name)[0]?.getAttributeNS(w, "val") ?? null;
  const styles = new Map([...xml.getElementsByTagNameNS(w, "style")].filter((style) => style.getAttributeNS(w, "type") === "paragraph")
    .map((style) => [style.getAttributeNS(w, "styleId") ?? "", style] as const));
  const levelOf = (id: string, seen = new Set<string>()): number | null => {
    const style = styles.get(id);
    if (!style || seen.has(id)) return null;
    seen.add(id);
    const outline = value(style, "outlineLvl");
    if (outline !== null) return Number(outline) < 9 ? Number(outline) : null;
    const name = (value(style, "name") ?? "").toLowerCase();
    const heading = /^heading (\d)$/u.exec(name);
    if (heading) return Number(heading[1]) - 1;
    if (name === "title") return 0;
    const based = value(style, "basedOn");
    return based ? levelOf(based, seen) : null;
  };
  const found = new Map<string, number>();
  for (const id of styles.keys()) {
    const level = levelOf(id);
    if (level !== null) found.set(classOf(id), level);
  }
  return found;
}

type Heading = { at: HTMLElement; level: number; words: string };

/** The headings drawn in the pages' bodies, in their order: not the headers' and footers'. */
function headingsIn(root: HTMLElement, styles: Map<string, number>): Heading[] {
  if (!styles.size) return [];
  return [...root.querySelectorAll<HTMLElement>("section.docx > article p")].flatMap((at) => {
    const level = [...at.classList].map((name) => styles.get(name)).find((one) => one !== undefined);
    const words = at.textContent?.replace(/\s+/gu, " ").trim() ?? "";
    return level === undefined || !words ? [] : [{ at, level, words }];
  });
}

/** Each space of the pages' bodies in a box of its own, once, to mark it while the non-printing characters show. */
function boxSpaces(root: HTMLElement): void {
  if (root.dataset.spacesBoxed) return;
  root.dataset.spacesBoxed = "1";
  for (const body of root.querySelectorAll("section.docx > article")) {
    const walker = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
    const texts: Text[] = [];
    while (walker.nextNode()) if ((walker.currentNode as Text).data.includes(" ")) texts.push(walker.currentNode as Text);
    for (const text of texts) {
      const parts = text.data.split(" ");
      const made = document.createDocumentFragment();
      parts.forEach((part, n) => {
        if (n) made.append(Object.assign(document.createElement("span"), { className: "doc-space", textContent: " " }));
        if (part) made.append(part);
      });
      text.replaceWith(made);
    }
  }
}

export type ReadingDoc = {
  /** View's lines of it. */
  outline: Line;
  layout: Line;
  marks: Line;
  zoom: Line[];
  /** What is drawn in the stage beside the document read. */
  node: ReactNode;
};

export function useReadingDoc({ on, bytes }: { on: boolean; bytes: () => Uint8Array | null }): ReadingDoc {
  const kept = keptView("docx");
  const [outlined, setOutlined] = useState(kept.outline ?? true);
  const [printLayout, setPrintLayout] = useState(kept.printLayout ?? true);
  const [marks, setMarks] = useState(kept.marks ?? false);
  // 100, or the page as wide as the room: the original opens a document read at 100%.
  const [zoom, setZoom] = useState<number | "fit">(100);
  const [styles, setStyles] = useState<Map<string, number>>(new Map());
  const [headings, setHeadings] = useState<Heading[]>([]);
  const [current, setCurrent] = useState(0);
  const [stage, setStage] = useState<HTMLElement | null>(null);
  // The heading gone to from the outline, read while it is in view: the end of the file can't come to the top.
  const picked = useRef<number | null>(null);
  // What the lines read when the menu draws them.
  const state = useRef({ outlined, printLayout, marks, zoom });
  state.current = { outlined, printLayout, marks, zoom };
  useEffect(() => setStage(on ? document.querySelector<HTMLElement>(".office-stage") : null), [on]);
  // As the person keeps them with their account, from another computer too.
  useEffect(() => {
    if (!on) return;
    void viewFromAccount().then(() => {
      const now = keptView("docx");
      setOutlined(now.outline ?? true);
      setPrintLayout(now.printLayout ?? true);
      setMarks(now.marks ?? false);
    });
  }, [on]);
  useEffect(() => {
    const file = bytes();
    if (on && file) void headingStyles(file).then(setStyles, () => setStyles(new Map()));
  }, [on, bytes]);
  // The headings, once the pages are drawn and again as they are drawn anew.
  useEffect(() => {
    const root = on ? place() : null;
    if (!root) return;
    const read = () => setHeadings(headingsIn(root, styles));
    const drawn = new MutationObserver(() => root.querySelector("section.docx") && read());
    drawn.observe(root, { childList: true });
    read();
    return () => drawn.disconnect();
  }, [on, styles]);
  // The page at its size, the sidebar beside it, the print layout and the marks: on the document drawn.
  useLayoutEffect(() => {
    const root = on ? place() : null;
    if (!root) return;
    root.classList.add("doc-read");
    root.classList.toggle("compact", !printLayout);
    root.classList.toggle("marks", marks);
    if (marks) boxSpaces(root);
    // The light view keeps the pages at their own size however narrow the window (light.js fitPages): the zoom is the
    // pages' box's, a size picked or Fit, and where it stands is the original's (pagePlace.ts) — in the middle of the
    // window, or as far right as it must be to clear the sidebar, open or folded, the window scrolling sideways to it.
    root.dataset.fit = "down";
    window.dispatchEvent(new Event("resize"));
    const wrapper = root.querySelector<HTMLElement>(".docx-wrapper");
    const room = () => {
      const pages = [...root.querySelectorAll<HTMLElement>("section.docx")];
      if (!wrapper || !pages.length) return;
      const placed = placeRead(root.clientWidth, Math.max(...pages.map((page) => page.offsetWidth)), sideOf(outlined), zoom);
      wrapper.style.setProperty("zoom", String(placed.zoom));
      wrapper.style.setProperty("margin-inline-start", `${placed.left / placed.zoom}px`);
    };
    room();
    const resized = new ResizeObserver(room);
    resized.observe(root);
    return () => {
      resized.disconnect();
      root.classList.remove("doc-read", "compact", "marks");
      wrapper?.style.removeProperty("zoom");
      wrapper?.style.removeProperty("margin-inline-start");
    };
  }, [on, outlined, printLayout, marks, zoom, headings]);
  // The heading read is the last one above the top of the view.
  useEffect(() => {
    const root = on ? place() : null;
    if (!root || !headings.length) return;
    let asked = 0;
    const moved = () => {
      window.cancelAnimationFrame(asked);
      asked = window.requestAnimationFrame(() => {
        const { top: viewTop, bottom } = root.getBoundingClientRect();
        const chosen = picked.current === null ? null : headings[picked.current]?.at.getBoundingClientRect();
        if (chosen && chosen.top >= viewTop && chosen.top < bottom) return setCurrent(picked.current ?? 0);
        picked.current = null;
        const top = viewTop + 8;
        let above = 0;
        headings.forEach(({ at }, index) => at.getBoundingClientRect().top <= top && (above = index));
        setCurrent(above);
      });
    };
    root.addEventListener("scroll", moved, { passive: true });
    moved();
    return () => (root.removeEventListener("scroll", moved), window.cancelAnimationFrame(asked));
  }, [on, headings]);
  // Scrolled sideways to a page wider than the window, the sidebar, open or folded, goes with it as the original's does,
  // off the window's edge (outline-pane.css --outline-x); scrolled down, it stays.
  useEffect(() => {
    const root = on ? place() : null;
    if (!root || !stage) return;
    const along = () => stage.style.setProperty("--outline-x", `${-Math.abs(root.scrollLeft)}px`);
    root.addEventListener("scroll", along, { passive: true });
    along();
    return () => {
      root.removeEventListener("scroll", along);
      stage.style.removeProperty("--outline-x");
    };
  }, [on, stage]);
  // Only the document scrolls to it, the heading at the top of the view.
  const go = useCallback((index: number) => {
    const [root, heading] = [place(), headings[index]?.at];
    setCurrent(index);
    picked.current = index;
    if (root && heading) root.scrollTo({ top: root.scrollTop + heading.getBoundingClientRect().top - root.getBoundingClientRect().top - 16 });
  }, [headings]);
  const toggleOutline = useCallback(() => setOutlined((was) => (keepView("docx", "outline", !was), !was)), []);
  const lines = useMemo(() => ({
    // As the original's: no tick, the line saying what it will do — fold the sidebar shown, unfold it folded.
    outline: { label: "menu.outline", textAt: () => t(state.current.outlined ? "menu.outline" : "menu.outlineExpand"), do: toggleOutline } as Line,
    layout: { label: "view.printLayout", on: () => state.current.printLayout, do: () => setPrintLayout((was) => (keepView("docx", "printLayout", !was), !was)) } as Line,
    marks: { label: "view.marks", keys: "Mod+Shift+P", on: () => state.current.marks, do: () => setMarks((was) => (keepView("docx", "marks", !was), !was)) } as Line,
    zoom: [
      { label: "view.fit", keys: "Mod+Alt+[", on: () => state.current.zoom === "fit", do: () => setZoom("fit") } as Line,
      "line" as const,
      ...sizes.map((percent): Line => ({ label: "menu.item" as MessageKey, text: `${percent}%`, keys: percent === 100 ? "Mod+0" : undefined,
        on: () => state.current.zoom === percent, do: () => setZoom(percent) })),
    ],
  }), [toggleOutline]);
  const node = on && stage
    ? createPortal(<OutlinePane shown={outlined} headings={headings} current={current} onGo={go} onToggle={toggleOutline} />, stage)
    : null;
  return { ...lines, node };
}
