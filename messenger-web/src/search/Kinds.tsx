// What kind of results a search shows — messages, direct messages, files,
// people, channels, canvases — with how many of each, as Slack's: a menu
// first among the filters, or, as the reader chose (표시 옵션 › 왼쪽
// 사이드바로 표시), a column at the results' left, kept for their next search.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import * as I from "../icons";
import { keep, useKept } from "../kept";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { Dropping } from "./Filters";

export type Tab = "messages" | "dms" | "files" | "people" | "channels" | "canvases";

export const tabWords: Record<Tab, Word> = {
  messages: "searchTabMessages", dms: "dms", files: "filesPill", people: "searchTabPeople", channels: "searchTabChannels", canvases: "canvases",
};
const TABS = Object.keys(tabWords) as Tab[];

/** A line as one kind of result is asked for. */
export const lineFor = (tab: Tab, line: string) => (tab === "dms" ? `${line} is:dm` : tab === "canvases" ? `${line} type:canvases` : line);

const SIDE = "search-kinds-side";

/** Whether the kinds stand in a column at the left. */
export const useKindsBeside = () => useKept(SIDE) === "yes";

// channels is null until the channels are read: asked for as the counts show (onCounting).
type Asked = { t: Words; tab: Tab; line: string; args: Record<string, string>; people: number; channels: number | null; onPick: (tab: Tab) => void; onCounting: () => void };

const COUNTED = ["messages", "dms", "files", "canvases"] as const;

/** How many there are of each kind, read as they are to be shown: those the
 * server searches in one call for them all. */
function useCounts({ line, args, people, channels, onCounting }: Asked): Record<Tab, string> {
  const [counts, setCounts] = useState<Partial<Record<Tab, string>>>({});
  const asked = JSON.stringify([line, args]);
  useEffect(onCounting, []);
  useEffect(() => {
    let alive = true;
    // quiet: the counts are only left off; the results below say why a search failed (useSearch.tsx).
    void callMethod("search.all", { query: line, kinds: "true", ...args }).then((answer) => {
      const found = answer.ok ? (answer.kinds as Record<string, { total?: number; total_more?: boolean }> | undefined) : undefined;
      if (alive && found)
        setCounts(Object.fromEntries(COUNTED.filter((one) => found[one]).map((one) => [one, `${(found[one]!.total ?? 0).toLocaleString()}${found[one]!.total_more ? "+" : ""}`])));
    });
    return () => {
      alive = false;
    };
  }, [asked]);
  return { messages: "", dms: "", files: "", canvases: "", ...counts, people: people.toLocaleString(), channels: channels === null ? "" : channels.toLocaleString() };
}

/** Where the kinds stand: the line of the menu, and of the column's ⋮. */
function Placing({ t, beside, onDone }: { t: Words; beside: boolean; onDone: () => void }) {
  const line = (words: Word, on: boolean, value: string | null) => (
    <button type="button" role="menuitemradio" aria-checked={on} onClick={() => (onDone(), keep(SIDE, value))}>
      <span className="m-menu-check">{on && <I.Check size={14} />}</span>
      <span>{t(words)}</span>
    </button>
  );
  return (
    <>
      <div className="m-quick-head">{t("searchShowOptions")}</div>
      {line("searchKindsBeside", beside, "yes")}
      {beside && line("searchKindsAbove", false, null)}
    </>
  );
}

function KindsMenu(props: Asked & { onDone: () => void }) {
  const { t, tab } = props;
  const counts = useCounts(props);
  return (
    <>
      {TABS.map((one) => (
        <button key={one} type="button" role="menuitemradio" aria-checked={tab === one} onClick={() => props.onPick(one)}>
          <span className="m-menu-check">{tab === one && <I.Check size={14} />}</span>
          <span>{t(tabWords[one])}</span>
          <span className="m-menu-hint">{counts[one]}</span>
        </button>
      ))}
      <div className="m-menu-line" role="separator" />
      <Placing t={t} beside={false} onDone={props.onDone} />
    </>
  );
}

/** The kinds as the first of the filters. */
export function KindsChip(props: Asked) {
  return (
    <Dropping label={props.t(tabWords[props.tab])} mark={<I.Search size={14} />} on={false}>
      {(shut) => <KindsMenu {...props} onPick={(next) => (shut(), props.onPick(next))} onDone={shut} />}
    </Dropping>
  );
}

/** The kinds as a column at the results' left. */
export function KindsColumn(props: Asked) {
  const { t, tab } = props;
  const counts = useCounts(props);
  const [open, setOpen] = useState(false);
  return (
    <nav className="m-search-kinds" aria-label={t("search")}>
      <div role="tablist" aria-orientation="vertical">
        {TABS.map((one) => (
          <button key={one} type="button" role="tab" aria-selected={tab === one} className={one === "messages" ? "m-first" : undefined} onClick={() => props.onPick(one)}>
            {one === "messages" && <I.Search size={18} />}
            <span>{t(tabWords[one])}</span>
            <span>{counts[one]}</span>
          </button>
        ))}
      </div>
      <span className="m-menu-holder">
        <button type="button" className="m-outline m-search-placing" aria-label={t("searchShowOptions")} title={t("searchShowOptions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={16} /></button>
        {open && <Under label={t("searchShowOptions")} onClose={() => setOpen(false)}><div className="m-search-menu"><Placing t={t} beside onDone={() => setOpen(false)} /></div></Under>}
      </span>
    </nav>
  );
}
