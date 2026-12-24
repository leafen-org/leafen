// The kinds of files the Files tab shows: a button that says how many are
// shown, and under it each kind with its icon, those shown ticked in the
// color of a link — pressed, one is shown or no more, the menu staying open —,
// then every one, none, and those shown at first.
import { Fragment, useState } from "react";
import { listInParts } from "@leafen/shared-web/menuOrder";

import * as I from "./icons";
import { FILE_KINDS } from "./menuOrder";
import { MenuLineBetween } from "./MenuParts";
import { Under } from "./Under";
import type { Words } from "./words";
import "./fileKindsPick.css";

// Each kind with its words, whether it is shown at first, and its icon.
const KINDS = [
  ["canvas", "kindCanvases", true, I.Canvas],
  ["list", "kindLists", true, I.Checklist],
  ["spreadsheets", "kindSpreadsheets", true, I.ListTable],
  ["presentations", "kindPresentations", true, I.Computer],
  ["pdfs", "kindPdfs", true, I.Pdf],
  ["snippets", "kindSnippets", false, I.Code],
  ["images", "kindImages", false, I.Picture],
  ["videos", "kindVideos", false, I.Video],
  ["audio", "kindAudio", false, I.Speaker],
  ["emails", "kindEmails", false, I.Envelope],
] as const;
// In the parts and the order menuOrder.ts lists them.
const PARTS = listInParts(FILE_KINDS, KINDS, ([kind]) => kind);
const FIRST = KINDS.filter(([, , first]) => first).map(([kind]) => kind as string);

export const kindsAtFirst = () => new Set<string>(FIRST);

export function FileKindsPick({ t, kinds, onKinds }: { t: Words; kinds: Set<string>; onKinds: (kinds: Set<string>) => void }) {
  const [open, setOpen] = useState(false);
  const pressed = (kind: string) => {
    const next = new Set(kinds);
    if (!next.delete(kind)) next.add(kind);
    onKinds(next);
  };
  const all = (words: "kindsAll" | "kindsNone" | "kindsReset", chosen: string[], disabled = false) => (
    <button type="button" role="menuitem" disabled={disabled} onClick={() => onKinds(new Set(chosen))}><span>{t(words)}</span></button>
  );
  const count = t("kindsShown", { count: kinds.size });
  return (
    <span className="m-activity-filterholder">
      <button type="button" className="m-activity-chip" aria-pressed="true" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <I.Filter size={14} /> {count} <I.Caret size={10} />
      </button>
      {open && (
        <Under label={count} className="m-kinds-menu" onClose={() => setOpen(false)}>
          {PARTS.map(({ rows }) => (
            <Fragment key={rows[0][0]}>
              {rows.map(([kind, words, , Icon]) => (
                <button key={kind} type="button" role="menuitemcheckbox" aria-checked={kinds.has(kind)} className="m-kind-line" onClick={() => pressed(kind)}>
                  <span className="m-kind-check">{kinds.has(kind) && <I.Check size={16} />}</span>
                  <Icon size={20} />
                  <span>{t(words)}</span>
                </button>
              ))}
              <MenuLineBetween />
            </Fragment>
          ))}
          {all("kindsAll", KINDS.map(([kind]) => kind))}
          {all("kindsNone", [])}
          {all("kindsReset", FIRST, kinds.size === FIRST.length && FIRST.every((kind) => kinds.has(kind)))}
        </Under>
      )}
    </span>
  );
}
