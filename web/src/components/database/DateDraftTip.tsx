import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { popoverPlacementStyle, popoverRectOf, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { tipRequest } from "@/lib/tipPlacement";
import tipStyles from "@/components/IconTipButton.module.css";

/*
 * A day or time typed into a date field that reads as none is not put back:
 * the text stays as typed, the field's box turns red and a dark tip by it says
 * what is wrong, and the date keeps its value — as Notion's date windows and
 * date filters do (seen 2026-11-29 in Chrome at 1440, dark, dpr 2: "abc" in a
 * date property's day, its time, its end day, an empty date's day and a date
 * filter's day, on Enter and on leaving the field alike). Typing on keeps the
 * red and the tip; other text put in (a day picked, the field put back with
 * Escape, the value changed) ends them, and a commit that reads ends them.
 * Empty text is no refusal: each field gives it its own meaning (a start
 * emptied clears the date; an end or a time is put back).
 */

/** What a commit answers for text that reads as no day or time: empty text is put back and taken, any other refused. */
export function refusedText(raw: string, putBack: () => void): boolean {
  if (raw.trim()) return false;
  putBack();
  return true;
}

/**
 * The text a field shows red since its commit read it as nothing (`settle`),
 * kept while the person types on (`typed`) and dropped once other text is put
 * in the field.
 */
export function useRefusedText(text: string) {
  const [refused, setRefused] = useState<string | null>(null);
  // Text the field was given from outside (not typed) ends the refusal.
  if (refused !== null && refused !== text) setRefused(null);
  return {
    invalid: refused !== null && refused === text,
    typed(next: string) { if (refused !== null) setRefused(next); },
    settle(read: boolean, committed: string) { setRefused(read ? null : committed); },
  };
}

/**
 * The tip by a refused field, "유효하지 않은 날짜" before a day's box and
 * "유효하지 않은 시간" after a time's, as Notion's (seen 2026-11-29 at 1440,
 * dark, dpr 2): its dark tip (12px words, 5px by 8px, as wide as its words up
 * to 300px), centred on the box beside it, 4px off a date window's box — the
 * pair's box with a time (data-date-pair), a mention's row (data-date-box),
 * a box drawn as the field around its words (data-field-box, a quick filter's
 * range field), else the field's own — and flush with a date filter's field (gap 0).
 */
export function DateDraftTip({ id, field, time = false, gap = 4 }: {
  id: string;
  field: RefObject<HTMLInputElement | null>;
  time?: boolean;
  gap?: number;
}) {
  const { t } = useTranslation("propertyCell");
  const tipRef = useRef<HTMLSpanElement>(null);
  const [anchor, setAnchor] = useState<PopoverRect | null>(null);
  useLayoutEffect(() => {
    const input = field.current;
    setAnchor(popoverRectOf(input?.closest("[data-date-pair], [data-date-box], [data-field-box]") ?? input));
  }, [field]);
  const place = usePopoverPlacement(tipRef, anchor ? () => tipRequest(anchor, time ? "right" : "left", gap) : null,
    [anchor, time, gap], undefined, false);
  if (typeof document === "undefined") return null;
  return createPortal(
    <span ref={tipRef} id={id} role="alert" className={`${tipStyles.tip} ${tipStyles.tipWide}`} style={popoverPlacementStyle(place)}
      data-date-invalid-tip={time ? "time" : "date"}>
      {t(time ? "propertyCell:invalidTime" : "propertyCell:invalidDate")}
    </span>,
    document.body,
  );
}
