// The ⌄ at the end of a value's chip in a message's box, as Slack's
// workflow builder has it: the shapes the value may be written in when the
// message goes out — a person by mention, their ID written out, their names
// or their address; a channel by its link or its ID; a time in nine ways; a
// canvas by its title or its address. The server writes each
// (workflowdoc/fill.go); the chip keeps the one picked as its "format".
import { useState, type MouseEvent } from "react";

import * as I from "../icons";
import { Under } from "../Under";
import type { Word, Words } from "../words";

type Shape = { id: string; word: Word; like: Word | string | (() => string) };

const PERSON: Shape[] = [
  { id: "mention", word: "wfShapeMention", like: "wfShapeMentionLike" },
  { id: "mention_id", word: "wfShapeMentionId", like: "<@123>" },
  { id: "display_name", word: "wfShapeDisplayName", like: "wfShapeDisplayLike" },
  { id: "id", word: "wfShapeUserId", like: "U123" },
  { id: "real_name", word: "wfShapeRealName", like: "wfShapeRealLike" },
  { id: "email", word: "wfShapeEmail", like: "zoe@acme.com" },
];
const CHANNEL: Shape[] = [
  { id: "name", word: "wfShapeChannelName", like: "wfShapeChannelLike" },
  { id: "mention_id", word: "wfShapeChannelMentionId", like: "wfShapeChannelMentionLike" },
  { id: "id", word: "wfShapeChannelId", like: "C123" },
];
const TIME: Shape[] = [
  { id: "utc_date", word: "wfShapeUtcDate", like: "wfShapeDateLike" },
  { id: "utc_sortable", word: "wfShapeUtcSortable", like: "2023-01-01" },
  // Slack's example of it is in English in every language.
  { id: "utc_datetime", word: "wfShapeUtcDateTime", like: "January 1st, 1990 at 1:30 PM UTC" },
  { id: "utc_compact", word: "wfShapeUtcCompact", like: "wfShapeUtcCompactLike" },
  { id: "local_date", word: "wfShapeLocalDate", like: "wfShapeDateLike" },
  { id: "local_sortable", word: "wfShapeLocalSortable", like: "2023-01-01" },
  { id: "local_datetime", word: "wfShapeLocalDateTime", like: "wfShapeLocalDateTimeLike" },
  { id: "local_compact", word: "wfShapeLocalCompact", like: "wfShapeLocalCompactLike" },
  { id: "timestamp", word: "wfShapeTimestamp", like: "1678315304" },
];
const CANVAS: Shape[] = [
  { id: "title", word: "wfShapeCanvasTitle", like: "wfShapeCanvasTitleLike" },
  { id: "url", word: "wfShapeUrl", like: () => `${location.origin}/docs` },
];

/** The shapes of a kind of value, its own first-picked; none for a kind that has none. */
const SHAPES: Record<string, { list: Shape[]; own: string }> = {
  user: { list: PERSON, own: "mention" },
  users: { list: PERSON, own: "mention" },
  channel: { list: CHANNEL, own: "name" },
  channels: { list: CHANNEL, own: "name" },
  time: { list: TIME, own: "utc_datetime" },
  canvas: { list: CANVAS, own: "title" },
};

/** A value's kind where its chip has a ⌄, for the chip to say. */
export const shapedKind = (type: string) => (SHAPES[type] ? type : undefined);

// This browser's offset from UTC as Slack says it: GMT+9, GMT+5:30.
function offset(): string {
  const minutes = -new Date().getTimezoneOffset();
  const whole = Math.abs(minutes);
  return `GMT${minutes < 0 ? "-" : "+"}${Math.floor(whole / 60)}${whole % 60 ? `:${String(whole % 60).padStart(2, "0")}` : ""}`;
}

/** A message's box whose chips each open their shapes at their ⌄: what
 * wraps the box takes this one's press, and the menu stands at the chip. */
export function useChipShapes(t: Words) {
  const [open, setOpen] = useState<{ chip: HTMLElement; kind: string; at: DOMRect } | null>(null);
  const chipAt = (event: MouseEvent) => {
    const chip = (event.target as HTMLElement).closest<HTMLElement>(".m-var[data-kind]");
    const kind = chip?.dataset.kind ?? "";
    // The ⌄ alone, at the chip's end, opens them.
    return chip && SHAPES[kind] && event.clientX >= chip.getBoundingClientRect().right - 18 ? { chip, kind } : null;
  };
  const pick = (format: string) => {
    if (!open) return;
    const { chip, kind } = open;
    if (format === SHAPES[kind]!.own) delete chip.dataset.format;
    else chip.dataset.format = format;
    setOpen(null);
    // The box keeps its words anew, the chip's shape with them.
    chip.closest<HTMLElement>("[contenteditable=true]")?.dispatchEvent(new InputEvent("input", { bubbles: true }));
  };
  const shapes = open && SHAPES[open.kind];
  const picked = open?.chip.dataset.format || shapes?.own;
  const time = open?.kind === "time";
  const title = t(time ? "wfShapeTimeTitle" : "wfShapeTitle");
  return {
    // Kept from taking the caret, and opened at its ⌄.
    onMouseDown: (event: MouseEvent) => chipAt(event) && event.preventDefault(),
    onClick: (event: MouseEvent) => {
      const found = chipAt(event);
      if (found) setOpen({ ...found, at: found.chip.getBoundingClientRect() });
    },
    menu: open && shapes && (
      <span className="m-shape-at" style={{ left: open.at.right, top: open.at.top + 2, height: open.at.height }}>
        <Under label={title} onClose={() => setOpen(null)} className="m-shape-menu">
          <div className={time ? "m-shape-head m-shape-time" : "m-shape-head"}>
            <strong>{title}</strong>
            {time && <small>{t("wfShapeTimeNote", { zone: offset() })}</small>}
          </div>
          <div role="menu" aria-label={title}>
            {shapes.list.map((one) => (
              <button key={one.id} type="button" role="menuitemradio" aria-checked={picked === one.id} onClick={() => pick(one.id)}>
                {picked === one.id && <I.Check size={16} />}
                <span>{t(one.word)}</span>
                <small>{typeof one.like === "function" ? one.like() : one.like.startsWith("wfShape") ? t(one.like as Word) : one.like}</small>
              </button>
            ))}
          </div>
        </Under>
      </span>
    ),
  };
}
