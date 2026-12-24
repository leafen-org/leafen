// A document only read: its pages at their own size, in the middle of the
// window, and down the left the outline of its headings — each going to its
// heading, the one read marked —, which View › the outline line and the
// sidebar's own buttons fold and unfold. View › Show print layout lays the
// pages out as printed or, off, one after another with what is the page's alone
// (its headers and footers, the margins between pages) left out; Show
// non-printing characters marks the paragraphs' ends and the spaces. The person
// keeps those two as they do in the editors (viewKept.ts), and the outline
// beside them. Nothing of it changes the file: it is the light view's drawing
// (docx-preview), its headings named by the file's styles. Word files have no
// document tabs, so the sidebar is the outline without them.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { t, type MessageKey } from "./i18n";
import { OutlinePane } from "./OutlinePane";
import { useReadingMargin } from "./ReadingMargin";
import { placeRead, sideOf } from "./pagePlace";
import { useBesidePage } from "./menus/besidePage";
import { keepView, keptView, viewFromAccount } from "./menus/viewKept";
import type { Line } from "./menus/types";
import { twoPresses } from "./menus/keys";
import { entriesOf, partOf } from "./zip";
import "./reading-doc.css";

/** The document read, as the light view draws it. */
const place = () => document.querySelector<HTMLElement>(".office-stage > main.light.docx");
/** The sizes the zoom offers one who reads. */
const sizes = [50, 75, 90, 100, 125, 150, 200];

/** docx-preview's class for a paragraph style: docx_ and its ID, lowered (its processStyleName). */
const classOf = (id: string) => `docx_${id.replace(/[ .]+/gu, "-").replace(/[&]+/gu, "and").toLowerCase()}`;

/**
 * The file's paragraph styles that are headings, by the class the light view gives them, and each one's level from 0:
 * a style's own outline level or its base's, Heading 1–9 by name, and the Title, listed as a first.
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

/** A paragraph as its words, and which of those with the same it is: how one drawn is known for the file's. */
const counted = () => {
  const seen = new Map<string, number>();
  return (words: string): string => {
    const plain = words.replace(/\s+/gu, "");
    const nth = (seen.get(plain) ?? 0) + 1;
    seen.set(plain, nth);
    return `${nth} ${plain}`;
  };
};

/** The outline levels the file's paragraphs have of their own, over their styles': 9, in no outline, for a heading taken out of it. */
async function ownLevels(bytes: Uint8Array): Promise<Map<string, number>> {
  const entry = entriesOf(bytes)?.find(({ name }) => name === "word/document.xml");
  const text = entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  const own = new Map<string, number>();
  if (!text.includes("outlineLvl")) return own;
  const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main";
  const nameOf = counted();
  for (const paragraph of new DOMParser().parseFromString(text, "application/xml").getElementsByTagNameNS(w, "p")) {
    const name = nameOf([...paragraph.getElementsByTagNameNS(w, "t")].map((run) => run.textContent).join(""));
    const properties = [...paragraph.children].find((part) => part.localName === "pPr");
    const level = [...(properties?.children ?? [])].find((part) => part.localName === "outlineLvl")?.getAttributeNS(w, "val");
    if (level) own.set(name, Number(level));
  }
  return own;
}

type Heading = { at: HTMLElement; level: number; words: string };
const noHeadings: Heading[] = [];

/** The headings drawn in the pages' bodies, in their order: not the headers' and footers'. */
function headingsIn(root: HTMLElement, styles: Map<string, number>, own: Map<string, number>): Heading[] {
  if (!styles.size && !own.size) return [];
  const nameOf = counted();
  return [...root.querySelectorAll<HTMLElement>("section.docx > article p:not([data-continued])")].flatMap((at) => {
    // A note's number stands in the words drawn and not in the file's.
    const said = own.size ? own.get(nameOf([...at.childNodes].map((part) => (part instanceof Element && part.querySelector("sup") ? "" : part.textContent)).join(""))) : undefined;
    const level = said !== undefined ? (said < 9 ? said : undefined) : [...at.classList].map((name) => styles.get(name)).find((one) => one !== undefined);
    // What is only suggested isn't there where the document is read without it.
    const shown = root.matches(".changes-rejected") && at.querySelector("ins") ? at.cloneNode(true) as HTMLElement : at;
    if (shown !== at) shown.querySelectorAll("ins").forEach((put) => put.remove());
    const words = shown.textContent?.replace(/\s+/gu, " ").trim() ?? "";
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
  /** View › Comments' ways of showing the file's suggestions and comments beside the pages (ReadingMargin.tsx). */
  comments: Line[];
  /** What is drawn in the stage beside the document read. */
  node: ReactNode;
};

export function useReadingDoc({ on, bytes, plain = false }: { on: boolean; bytes: () => Uint8Array | null; /** Its suggestions and comments aren't shown (editorModes.tsx). */ plain?: boolean }): ReadingDoc {
  const kept = keptView("docx");
  const [outlined, toggleOutline] = useBesidePage("docx", on);
  const [printLayout, setPrintLayout] = useState(kept.printLayout ?? true);
  const [marks, setMarks] = useState(kept.marks ?? false);
  // 100, or the page as wide as the room: a document read opens at 100%.
  const [zoom, setZoom] = useState<number | "fit">(100);
  const [levels, setLevels] = useState<{ styles: Map<string, number>; own: Map<string, number> } | null>(null);
  // None said before the pages are drawn and their headings read: a large document's take a while.
  const [listed, setHeadings] = useState<Heading[] | null>(null);
  const headings = listed ?? noHeadings;
  const [current, setCurrent] = useState(0);
  const [stage, setStage] = useState<HTMLElement | null>(null);
  // The heading gone to from the outline, read while it is in view: the end of the file can't come to the top.
  const picked = useRef<number | null>(null);
  // What the lines read when the menu draws them.
  const state = useRef({ outlined, printLayout, marks, zoom });
  state.current = { outlined, printLayout, marks, zoom };
  // The document as the light view has drawn it, once it has: the page may start reading before it is drawn.
  const [drawn, setDrawn] = useState<HTMLElement | null>(null);
  const margin = useReadingMargin({ root: plain ? null : drawn, bytes });
  const stand = useRef(margin.stand);
  stand.current = margin.stand;
  useEffect(() => setStage(on ? document.querySelector<HTMLElement>(".office-stage") : null), [on]);
  useEffect(() => {
    const stage = on ? document.querySelector<HTMLElement>(".office-stage") : null;
    if (!stage) return setDrawn(null);
    const look = () => {
      const root = place();
      setDrawn(root?.querySelector("section.docx") ? root : null);
    };
    const drawing = new MutationObserver(look);
    drawing.observe(stage, { childList: true, subtree: true, attributes: true, attributeFilter: ["class"] });
    look();
    return () => drawing.disconnect();
  }, [on]);
  // As the person keeps them with their account, from another computer too.
  useEffect(() => {
    if (!on) return;
    void viewFromAccount().then(() => {
      const now = keptView("docx");
      setPrintLayout(now.printLayout ?? true);
      setMarks(now.marks ?? false);
    });
  }, [on]);
  useEffect(() => {
    const file = bytes();
    if (on && file) void Promise.all([headingStyles(file), ownLevels(file)]).then(([styles, own]) => setLevels({ styles, own }), () => setLevels({ styles: new Map(), own: new Map() }));
  }, [on, bytes]);
  // The headings, once the pages are drawn and again as they are drawn anew.
  useEffect(() => {
    const root = drawn;
    if (!root || !levels) return;
    const read = () => setHeadings(headingsIn(root, levels.styles, levels.own));
    const again = new MutationObserver(() => root.querySelector("section.docx") && read());
    again.observe(root, { childList: true });
    read();
    return () => again.disconnect();
  }, [drawn, levels]);
  // The page at its size, the sidebar beside it, the print layout and the marks: on the document drawn.
  useLayoutEffect(() => {
    const root = drawn;
    if (!root) return;
    root.classList.add("doc-read");
    root.classList.toggle("compact", !printLayout);
    root.classList.toggle("marks", marks);
    if (marks) boxSpaces(root);
    // The light view keeps the pages at their own size however narrow the window (light.js fitPages): the zoom is the
    // pages' box's, a size picked or Fit, and where it stands is pagePlace.ts's — in the middle of the window, or as
    // far right as it must be to clear the sidebar, open or folded, the window scrolling sideways to it.
    root.dataset.fit = "down";
    window.dispatchEvent(new Event("resize"));
    const wrapper = root.querySelector<HTMLElement>(".docx-wrapper");
    const room = () => {
      const pages = [...root.querySelectorAll<HTMLElement>("section.docx")];
      if (!wrapper || !pages.length) return;
      const placed = placeRead(root.clientWidth, Math.max(...pages.map((page) => page.offsetWidth)), sideOf(outlined), zoom, margin.beside);
      wrapper.style.setProperty("zoom", String(placed.zoom));
      wrapper.style.setProperty("margin-inline-start", `${placed.left / placed.zoom}px`);
      stand.current();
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
  }, [drawn, outlined, printLayout, marks, zoom, headings, margin.beside]);
  // The heading read is the last one above the top of the view.
  useEffect(() => {
    const root = drawn;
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
  }, [drawn, headings]);
  // Scrolled sideways to a page wider than the window, the sidebar, open or folded, goes with it, off the window's edge
  // (outline-pane.css --outline-x); scrolled down, it stays.
  useEffect(() => {
    const root = drawn;
    if (!root || !stage) return;
    const along = () => stage.style.setProperty("--outline-x", `${-Math.abs(root.scrollLeft)}px`);
    root.addEventListener("scroll", along, { passive: true });
    along();
    return () => {
      root.removeEventListener("scroll", along);
      stage.style.removeProperty("--outline-x");
    };
  }, [drawn, stage]);
  // Only the document scrolls to it, the heading at the top of the view.
  const go = useCallback((index: number) => {
    const [root, heading] = [place(), headings[index]?.at];
    setCurrent(index);
    picked.current = index;
    if (root && heading) root.scrollTo({ top: root.scrollTop + heading.getBoundingClientRect().top - root.getBoundingClientRect().top - 16 });
  }, [headings]);
  const lines = useMemo(() => ({
    // No tick, the line saying what it will do — fold the sidebar shown, unfold it folded.
    outline: { label: "menu.outline", textAt: () => t(state.current.outlined ? "menu.outline" : "menu.outlineExpand"), keys: twoPresses("A", "H"), do: toggleOutline } as Line,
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
    ? <>{createPortal(<OutlinePane shown={outlined} headings={listed ?? undefined} current={current} onGo={go} onToggle={toggleOutline} />, stage)}{margin.node}</>
    : null;
  return { ...lines, comments: margin.lines, node };
}
