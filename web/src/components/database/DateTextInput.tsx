"use client";

import { useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { SearchClearButton } from "@/components/PageActionSearch";

import { dateKey, formatDateDraft, formatDateInput, parseDate, parseDateDraftIn } from "./dateUtils";
import { DateDraftTip, useRefusedText } from "./DateDraftTip";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { touchScreen } from "@/lib/screenKind";

/**
 * A range's start field's Enter (DateTextInput onEnter): the caret goes to its end field, at the end of its text,
 * as Notion's filter (seen 2026-12-02 twice: Enter in "시작일" and the next letters went into "종료일").
 */
export function focusRangeEnd(field: HTMLInputElement) {
  const end = field.closest("[data-range-part]")?.parentElement?.querySelector<HTMLInputElement>('[data-range-part="end"] input');
  end?.focus();
  end?.setSelectionRange(end.value.length, end.value.length);
}

export function DateTextInput({
  value,
  onChange,
  className,
  placeholder,
  ariaLabel,
  disabled = false,
  onFocus,
  clear,
  dateFormat,
  onEnter,
}: {
  value: unknown;
  onChange: (value: string | null) => void;
  className?: string;
  placeholder?: string;
  ariaLabel?: string;
  disabled?: boolean;
  onFocus?: () => void;
  /** Its "ⓧ" after it while it holds any text, typed or set, as Notion's date filter fields (seen 2026-11-15
   *  and 2026-11-16, a "범위 내" rule's 시작일 with one letter typed): pressed, the text and the day go and
   *  the focus with the button. It is Notion's shared "입력 값 지우기" (seen 2026-11-17 at 1440), placed
   *  by the field's `className`, else over the field's end, or with `row` after the words in the row of a box
   *  that holds both, the words never under it (a quick filter's range field, seen 2026-12-08). */
  clear?: { label?: string; className?: string; row?: boolean; onClear?(): void };
  /** How it writes its day, typed, picked or set, as a date property's format names it ("year_month_day" is
   *  "2026/12/07"); the language's medium date ("2026년 12월 7일", "Dec 7, 2026") when none. */
  dateFormat?: string;
  /** What Enter does next once its text reads as a day, or as none: a range's start gives the caret on (focusRangeEnd).
   *  Text that reads as no day keeps the caret in the field, marked with its tip, whatever the other end holds — as
   *  Notion's quick filter's range start (seen 2026-12-08 in Chrome in two tabs at different times, judged after the key
   *  by the screen and one typed letter: "qqq" in the start, Enter, and the letter went into the start, its end empty or
   *  holding a day); a rule's range window keeps it the same way. */
  onEnter?(field: HTMLInputElement): void;
}) {
  const { t } = useTranslation("databaseView");
  const visiblePlaceholder = placeholder ?? t("defaultPropertyNames.date");
  const written = (date: Date | null) => (dateFormat ? formatDateDraft(date, dateFormat) : formatDateInput(date));
  const parsed = parseDate(value);
  const formatted = written(parsed);
  const [draftState, setDraftState] = useState({ source: formatted, draft: formatted });
  const draft = draftState.source === formatted ? draftState.draft : formatted;
  const field = useRef<HTMLInputElement>(null);
  // The text Enter has just written: the blur its caret moving on makes writes it no second time.
  const entered = useRef<string | null>(null);
  // The text last read as a day and the day it wrote: the same text read again, while the field still shows that day,
  // stays as typed and writes nothing, as Notion's filter fields (seen 2026-12-03 in Chrome in two tabs at different
  // times: "to" and Enter in a range's end wrote "2026/12/03", whatever day it held; "to" and Enter again stayed "to";
  // "tod" and Enter wrote "2026/12/03" again).
  const read = useRef<{ raw: string; formatted: string } | null>(null);
  const refused = useRefusedText(draft), tipId = useId();

  function setDraft(next: string) {
    setDraftState({ source: formatted, draft: next });
  }

  // What the text reads as: the day the field shows, none (emptied), a day, or no day (refused).
  function reading(text: string) {
    if (text === formatted) return "same";
    if (!text.trim()) return "none";
    return parseDateDraftIn(text) ? "day" : "refused";
  }

  // Whether the text read as a day, or as none.
  function commit(raw = draft): boolean {
    // A field left as it was writes nothing: its blur as a calendar's day is
    // pressed would write the old day first and lose the press.
    if (raw === formatted || !raw.trim()) refused.settle(true, raw);
    if (raw === formatted) return true;
    if (!raw.trim()) {
      onChange(null);
      setDraftState({ source: "", draft: "" });
      return true;
    }
    if (read.current?.raw === raw && read.current.formatted === formatted) {
      refused.settle(true, raw);
      return true;
    }
    // A day read by the one rule a typed day is read by (parseDateDraftIn — "2026/12/07" is December 7 in
    // every language, as Notion's date filter reads it); text that reads as no day stays, red with its tip
    // (DateDraftTip), as Notion's date filter's.
    const next = parseDateDraftIn(raw);
    refused.settle(Boolean(next), raw);
    if (!next) return false;
    onChange(dateKey(next));
    const nextFormatted = written(next);
    read.current = { raw, formatted: nextFormatted };
    setDraftState({ source: nextFormatted, draft: nextFormatted });
    return true;
  }

  const input = (
    <input
      ref={field}
      className={className}
      type="text"
      value={draft}
      placeholder={visiblePlaceholder}
      aria-label={ariaLabel}
      aria-invalid={refused.invalid || undefined}
      aria-describedby={refused.invalid ? tipId : undefined}
      disabled={disabled}
      onChange={(e) => { entered.current = null; refused.typed(e.target.value); setDraft(e.target.value); }}
      onFocus={onFocus}
      onBlur={() => {
        if (entered.current !== null && entered.current === draft) { entered.current = null; return; }
        commit();
      }}
      onKeyDown={(e) => {
        if (imeComposing(e)) return;
        if (fieldEnter(e)) {
          e.preventDefault();
          const input = e.currentTarget as HTMLInputElement;
          // On a touch screen Enter lets go of the field, its keyboard going down. Elsewhere the day is read and
          // the caret stays, at its text's end, as Notion's filter fields (seen 2026-12-02: a day field's and a
          // range's end field's Enter left the caret in them); a start field gives it on (onEnter) once its text reads.
          if (touchScreen()) { input.blur(); return; }
          entered.current = draft;
          if (commit() && onEnter) onEnter(input);
        } else if (e.key === "Tab" && reading(draft) === "refused" && !refused.invalid) {
          // Text that reads as no day keeps the caret once: Tab or Shift+Tab marks it red with its tip and moves
          // nowhere; text already marked, typed on or not, lets the next one go on, the field left red — as Notion's
          // filter fields, whatever the other end holds (seen 2026-12-03 in Chrome in two tabs at different times in a
          // quick filter's range, its end empty or holding a day, and once in a rule's range window, judged after each
          // key by the screen and one typed letter: "qqq" in the start or the end, Tab, and the letter went into the
          // field; Tab again, and the next went nowhere, the focus on the field's "ⓧ"; Shift+Tab the same, back to "⋯").
          // A day that reads, or none, goes on as a Tab does, its blur writing it.
          e.preventDefault();
          commit();
        } else if (e.key === "Escape") {
          setDraft(formatted);
          (e.currentTarget as HTMLInputElement).blur();
        }
      }}
    />
  );
  const tip = refused.invalid ? <DateDraftTip id={tipId} field={field} gap={0} /> : null;
  if (!clear || !draft) return tip ? <>{input}{tip}</> : input;
  return (
    <>
      {input}{tip}
      <SearchClearButton value={draft} className={clear.className} over={!clear.row} label={clear.label} onClear={() => {
        setDraftState({ source: formatted, draft: "" });
        if (formatted) onChange(null);
        clear.onClear?.();
      }} />
    </>
  );
}
