// The suggestions and comments of a document only read, beside its pages: a
// card each, at the line it is on — who made it, when, what it suggests or
// says, and that it came with the file — in the document's order, pushed down
// where the one above is still in the way; each suggestion in its maker's
// colour (docxMarks.ts) and each comment's words marked. View › Comments hides
// them, folds each to a round button at its line, or shows them whole: the page
// then stands to the left of its middle, room kept for them beside it. A card
// is chosen by pressing it, or the words it is on, or by going to it in Tools ›
// Review suggested edits (ReadingReview.tsx); nothing of it is changed, a
// viewer replying to none.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { EditIcon, PersonIcon } from "@leafen/shared-web/icons";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { changeGroups, commentRanges, markChanges, readMarks, type Marks } from "./docxMarks";
import { spokenBundle, t } from "./i18n";
import type { Line } from "./menus/types";
import { toastFor } from "./motion";
import "./reading-margin.css";

export type MarginWay = "hidden" | "minimized" | "expanded";
type Card = { key: string; author: string; date: string; body: ReactNode; change: boolean; anchor: () => DOMRect | null };

/** What is kept beside the page for the cards, past it: the page stands in the middle of the rest. */
export const besideRoom = 306;
/** From the page's edge to the cards, between two cards, and past a card at the window's edge. */
const gap = 26;
const between = 10;
const edge = 25;
/** A card's narrowest and widest, as wide as the room past the page leaves between them. */
const narrowest = 282;
const widest = 417;
/** A folded card's round button, and the room between two. */
const bubble = 32;
const bubbleBetween = 14;
const highlightName = "doc-comments";

/** The one chosen, by any part of the page: the review box going to a suggestion chooses its card. */
const choosing = new EventTarget();
export const chooseChange = (first: HTMLElement | null) => choosing.dispatchEvent(new CustomEvent("choose", { detail: first }));

/** When it was made, as a card says it: its time, and today, yesterday, a day before that, or its date. */
function when(iso: string, language: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const time = date.toLocaleTimeString(language, { hour: "numeric", minute: "2-digit" });
  const days = Math.round((new Date(date).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / 86_400_000);
  const said = days <= 0 && days >= -2 ? new Intl.RelativeTimeFormat(language, { numeric: "auto" }).format(days, "day") : "";
  const day = said && !/\d/u.test(said) ? said
    : date.toLocaleDateString(language, { month: "short", day: "numeric", ...(date.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }) });
  return `${time} ${day}`;
}

/** Words of a card's suggestion in quotes, slanted. */
const quoted = (words: string) => <i>{t("margin.quoted", { words })}</i>;

/** A suggestion's card words: what it puts in, takes out, or what it replaces with what. */
function suggested(parts: HTMLElement[], marks: Marks): ReactNode {
  const words = (kind: string) => parts.filter((part) => part.tagName.toLowerCase() === kind)
    .map((part) => marks.changes[Number(part.dataset.change)]?.text ?? part.textContent ?? "").join(parts[0]?.dataset.row ? " " : "");
  const [put, taken] = [words("ins"), words("del")];
  if (put && taken) {
    return <><b>{t("margin.replace")}</b> {sentencePlaces({ old: quoted(taken), new: quoted(put) }, (at) => t("margin.replaced", at))}</>;
  }
  return <><b>{t(put ? "margin.add" : "margin.delete")}</b> {quoted(put || taken)}</>;
}

/** `root` the document read once the light view has drawn it. */
export function useReadingMargin({ root: drawnRoot, bytes }: { root: HTMLElement | null; bytes: () => Uint8Array | null }) {
  const on = Boolean(drawnRoot);
  const language = spokenBundle() || "en";
  const [way, setWay] = useState<MarginWay>("expanded");
  const [marks, setMarks] = useState<Marks | null>(null);
  const [cards, setCards] = useState<Card[]>([]);
  const [chosen, setChosen] = useState<string | null>(null);
  const [told, setTold] = useState<{ at: number; was: MarginWay } | null>(null);
  const [holder, setHolder] = useState<HTMLElement | null>(null);
  const ranges = useRef<(Range | null)[]>([]);
  const groups = useRef<HTMLElement[][]>([]);
  const state = useRef({ way });
  state.current = { way };
  useEffect(() => {
    const file = on ? bytes() : null;
    if (file) void readMarks(file).then(setMarks, () => setMarks(null));
  }, [on, bytes]);
  // The cards of what is drawn, read again as the light view draws or cuts its pages anew.
  useEffect(() => {
    const root = marks ? drawnRoot : null;
    if (!root || !marks) return;
    const box = document.createElement("div");
    // Its words are the screen's, in a file's page that reads as the file does (read.ts asTheFileReads).
    Object.assign(box, { className: "doc-margin", dir: document.documentElement.dir });
    let asked = 0;
    const read = () => {
      if (!root.querySelector("section.docx")) return;
      if (!box.isConnected) root.append(box);
      markChanges(root, marks);
      groups.current = changeGroups(root);
      ranges.current = commentRanges(root, marks.comments);
      const made: Card[] = groups.current.map((parts, index) => ({
        key: `s${index}`, author: parts[0].dataset.author ?? "", change: true, body: suggested(parts, marks),
        date: marks.changes[Number(parts[0].dataset.change)]?.date ?? "", anchor: () => parts[0].getBoundingClientRect(),
      }));
      marks.comments.forEach((comment, index) => {
        const range = ranges.current[index];
        if (range) made.push({ key: `c${comment.id}`, author: comment.author, date: comment.date, body: comment.text, change: false, anchor: () => range.getBoundingClientRect() });
      });
      // In the order they stand: by their lines, and along a line.
      const where = (card: Card) => card.anchor() ?? new DOMRect();
      const order = (one: DOMRect, other: DOMRect) => (Math.abs(one.top - other.top) > 4 ? one.top - other.top : one.left - other.left);
      setCards(made.sort((one, other) => order(where(one), where(other))));
    };
    const again = () => (window.cancelAnimationFrame(asked), (asked = window.requestAnimationFrame(read)));
    const drawn = new MutationObserver((records) => records.some((record) => !box.contains(record.target)) && again());
    drawn.observe(root, { childList: true, subtree: true });
    setHolder(box);
    read();
    return () => {
      drawn.disconnect();
      window.cancelAnimationFrame(asked);
      box.remove();
      setHolder(null);
      setCards([]);
    };
  }, [drawnRoot, marks]);
  // Each comment's words marked while the comments show.
  useEffect(() => {
    const marked = "highlights" in CSS && typeof Highlight === "function";
    if (!marked || way === "hidden" || !cards.length) return;
    CSS.highlights.set(highlightName, new Highlight(...ranges.current.filter((range): range is Range => Boolean(range))));
    return () => void CSS.highlights.delete(highlightName);
  }, [way, cards]);
  // The cards at their lines, each below the one before, the one chosen at its own line and those before it above it.
  const stand = useCallback(() => {
    const root = drawnRoot;
    if (!root || !holder) return;
    const pages = [...root.querySelectorAll<HTMLElement>("section.docx")];
    const frame = root.getBoundingClientRect();
    const right = Math.max(0, ...pages.map((page) => page.getBoundingClientRect().right)) - frame.left + root.scrollLeft;
    const left = right + gap;
    const width = Math.min(widest, Math.max(narrowest, root.clientWidth - left - edge));
    const shown = [...holder.children] as HTMLElement[];
    const lines = cards.map((card) => (card.anchor()?.top ?? frame.top) - frame.top + root.scrollTop);
    const folded = state.current.way === "minimized";
    const height = (index: number) => (folded && cards[index].key !== chosen ? bubble : shown[index]?.offsetHeight ?? 0);
    const space = folded ? bubbleBetween : between;
    const tops: number[] = [];
    lines.forEach((line, index) => tops.push(index ? Math.max(line, tops[index - 1] + height(index - 1) + space) : line));
    const now = cards.findIndex((card) => card.key === chosen);
    if (now >= 0 && tops[now] > lines[now]) {
      tops[now] = lines[now];
      for (let index = now - 1; index >= 0; index -= 1) tops[index] = Math.min(tops[index], tops[index + 1] - height(index) - space);
      for (let index = now + 1; index < tops.length; index += 1) tops[index] = Math.max(lines[index], tops[index - 1] + height(index - 1) + space);
    }
    shown.forEach((card, index) => {
      card.style.insetBlockStart = `${tops[index] ?? 0}px`;
      card.style.left = `${left}px`;
      if (!card.classList.contains("margin-bubble")) card.style.inlineSize = `${width}px`;
    });
  }, [drawnRoot, holder, cards, chosen]);
  useLayoutEffect(stand, [stand, way]);
  // The words a card is on mark it chosen; pressing elsewhere in the page lets it go.
  useEffect(() => {
    const root = drawnRoot;
    if (!root) return;
    const pick = (first: HTMLElement | null) => {
      const index = first ? groups.current.findIndex((parts) => parts.includes(first)) : -1;
      setChosen(index >= 0 ? `s${index}` : null);
    };
    const pressed = (event: MouseEvent) => {
      if (holder?.contains(event.target as Node)) return;
      const change = (event.target as Element).closest?.<HTMLElement>("ins[data-change], del[data-change]");
      if (change) return pick(groups.current.find((parts) => parts.some((part) => part === change || part.dataset.change === change.dataset.change))?.[0] ?? null);
      const caret = document.caretRangeFromPoint?.(event.clientX, event.clientY);
      const index = caret ? ranges.current.findIndex((range) => range?.isPointInRange(caret.startContainer, caret.startOffset)) : -1;
      setChosen(index >= 0 && marks ? `c${marks.comments[index].id}` : null);
    };
    const chosenBy = (event: Event) => pick((event as CustomEvent<HTMLElement | null>).detail);
    root.addEventListener("click", pressed);
    choosing.addEventListener("choose", chosenBy);
    return () => (root.removeEventListener("click", pressed), choosing.removeEventListener("choose", chosenBy));
  }, [drawnRoot, holder, marks]);
  // The words of the suggestion chosen marked.
  useEffect(() => {
    const index = chosen?.startsWith("s") ? Number(chosen.slice(1)) : -1;
    const parts = groups.current[index] ?? [];
    for (const part of parts) part.classList.add("change-chosen");
    return () => parts.forEach((part) => part.classList.remove("change-chosen"));
  }, [chosen, cards]);
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const show = useCallback((next: MarginWay) => {
    const was = state.current.way;
    setWay(next);
    setTold(next === "hidden" && was !== "hidden" ? { at: Date.now(), was } : null);
  }, []);
  const lines = useMemo((): Line[] => [
    { label: "view.hideComments", keys: "Mod+Alt+Shift+J", on: () => state.current.way === "hidden", do: () => show("hidden") },
    { label: "view.minimizeComments", keys: "Mod+Alt+Shift+W Mod+Alt+Shift+M", on: () => state.current.way === "minimized", do: () => show("minimized") },
    { label: "menu.expandComments", keys: "Mod+Alt+Shift+W Mod+Alt+Shift+E", on: () => state.current.way === "expanded", do: () => show("expanded") },
  ], [show]);
  const drawnCards = way === "hidden" ? [] : cards.map((card) => {
    const folded = way === "minimized" && card.key !== chosen;
    const said = t(card.change ? "margin.suggestionBy" : "margin.commentBy", { name: card.author });
    if (folded) return (
      <button key={card.key} type="button" className="margin-bubble" aria-label={said} title={said} onClick={() => setChosen(card.key)}>
        {card.change ? <EditIcon size={18} /> : <PersonIcon size={18} />}
      </button>
    );
    return (
      <div key={card.key} className={`margin-card${card.key === chosen ? " chosen" : ""}`} role="group" aria-label={said} onClick={() => setChosen(card.key)}>
        <div className="margin-card-head">
          <span className="margin-avatar" aria-hidden="true"><PersonIcon size={20} /></span>
          <span className="margin-card-who"><b>{card.author}</b><span>{when(card.date, language)}</span></span>
        </div>
        <p data-own-words={card.change ? undefined : ""} className={card.change ? "margin-card-said suggestion" : "margin-card-said"}>{card.body}</p>
        <p className="margin-card-from">{t("margin.imported")}</p>
      </div>
    );
  });
  const node = (
    <>
      {holder && createPortal(drawnCards, holder)}
      {told && (
        <div key={told.at} className="toast mode-toast" role="status">
          {t("margin.hidden")}
          <button type="button" onClick={() => show(told.was)}>{t("menu.undo")}</button>
        </div>
      )}
    </>
  );
  return { way, lines, node, stand, beside: way !== "hidden" && cards.length > 0 ? besideRoom : 0 };
}

