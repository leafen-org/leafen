import { useEditTimeKnownHere } from "@/lib/pageEditedHere";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { requestPageUndo } from "@/components/editor/pageUndo";
import { pageWordsReplaceable, replacePageWords } from "@/components/editor/pageWordsReplace";
import { useOptionalProductToast } from "@/lib/productToast";
import { joinSentences } from "@/lib/sentenceGap";
import {
  type KeyboardEvent as ReactKeyboardEvent,
  type RefObject,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { bringRangeToMiddle, bringToMiddle } from "@/lib/bringToMiddle";
import { letMarksPaint } from "@/lib/markedWords";
import { pageFindTextRanges } from "@/lib/pageFindText";
import { pageTextRuns, runRange } from "@/lib/pageFindRuns";
import { pageFindSourceOf, pageFindSourcesIn } from "@/lib/pageFindSources";
import { ArrowDown, ArrowUp, RepeatIcon, Search, X } from "@/icons/leafen";
import styles from "./PageView.module.css";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { fieldEnter, fieldEscape, imeComposing } from "@/lib/fieldKeyBoundary";
import { floatHost, usePageFloat } from "@/lib/pageFloats";
import { afterNextPaint, inSlices } from "@/lib/afterPress";

// Drawn by app/pageFind.css, there from the start.
const FIND_MATCH_HIGHLIGHT = "leafen-page-find-match";
const FIND_ACTIVE_HIGHLIGHT = "leafen-page-find-active";

type HighlightRegistry = {
  set: (name: string, highlight: unknown) => void;
  delete: (name: string) => void;
};

type HighlightApi = {
  Highlight: new (...ranges: AbstractRange[]) => unknown;
  registry: HighlightRegistry;
};

// A match drawn on the page, or one a part of the page found in its data
// (drawn only once revealed). A match in the page's text is a fixed range
// (StaticRange): the browser follows each live Range through every change of
// the page, and a short word's thousands of matches on a long page made each
// line taken out pay for all of them (2026-12-06: a toggle of 3,000 lines
// closed in 2 s after a find, 0.2 s without).
type FindMatch = {
  range(): AbstractRange | null;
  reveal?(): void;
};

/** A live range over a match, to measure it where it is drawn now; null when its text has changed under it. */
function measurable(range: AbstractRange) {
  if (range instanceof Range) return range;
  try {
    const live = document.createRange();
    live.setStart(range.startContainer, range.startOffset);
    live.setEnd(range.endContainer, range.endOffset);
    return live;
  } catch {
    return null;
  }
}

export function selectedTextForPageFind(root: HTMLElement | null) {
  if (!root || typeof window === "undefined") return "";
  const selection = window.getSelection();
  if (!selection || selection.isCollapsed || selection.rangeCount === 0) return "";

  const ranges = Array.from({ length: selection.rangeCount }, (_, index) => selection.getRangeAt(index));
  if (!ranges.some((range) => range.intersectsNode(root))) return "";

  return selection
    .toString()
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 140);
}

function pageFindApi(): HighlightApi | null {
  if (typeof window === "undefined" || typeof CSS === "undefined") return null;
  const registry = (CSS as unknown as { highlights?: HighlightRegistry }).highlights;
  const Highlight = (window as unknown as { Highlight?: new (...ranges: AbstractRange[]) => unknown }).Highlight;
  return registry && Highlight ? { registry, Highlight } : null;
}

function clearPageFindHighlights() {
  const api = pageFindApi();
  api?.registry.delete(FIND_MATCH_HIGHLIGHT);
  api?.registry.delete(FIND_ACTIVE_HIGHLIGHT);
  letMarksPaint(FIND_MATCH_HIGHLIGHT, []);
}

// The page's matches in order: its drawn text, and in their places the
// matches of the parts found from their data — walked a few milliseconds at
// a time (inSlices), so what is typed meanwhile is taken at once and calls
// the walk off (a page of 30,000 lines all matching took 0.6 s at CPU ×2,
// 2026-12-08). Null when `signal` called it off.
async function pageFindMatches(root: HTMLElement, query: string, signal: AbortSignal): Promise<FindMatch[] | null> {
  const matches: FindMatch[] = [];
  const sources = pageFindSourcesIn(root);
  let nextSource = 0;
  const takeSourcesBefore = (node: Node | null) => {
    while (nextSource < sources.length && (!node
      || sources[nextSource].compareDocumentPosition(node) & Node.DOCUMENT_POSITION_FOLLOWING)) {
      for (const match of pageFindSourceOf(sources[nextSource])?.find(query) ?? []) matches.push(match);
      nextSource += 1;
    }
  };

  const walked = await inSlices(pageTextRuns(root), (run) => {
    takeSourcesBefore(run.parts[0].node);
    for (const match of pageFindTextRanges(run.text, query)) {
      const range = runRange(run, match.start, match.end);
      matches.push({ range: () => range });
    }
  }, { signal });
  if (!walked) return null;
  takeSourcesBefore(null);

  return matches;
}

function applyPageFindHighlights(matches: FindMatch[], activeIndex: number) {
  const api = pageFindApi();
  if (!api) return;
  api.registry.delete(FIND_MATCH_HIGHLIGHT);
  api.registry.delete(FIND_ACTIVE_HIGHLIGHT);
  const drawn = matches.map((match) => match.range()).filter((range): range is AbstractRange => range !== null);
  letMarksPaint(FIND_MATCH_HIGHLIGHT, drawn);
  if (drawn.length === 0) return;
  api.registry.set(FIND_MATCH_HIGHLIGHT, new api.Highlight(...drawn));
  const active = matches[activeIndex]?.range();
  if (active) {
    api.registry.set(FIND_ACTIVE_HIGHLIGHT, new api.Highlight(active));
  }
}

export function PageFindBar({
  focusTick,
  initialQuery = "",
  onClose,
  open,
  pageId,
  revision,
  rootRef,
}: {
  focusTick: number;
  initialQuery?: string;
  onClose: () => void;
  open: boolean;
  pageId: string;
  revision: string;
  rootRef: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation(["pageFindBar", "rowMenu"]);
  const inputRef = useRef<HTMLInputElement>(null);
  // Drawn in the page area itself (its page not drawn yet as it opened), it
  // holds the area in the window's stacking meanwhile, as other floats do.
  const barRef = useRef<HTMLDivElement>(null);
  usePageFloat(barRef, open);
  const [query, setQuery] = useState("");
  const [matches, setMatches] = useState<FindMatch[]>([]);
  const [activeIndex, setActiveIndex] = useState(-1);
  const normalizedQuery = query.trim();
  // The words put in a match's place, in a row under the find's that its button opens.
  const [replacing, setReplacing] = useState(false), [replacement, setReplacement] = useState("");
  const replaceRef = useRef<HTMLInputElement>(null);
  const toast = useOptionalProductToast();
  // Which match is next once the page is walked again after one was replaced, and what walks it.
  const [replaced, setReplaced] = useState(0), nextIndex = useRef<number | null>(null);
  // Whether the page takes any of them: asked of its editor as the matches change.
  const [takes, setTakes] = useState(false);
  const replaceableAt = useCallback((match: FindMatch | undefined) => {
    const range = match?.range();
    return Boolean(range && pageWordsReplaceable(pageId, [range]));
  }, [pageId]);
  // An edit made here, which the page's own revision doesn't show, finds again too (lib/pageEditedHere.ts).
  const editedHere = useEditTimeKnownHere(open ? pageId : "");

  const step = useCallback((delta: number) => {
    setActiveIndex((current) => {
      if (matches.length === 0) return -1;
      const base = current < 0 ? 0 : current;
      return (base + delta + matches.length) % matches.length;
    });
  }, [matches.length]);

  useEffect(() => {
    if (!open) return;
    const seededQuery = initialQuery.trim();
    if (seededQuery) setQuery(seededQuery);
    setReplacing(false);
    // Its words chosen once drawn, what is typed from the press going in (focusOpenedField).
    return focusOpenedField(() => inputRef.current, { select: true, scroll: false, from: 2 });
  }, [focusTick, initialQuery, open]);

  useEffect(() => {
    if (!open || !normalizedQuery) {
      clearPageFindHighlights();
      const frame = window.requestAnimationFrame(() => {
        setMatches([]);
        setActiveIndex(-1);
      });
      return () => window.cancelAnimationFrame(frame);
    }
    // The bar is drawn first — opened with words chosen, or as a word is
    // typed — and the page walked after.
    const walking = new AbortController();
    afterNextPaint(() => {
      const root = rootRef.current;
      void (root ? pageFindMatches(root, normalizedQuery, walking.signal) : Promise.resolve([])).then((nextMatches) => {
        if (!nextMatches || walking.signal.aborted) return;
        setMatches(nextMatches);
        const next = nextIndex.current ?? 0;
        nextIndex.current = null;
        setActiveIndex(nextMatches.length ? next % nextMatches.length : -1);
      });
    }, walking.signal);
    return () => walking.abort();
  }, [editedHere, normalizedQuery, open, pageId, replaced, revision, rootRef]);

  useEffect(() => {
    if (!open || !replacing) return;
    setTakes(matches.some(replaceableAt));
  }, [matches, open, replaceableAt, replacing]);

  useEffect(() => {
    if (!open) {
      clearPageFindHighlights();
      return;
    }
    applyPageFindHighlights(matches, activeIndex);
    // A part found from its data marks its matches as it draws them.
    let frame = 0;
    const redraw = new MutationObserver(() => {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(() => applyPageFindHighlights(matches, activeIndex));
    });
    const root = rootRef.current;
    for (const source of root && matches.length ? pageFindSourcesIn(root) : []) {
      redraw.observe(source, { childList: true, subtree: true });
    }
    return () => {
      redraw.disconnect();
      window.cancelAnimationFrame(frame);
      clearPageFindHighlights();
    };
  }, [activeIndex, matches, open, rootRef]);

  useEffect(() => {
    if (!open || activeIndex < 0) return;
    const match = matches[activeIndex];
    if (!match) return;
    // A match found from data is drawn first, then brought to the middle by
    // its own element: its block may be a long list that would carry it out of
    // the drawn rows.
    const { reveal } = match;
    if (reveal) return bringToMiddle(() => match.range()?.startContainer.parentElement ?? null, () => reveal());
    let stop = () => undefined as void;
    const frame = window.requestAnimationFrame(() => {
      const found = match.range();
      const range = found && measurable(found);
      if (!range) return;
      applyPageFindHighlights(matches, activeIndex);
      stop = bringRangeToMiddle(range);
    });
    return () => {
      window.cancelAnimationFrame(frame);
      stop();
    };
  }, [activeIndex, matches, open]);

  useEffect(() => clearPageFindHighlights, []);

  if (!open) return null;

  // The match shown now takes the words and the next one is shown, past any the new words make; one that takes none, as
  // the title's, leads to the next that does.
  function replaceOne() {
    const range = matches[activeIndex]?.range();
    if (!range) return;
    if (!replacePageWords(pageId, [range], replacement)) {
      const next = matches.map((_, away) => (activeIndex + away) % matches.length).find((index) => replaceableAt(matches[index]));
      if (next !== undefined) setActiveIndex(next);
      return;
    }
    nextIndex.current = activeIndex + pageFindTextRanges(replacement, normalizedQuery).length;
    setReplaced((count) => count + 1);
  }

  // Every one the page's text holds takes them, one step of its ⌘Z; the bar closes and the notice takes them back.
  function replaceAll() {
    const count = replacePageWords(pageId, matches.flatMap((match) => match.range() ?? []), replacement);
    if (!count) return;
    const left = matches.length - count;
    onClose();
    toast?.notify(joinSentences([t("replaced", { count }), left > 0 && t("replacedLeft", { count: left })]), "success",
      { label: t("rowMenu:actions.undo"), onClick: () => { requestPageUndo(pageId); } });
  }

  function onFindBarKeyDown(e: ReactKeyboardEvent<HTMLElement>) {
    if (e.defaultPrevented) return;
    if (fieldEscape(e)) {
      e.preventDefault();
      onClose();
      return;
    }

    const key = chordLetter(e);
    const mod = primaryModifier(e);
    const repeatShortcut =
      (mod && !e.altKey && key === "g") ||
      (!mod && !e.altKey && e.key === "F3");
    if (!repeatShortcut) return;

    e.preventDefault();
    step(e.shiftKey ? -1 : 1);
  }

  const countLabel = normalizedQuery ? `${activeIndex >= 0 ? activeIndex + 1 : 0}/${matches.length}` : "0/0";

  // It stands at the window's corner, over the sidebar of a narrow window and
  // over the panel docked beside the page: drawn on the body for a page in the
  // page area, which then keeps its own stacking as it opens and closes
  // (pageFloats.ts floatHost).
  const host = floatHost(rootRef.current);
  const bar = (
    <div
      ref={barRef}
      className={styles.findBar}
      role="dialog"
      aria-label={t("dialog.label")}
      data-page-find-exclude
      onKeyDown={onFindBarKeyDown}
    >
      <div className={styles.findInputWrap}>
        <Search size="small" aria-hidden="true" />
        <input
          ref={inputRef}
          value={query}
          aria-label={t("dialog.label")}
          aria-keyshortcuts="Enter Shift+Enter Meta+G Control+G F3"
          placeholder={t("input.placeholder")}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (imeComposing(e)) return;
            if (fieldEnter(e)) {
              e.preventDefault();
              step(e.shiftKey ? -1 : 1);
            }
          }}
        />
      </div>
      <span className={styles.findCount} aria-live="polite">
        {countLabel}
      </span>
      <button
        type="button"
        className={styles.findButton}
        onClick={() => step(-1)}
        disabled={matches.length === 0}
        aria-label={t("actions.previous")}
      >
        <ArrowUp size="small" />
      </button>
      <button
        type="button"
        className={styles.findButton}
        onClick={() => step(1)}
        disabled={matches.length === 0}
        aria-label={t("actions.next")}
      >
        <ArrowDown size="small" />
      </button>
      <button type="button" className={styles.findButton} aria-label={t("actions.replace")} title={t("actions.replace")} aria-expanded={replacing}
        onClick={() => { setReplacing(!replacing); if (!replacing) focusOpenedField(() => replaceRef.current, { select: true, scroll: false }); else inputRef.current?.focus(); }}>
        <RepeatIcon size="small" />
      </button>
      <button type="button" className={styles.findButton} onClick={onClose} aria-label={t("actions.close")}>
        <X size="small" />
      </button>
      {replacing ? <div className={styles.findReplace}>
        <input ref={replaceRef} value={replacement} aria-label={t("input.replacement")} placeholder={t("input.replacement")}
          onChange={(e) => setReplacement(e.target.value)}
          onKeyDown={(e) => {
            if (!fieldEnter(e)) return;
            e.preventDefault();
            replaceOne();
          }} />
        <div className={styles.findActions}>
          {matches.length > 0 && !takes ? <span className={styles.findNote}>{t("replaceNone")}</span> : null}
          <button type="button" className={styles.findAction} disabled={!takes} onClick={replaceAll}>{t("actions.replaceAll")}</button>
          <button type="button" className={`${styles.findAction} ${styles.findActionMain}`} disabled={!takes} onClick={replaceOne}>
            {t("actions.replaceOne")}<span aria-hidden="true">↵</span></button>
        </div>
      </div> : null}
    </div>
  );
  return host ? createPortal(bar, host) : bar;
}
