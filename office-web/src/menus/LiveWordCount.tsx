// Tools › Word count's 'Display word count while typing': a card at the foot of
// the page, on its start side, with the document's words — counted again a
// moment after each key or press, not as each is drawn —, or those of what is
// chosen while something is. Its list has the pages and the characters too,
// each of what is chosen of all there is, and puts the card away. Kept on or
// off for the person in this browser.
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { aside, together, type Control } from "../engineCalls";
import { formatNumber, t, type MessageKey } from "../i18n";
import { Lines } from "./Lines";
import type { Do, Here, Line, Page } from "./types";
import "./live-count.css";

const keptAt = "leafen:office:word-count-live";
const watching = new Set<() => void>();

export function liveCountOn(): boolean {
  try {
    return window.localStorage.getItem(keptAt) === "1";
  } catch {
    return false;
  }
}

export function setLiveCount(on: boolean): void {
  try {
    window.localStorage.setItem(keptAt, on ? "1" : "0");
  } catch {
    // A browser that keeps nothing has it for this page only.
  }
  watching.forEach((told) => told());
}

/** What is counted, by the engine's names, in their order. */
const counts = ["pages", "words", "charactersWithSpaces", "characters"] as const;
export type Counts = Record<(typeof counts)[number], number>;
const said: Record<(typeof counts)[number], MessageKey> = {
  pages: "count.pagesLive", words: "count.wordsLive", charactersWithSpaces: "count.lettersLive", characters: "count.lettersOnlyLive",
};

/** How long after a key or a press the words are counted again. */
const settles = 400;

/** What the engine counts now: what is chosen while something is, else the whole document. */
async function countNow(control: Control): Promise<{ counted: Counts; some: boolean } | null> {
  const [counted, at] = (await together(control, [["review.wordCount"], ["document.selection"]])) as [Counts | undefined, { anchor?: unknown; focus?: unknown } | undefined];
  return counted ? { counted, some: JSON.stringify(at?.anchor) !== JSON.stringify(at?.focus) } : null;
}
/** The whole document's counts, and those of what is chosen in it. */
export async function countBoth(control: Control): Promise<{ all: Counts; chosen: Counts | null } | null> {
  const now = await countNow(control);
  if (!now?.some) return now && { all: now.counted, chosen: null };
  const [[, all] = []] = await aside(control, [[["caret.docStart"], ["review.wordCount"]]]);
  return { all: (all as Counts | null) ?? now.counted, chosen: now.counted };
}

export function LiveWordCount({ control, here, page, onDo }: { control: Control; here: Here; page: Page; onDo: (act: Do) => void }) {
  const on = useSyncExternalStore((told) => (watching.add(told), () => watching.delete(told)), liveCountOn);
  // While something is chosen the engine counts that alone: what the whole came to stands as it was counted last, as no one writes meanwhile.
  const [{ all, chosen }, setCounted] = useState<{ all: Counts | null; chosen: Counts | null }>({ all: null, chosen: null });
  const [shown, setShown] = useState<(typeof counts)[number]>("words");
  const [open, setOpen] = useState<{ start: number; top: number } | null>(null);
  const card = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!on) return setCounted({ all: null, chosen: null });
    let live = true;
    let timer = 0;
    const count = () => void countNow(control).then((now) => {
      if (live && now) setCounted((was) => (now.some ? { ...was, chosen: now.counted } : { all: now.counted, chosen: null }));
    }, () => undefined);
    const soon = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(count, settles);
    };
    count();
    window.addEventListener("keyup", soon, true);
    window.addEventListener("pointerup", soon, true);
    return () => {
      live = false;
      window.clearTimeout(timer);
      window.removeEventListener("keyup", soon, true);
      window.removeEventListener("pointerup", soon, true);
    };
  }, [on, control]);
  const now = chosen ?? all;
  if (!on || !now) return null;
  const lines: Line[] = [
    ...counts.map((what): Line => {
      const bold = formatNumber(now[what]);
      // What is chosen counts as its number of the whole's.
      return { label: "menu.item", text: t(said[what], { count: (all ?? now)[what], countAs: chosen && all ? `${bold}/${formatNumber(all[what])}` : bold }), strong: () => bold, do: () => setShown(what) };
    }),
    { label: "count.hide", do: () => setLiveCount(false) },
  ];
  const [before, after] = t(said[shown], { count: now[shown], countAs: "\n" }).split("\n");
  return (
    <div className="live-count">
      <button ref={card} type="button" aria-haspopup="menu" aria-expanded={Boolean(open)} onPointerDown={(event) => event.preventDefault()}
        onClick={() => {
          const at = card.current?.getBoundingClientRect();
          setOpen(open || !at ? null : { start: sidesOf(at).start, top: at.top });
        }}>
        <span role="status">{before}<b>{formatNumber(now[shown])}</b>{after}</span>
        <svg width="10" height="5" viewBox="0 0 10 5" aria-hidden><path d="M0 0h10L5 5z" fill="currentColor" /></svg>
      </button>
      {open && <Lines lines={lines} here={here} page={page} at={open} label={t("tools.wordCount")} onDo={(act) => (setOpen(null), onDo(act))} onClose={() => setOpen(null)} />}
    </div>
  );
}
