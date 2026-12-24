// What a folded section of the reader's own hides: its head's "더 많은 대화" (a
// list under a glass, on a hover) opens them as a menu beside it, "읽은 대화";
// a right-click on the head lists them under its own lines. A press opens the
// conversation.
import { useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { Catch } from "./Under";
import type { Words } from "./words";

/** A conversation a folded section hides: its mark, its name, opening it. */
export type HiddenRow = { key: string; name: string; mark: ReactNode; go: () => void };

/** The hidden conversations as a menu's lines, under "읽은 대화". */
export function HiddenLines({ t, rows, close }: { t: Words; rows: HiddenRow[]; close: () => void }) {
  if (rows.length === 0) return null;
  return (
    <>
      <div className="m-menu-group">{t("sectionReadConversations")}</div>
      {rows.map((row) => (
        <button key={row.key} type="button" role="menuitem" className="m-hidden-row" onClick={() => (close(), row.go())}>
          <span className="m-hidden-mark">{row.mark}</span>
          <span className="m-hidden-name">{row.name}</span>
        </button>
      ))}
    </>
  );
}

/** "더 많은 대화" on a folded section's head, and what it opens: its menu 8
 * right of the button, 4 under its top. Nothing hidden, it says its name
 * alone. */
export function MoreConversations({ t, rows }: { t: Words; rows: HiddenRow[] }) {
  const [open, setOpen] = useState<{ top: number; start: number } | null>(null);
  return (
    <>
      <button
        type="button"
        className="m-icon-button"
        tabIndex={-1}
        aria-label={t("sectionMoreConversations")}
        title={t("sectionMoreConversations")}
        aria-expanded={Boolean(open)}
        onClick={(event) => {
          const at = event.currentTarget.getBoundingClientRect();
          if (rows.length > 0) setOpen(open ? null : { top: at.top + 4, start: sidesOf(at).end + 8 });
        }}
      >
        <I.ListSearch size={16} />
      </button>
      {open && (
        <>
          <Catch onClose={() => setOpen(null)} />
          <div className="m-menu m-hidden-menu" role="menu" style={{ position: "fixed", top: open.top, insetInlineStart: Math.min(open.start, window.innerWidth - 308) }}>
            <HiddenLines t={t} rows={rows} close={() => setOpen(null)} />
          </div>
        </>
      )}
    </>
  );
}
