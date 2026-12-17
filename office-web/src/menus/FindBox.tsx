// ⌘F, as the original's box over the file's top right: what is sought,
// where the shown match is of how many, the one before and after, the Find
// and replace window (More options) and Close. Each engine finds as it can —
// the word processor and the presentations every match (matches.ts), the
// spreadsheet every cell of the sheet shown, a sheet only read the cells of
// the sheet shown, drawn or not yet (readingFind.ts) — and the page shows the
// match.
import { useEffect, useRef, useState } from "react";
import { CaretDownIcon, CaretUpIcon, CloseIcon, MoreVerticalIcon } from "@leafen/shared-web/icons";
import type { Control } from "../engineCalls";
import { entered } from "../entered";
import { t } from "../i18n";
import { matchesIn, showMatch, stepped } from "./matches";

type Kind = "docx" | "xlsx" | "pptx";
/** What was found: how many, which is shown first (-1 for none yet), and how the one at an index is shown. */
export type Found = { count: number; first: number; go: (at: number, from: number) => Promise<void> };
/** Finds `text` where the box looks: in an engine's file, or in a sheet read (readingFind.ts). */
export type Finder = (text: string) => Promise<Found>;

/** A cell's place among others, as a sheet is read: its row, then its column. */
const placeOf = (cell: string) => {
  const [, letters = "", row = "0"] = /^\$?([A-Z]+)\$?(\d+)/u.exec(cell) ?? [];
  return [Number(row), [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0)];
};

/** Finds `text` in the engine's file: how many, and how to show the one at an index. */
export async function finding(kind: Kind, control: Control, text: string): Promise<Found> {
  if (kind === "xlsx") {
    const found = (await control.execute("edit.find", { what: text, all: true, within: "sheet" })) as { results?: { cell: string; sheet: string }[] };
    const results = found.results ?? [];
    // From the cell chosen, as the original's: it or the next after it.
    const { selection = "A1" } = (await control.execute("document.inspect")) as { selection?: string };
    const [row, column] = placeOf(selection);
    const first = results.findIndex(({ cell }) => {
      const [r, c] = placeOf(cell);
      return r > row || (r === row && c >= column);
    });
    return { count: results.length, first: results.length ? Math.max(0, first) : -1, go: async (at) => void (await control.execute("selection.set", { cell: results[at].cell, sheet: results[at].sheet })) };
  }
  const matches = await matchesIn(kind, control, text);
  return { count: matches.count, first: matches.first, go: (at, from) => showMatch(control, matches, at, from) };
}

/** `again` changes where what is looked in changes — another sheet read is shown —, for a search again. */
/** Without `onMore`, no More options: one who only reads a document or a deck has no Find and replace. */
export function FindBox({ kind, find, again, onMore, onClose }: { kind: Kind; find: Finder; again?: unknown; onMore?: (text: string) => void; onClose: () => void }) {
  const [text, setText] = useState("");
  const [found, setFound] = useState<Found | null>(null);
  const [at, setAt] = useState(0);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => field.current?.focus(), []);
  /** The one shown, as presses after one another count from it, and what they have the engine do, one after another. */
  const place = useRef(0);
  const doing = useRef<Promise<unknown>>(Promise.resolve());
  const show = (found: Found, to: number) => {
    const from = place.current;
    place.current = to;
    setAt(to);
    doing.current = doing.current.then(() => found.go(to, from)).then(() => field.current?.focus(), () => undefined);
  };
  useEffect(() => {
    if (!text) return setFound(null);
    let live = true;
    const soon = window.setTimeout(() => {
      void find(text).then((now) => {
        if (!live) return;
        setFound(now);
        place.current = -1;
        setAt(-1);
        if (now.first >= 0) show(now, now.first);
      }, () => live && setFound({ count: 0, first: -1, go: async () => undefined }));
    }, 200);
    return () => {
      live = false;
      window.clearTimeout(soon);
    };
    // A search again as what is sought changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind, find, text, again]);
  const step = (by: 1 | -1) => {
    if (found?.count) show(found, stepped(place.current, by, found.count));
  };
  return (
    <div className={kind === "xlsx" ? "find-box sheet" : "find-box"} role="search" aria-label={t(kind === "xlsx" ? "find.sheet" : "find.title")}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), event.preventDefault(), onClose())}>
      <label className="find-field">
        {kind !== "xlsx" && <span>{t("find.title")}</span>}
        <input ref={field} value={text} onChange={(event) => setText(event.target.value)} placeholder={kind === "xlsx" ? t("find.sheet") : undefined}
          aria-label={kind === "xlsx" ? t("find.sheet") : undefined}
          onKeyDown={(event) => entered(event) && (event.preventDefault(), step(event.shiftKey ? -1 : 1))} />
        {text && found && <small aria-live="polite">{found.count ? `${at + 1}/${found.count}` : "0/0"}</small>}
      </label>
      <button type="button" className="round small" aria-label={t("find.before")} title={t("find.before")} disabled={!found?.count} onClick={() => step(-1)}><CaretUpIcon size={18} /></button>
      <button type="button" className="round small" aria-label={t("find.after")} title={t("find.after")} disabled={!found?.count} onClick={() => step(1)}><CaretDownIcon size={18} /></button>
      {onMore && <button type="button" className="round small" aria-label={t("find.more")} title={t("find.more")} onClick={() => onMore(text)}><MoreVerticalIcon size={18} /></button>}
      <button type="button" className="round small" aria-label={t("find.close")} title={t("find.close")} onClick={onClose}><CloseIcon size={18} /></button>
    </div>
  );
}
