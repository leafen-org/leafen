import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { CalendarIcon } from "@/icons/leafen";
import { hoverCardAnchor, listenHoverCardKeys } from "@/lib/hoverCard";
import { placeAround, type PopoverRect, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { dateMentionTipText } from "./dateMentions";
import styles from "./DateMentionTip.module.css";
import { mouseBringsTips } from "@/lib/tipTiming";

const SHOW_AFTER_MS = 400;
const TIP_GAP = 6;
const MENTION = '[data-mention="date"][data-date]';

type Shown = { element: HTMLElement; anchor: PopoverRect; text: string };

/**
 * A date mention's date in the form its chip does not show while the pointer
 * rests on it (dateMentionTipText), a page's
 * lines and a comment's field alike): after about 0.4s, "🗓 2026년 11월 14일"
 * for a relative one; leaving the mention, a press or a scroll ends it, a key
 * does not (listenHoverCardKeys).
 */
export function DateMentionTip() {
  const [shown, setShown] = useState<Shown | null>(null);
  const tipRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let timer = 0, current: HTMLElement | null = null, showing = false;
    const hide = () => {
      showing = false;
      window.clearTimeout(timer);
      current = null;
      setShown(null);
    };
    function onOver(event: MouseEvent) {
      // A tap brings no tip: a touch screen has no pointer to rest (mouseBringsTips).
      if (!mouseBringsTips(event)) return;
      const mention = event.target instanceof Element ? event.target.closest<HTMLElement>(MENTION) : null;
      if (mention === current) return;
      hide();
      if (!mention) return;
      current = mention;
      timer = window.setTimeout(() => {
        const anchor = mention.isConnected ? hoverCardAnchor(mention) : null;
        const text = anchor ? dateMentionTipWords(mention) : "";
        if (anchor && text) { showing = true; setShown({ element: mention, anchor, text }); }
      }, SHOW_AFTER_MS);
    }
    document.addEventListener("mouseover", onOver);
    document.addEventListener("mousedown", hide, true);
    const keys = listenHoverCardKeys(() => (showing ? current : null), hide);
    window.addEventListener("scroll", hide, true);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("mouseover", onOver);
      document.removeEventListener("mousedown", hide, true);
      keys();
      window.removeEventListener("scroll", hide, true);
    };
  }, []);
  const place = usePopoverPlacement(tipRef, shown ? (size, viewport) => placeAround(
    shown.anchor, size, viewport, { gap: TIP_GAP, minHeight: size.height },
  ) : null, [shown], undefined, { kind: "hovercard" });
  if (!shown || typeof document === "undefined") return null;
  return createPortal(
    <div ref={tipRef} className={styles.tip} role="tooltip" data-date-mention-tip style={popoverPlacementStyle(place)}>
      <CalendarIcon size="micro" className={styles.icon} aria-hidden="true" />{shown.text}
    </div>,
    document.body,
  );
}

/**
 * The tip's words (dateMentionTipText), or "" when they are the chip's own: a date far off shown in full,
 * "2026년 12월 25일", brings no tip.
 */
function dateMentionTipWords(mention: HTMLElement) {
  const { date = "", dateEnd, dateFormat, dateTimeZone } = mention.dataset;
  const text = dateMentionTipText(date, dateEnd ?? "", dateFormat, dateTimeZone);
  return text && text !== (mention.textContent ?? "").trim().replace(/^@/u, "").trim() ? text : "";
}
