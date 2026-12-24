// The preview's Find (⌘F): the words looked for, how many there are and
// which one is shown, the one before and the one after.
import { useCallback, useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { pagesOf, rangeAt, textNodes } from "./anchors";
import type { PdfDocument } from "./pdf";

/** Where words are in a text, whatever their letters' case: every one, so the count is the whole. */
function found(text: string, words: string): number[] {
  const all: number[] = [];
  const within = text.toLowerCase();
  const wanted = words.toLowerCase();
  // A letter whose small form is longer (İ) would shift every place after it.
  if (within.length !== text.length || !wanted) return all;
  for (let at = within.indexOf(wanted); at >= 0; at = within.indexOf(wanted, at + wanted.length)) all.push(at);
  return all;
}

/** The table a file is shown as, where it is one: each of its cells is found, and marked, whole. */
const tableIn = (root: HTMLElement | null) => root?.querySelector<HTMLElement>(".pv-sheet table, .pv-table") ?? null;

/** How many of a part's places are marked at once; the one shown always is, wherever it is. */
const MARKED_MOST = 5000;

type Match = { part: number; nth: number };

/**
 * A sheet as the light view gives it to find in (light-sheet.js's sheetRead): the cells that hold some words, in all
 * of it, though it is drawn only as far as it was scrolled; a cell where it is drawn; and one drawn now to be shown.
 */
type SheetRead = {
  find: (words: string) => { r: number; c: number; text: string }[];
  cell: (r: number, c: number) => HTMLElement | null;
  reach: (r: number, c: number) => HTMLElement | null;
};
const sheetOf = (root: HTMLElement | null) => (root?.querySelector(".pv-sheet .light") as { sheetRead?: SheetRead } | null)?.sheetRead ?? null;
type Marks = { set: (name: string, marks: unknown) => void; delete: (name: string) => void };
const marks = () => (CSS as unknown as { highlights?: Marks }).highlights;
const Marked = () => (window as unknown as { Highlight?: new (...ranges: Range[]) => unknown }).Highlight;

export function FindBar({ doc, pdf, drawn, starts, ask, onClose }: {
  doc: () => HTMLElement | null; pdf: PdfDocument | null; drawn: number;
  /** When words are looked for: as they are typed, or once asked — Enter, an arrow, ⌘G —, what was found before staying till then. */
  starts: "typed" | "asked";
  ask: { by: 1 | -1; times: number }; onClose: () => void;
}) {
  const [typed, setTyped] = useState("");
  const [asking, setAsking] = useState("");
  const words = starts === "typed" ? typed : asking;
  const [matches, setMatches] = useState<Match[]>([]);
  const [at, setAt] = useState(0);
  const texts = useRef<Map<number, string>>(new Map());
  // The sheet shown, another once its tab is pressed, and its cells that hold the words.
  const sheet = sheetOf(doc());
  const cells = useRef<{ r: number; c: number; text: string }[]>([]);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, []);
  useEffect(() => () => (marks()?.delete("pv-find"), marks()?.delete("pv-found")), []);
  /** The parts looked in: a document's pages, its one text, or a sheet's cells — each its own, not its heads; those drawn, of a sheet that can't say the rest. */
  const home = useRef(doc);
  home.current = doc;
  const parts = useCallback((): HTMLElement[] => {
    const root = home.current();
    if (!root) return [];
    const table = tableIn(root);
    if (table) return [...table.querySelectorAll<HTMLElement>("td")].filter((cell) => cell.textContent);
    const text = root.querySelector<HTMLElement>("[data-text]");
    return text ? [text] : pagesOf(root);
  }, []);
  useEffect(() => {
    texts.current = new Map();
  }, [pdf]);
  // Looked for anew as more is drawn, the one shown staying (gone: the one brought into view): a sheet says all of it at once.
  const gone = useRef(-1);
  const looked = useRef<{ words: string; pdf: PdfDocument | null; sheet: SheetRead | null } | null>(null);
  useEffect(() => {
    const before = looked.current;
    const same = before !== null && before.words === words && before.pdf === pdf && before.sheet === sheet;
    if (same && sheet) return;
    let live = true;
    const timer = window.setTimeout(async () => {
      const all: Match[] = [];
      if (words.trim()) {
        if (sheet) cells.current = sheet.find(words);
        const drawnParts = pdf || sheet ? [] : parts();
        const count = pdf ? pdf.numPages : sheet ? cells.current.length : drawnParts.length;
        const whole = sheet !== null || tableIn(home.current()) !== null;
        for (let part = 0; part < count && live; part++) {
          let text = sheet ? cells.current[part].text : texts.current.get(part);
          if (text === undefined) {
            text = pdf ? (await (await pdf.getPage(part + 1)).getTextContent()).items.map((item) => item.str ?? "").join("") : (drawnParts[part].textContent ?? "");
            if (pdf) texts.current.set(part, text);
          }
          found(text, words).forEach((_, nth) => (nth === 0 || !whole) && all.push({ part, nth }));
        }
      }
      if (!live) return;
      looked.current = { words, pdf, sheet };
      if (!same) gone.current = -1;
      setMatches(all);
      setAt((now) => (same ? Math.min(now, Math.max(0, all.length - 1)) : 0));
    }, starts === "asked" && !same ? 0 : 200);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [words, pdf, parts, sheet, drawn, starts]);
  // A sheet draws more of itself as it is scrolled: the cells found among what it drew are marked then.
  const [scrolled, setScrolled] = useState(0);
  useEffect(() => {
    const grid = sheet ? home.current()?.querySelector<HTMLElement>(".pv-sheet .grid") : null;
    if (!grid || !words.trim()) return;
    let frame = 0;
    const moved = () => (window.cancelAnimationFrame(frame), (frame = window.requestAnimationFrame(() => setScrolled((now) => now + 1))));
    grid.addEventListener("scroll", moved, { passive: true });
    return () => (window.cancelAnimationFrame(frame), grid.removeEventListener("scroll", moved));
  }, [sheet, words]);
  // Marks the words on the parts drawn, and brings the one shown into view.
  const shown = matches[at];
  const painted = useRef<HTMLElement[]>([]);
  useEffect(() => () => painted.current.forEach((cell) => cell.classList.remove("pv-cell-found", "pv-cell-now")), []);
  useEffect(() => {
    const marked = marks();
    const Highlight = Marked();
    // What was found for other words, or on another sheet, isn't marked while these are looked for.
    if (!marked || !Highlight || looked.current?.words !== words || looked.current.sheet !== sheet) return;
    const ranges: Range[] = [];
    let current: Range | null = null;
    const held = new Set(matches.map((match) => match.part));
    // Of a sheet the cells found that are drawn, and the one shown, drawn now where the sheet wasn't scrolled to it yet.
    const drawnParts = sheet
      ? matches.length ? cells.current.map(({ r, c }, index) => (index === shown?.part ? sheet.reach(r, c) : sheet.cell(r, c))) : []
      : parts();
    const whole = sheet !== null || tableIn(home.current()) !== null;
    painted.current.forEach((cell) => cell.classList.remove("pv-cell-found", "pv-cell-now"));
    painted.current = [];
    drawnParts.forEach((part, index) => {
      if (!part || !held.has(index) || ranges.length >= MARKED_MOST && index !== shown?.part) return;
      if (whole) {
        part.classList.add(index === shown?.part ? "pv-cell-now" : "pv-cell-found");
        painted.current.push(part);
        if (index === shown?.part) (current = document.createRange()).selectNodeContents(part);
        return;
      }
      const holder = part.querySelector<HTMLElement>(".pv-words") ?? part;
      if (!holder.textContent) return;
      const nodes = textNodes(holder);
      found(holder.textContent, words).forEach((start, nth) => {
        const isShown = shown?.part === index && shown.nth === nth;
        if (nth >= MARKED_MOST && !isShown) return;
        const range = rangeAt(holder, start, words.length, nodes);
        if (!range) return;
        if (isShown) current = range;
        else ranges.push(range);
      });
    });
    marked.set("pv-find", new Highlight(...ranges));
    marked.set("pv-found", new Highlight(...(current && !whole ? [current] : [])));
    if (gone.current === at || !shown) return;
    // One on a page not drawn yet (a Hangul file's, whose words it holds unseen meanwhile) has no place yet: its page
    // is brought into view, and drawn there, the words are brought where they are.
    if (current && (current as Range).getClientRects().length) {
      gone.current = at;
      const box = (current as Range).getBoundingClientRect();
      // What scrolls it: the page's stage, or the box nearest round it that scrolls itself (a sheet's grid).
      let stage: Element | null | undefined = (current as Range).startContainer.parentElement;
      while (stage && !stage.classList.contains("pv-stage") && !(stage.scrollHeight > stage.clientHeight && /auto|scroll/.test(getComputedStyle(stage).overflowY))) stage = stage.parentElement;
      stage ??= home.current()?.closest(".pv-stage");
      const room = stage?.getBoundingClientRect();
      if (stage && room) {
        // What is measured on the screen, scrolled in the box's own pixels: a zoomed preview's are larger.
        const scale = room.height / ((stage as HTMLElement).offsetHeight || room.height) || 1;
        stage.scrollBy({
          top: (box.top < room.top + 20 || box.bottom > room.bottom - 20 ? box.top - room.top - room.height / 3 : 0) / scale,
          left: (box.left < room.left + 20 || box.right > room.right - 20 ? box.left - room.left - room.width / 3 : 0) / scale,
        });
      }
    } else parts()[shown.part]?.scrollIntoView({ block: "start" });
  }, [matches, at, words, drawn, shown, parts, sheet, scrolled]);
  // On to the next, or, where they are looked for once asked, to the first of other words typed since.
  const step = useCallback((by: 1 | -1) => {
    if (starts === "asked" && typed !== asking) return setAsking(typed);
    setAt((now) => (matches.length ? (now + by + matches.length) % matches.length : 0));
  }, [matches.length, starts, typed, asking]);
  const asked = useRef(ask.times);
  useEffect(() => {
    if (ask.times === asked.current) return;
    asked.current = ask.times;
    step(ask.by);
  }, [ask, step]);
  const idle = !matches.length && (starts === "typed" || typed === asking);
  return (
    <div className="pv-find" role="search">
      <label className="pv-find-field">
        <input
          ref={field}
          value={typed}
          placeholder={t("preview.findPlaceholder")}
          aria-label={t("preview.findPlaceholder")}
          onChange={(event) => setTyped(event.target.value)}
          onKeyDown={(event) => {
            event.stopPropagation();
            // The Enter or Escape that ends a syllable being composed is the input method's.
            if (event.nativeEvent.isComposing || event.keyCode === 229) return;
            if (event.key === "Enter") step(event.shiftKey ? -1 : 1);
            if (event.key === "Escape") onClose();
            if ((event.metaKey || event.ctrlKey) && event.code === "KeyG") (event.preventDefault(), event.currentTarget.select(), step(event.shiftKey ? -1 : 1));
            if ((event.metaKey || event.ctrlKey) && event.code === "KeyF") (event.preventDefault(), event.currentTarget.select());
          }}
        />
        <span aria-live="polite">{words.trim() ? t("preview.findCount", { at: matches.length ? at + 1 : 0, count: matches.length }) : ""}</span>
      </label>
      <button className="icon-button small on-dark" aria-label={t("preview.findPrevious")} disabled={idle} onClick={() => step(-1)}>
        <Icon name="up" size={18} />
      </button>
      <button className="icon-button small on-dark" aria-label={t("preview.findNext")} disabled={idle} onClick={() => step(1)}>
        <Icon name="down" size={18} />
      </button>
      <button className="icon-button small on-dark" aria-label={t("preview.close")} onClick={onClose}>
        <Icon name="close" size={18} />
      </button>
    </div>
  );
}
