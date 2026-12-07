import { useLayoutEffect, useRef, type HTMLAttributes } from "react";
import { appReadsFromRight, wordsDirection, wordsReadBothWays } from "@/lib/textDirection";
import styles from "./MiddleTitle.module.css";

// The end of a long title kept whole: its last 24 letters, half of a shorter
// one (Notion's, seen 2026-11-12: 52 + 24, 69 + 24, 18 + 19 letters).
const KEPT_END = 24;

/**
 * Whether each drawn title fits its line, read for every title at once after
 * a layout (one observer for all, its reads before its writes, so a list of
 * them is laid out again once). A title that fits reads whole, its words
 * drawn once in place of the two pieces (`data-fits`), as Notion's list draws
 * such a title in one piece (seen 2026-12-05 in its @ menu at 1440: "… — fund
 * room" whole on a 278 line, where the end held to half of it, 139, cut it to
 * "fund ro…").
 */
let fitWatch: ResizeObserver | null = null;
function watchFit(title: HTMLElement) {
  fitWatch ??= new ResizeObserver((entries) => {
    const read = entries.map(({ target }) => {
      const whole = (target as HTMLElement).firstElementChild as HTMLElement | null;
      return [target as HTMLElement, !!whole && whole.scrollWidth <= whole.clientWidth] as const;
    });
    for (const [title, fits] of read) title.toggleAttribute("data-fits", fits);
  });
  fitWatch.unobserve(title);
  fitWatch.observe(title);
  return () => fitWatch?.unobserve(title);
}

/**
 * A page's title in what a search found, as Notion's lists that find pages by
 * their words draw it — the move list's and the @ menu's (seen 2026-11-12):
 * on one line, too long, its start is cut with "…" and its end stays, at most
 * half the line wide and cut with "…" itself past that. A title that fits
 * reads whole, in one piece (watchFit). A list not searched
 * cuts its titles at the end. It takes the width of its line, which its list
 * gives it.
 *
 * The title is its words once, whole, laid unseen over the line: a screen
 * reader and a row named by it (`aria-labelledby`) read "Meeting Notes
 * Archive", not the two drawn pieces as two words ("Meeting No tes Archive").
 * The pieces are drawn from their attributes, so they add no words of their
 * own to the row.
 *
 * Two pieces laid side by side read as the whole only while its letters read
 * one way, the pieces then laid that way: an English title in an Arabic list
 * ("Raspberry Pi") or an Arabic one in a Korean list lies its own way, at the
 * frame's start. A title holding letters of both ways ("طلب النور — Raspberry
 * Pi CM4") is drawn whole, cut at its end: cut in two, each piece took its own
 * order and the line read "…berry Pi CM4 × 50Rasp — طلب النور". It reads its
 * own way under a right-to-left screen and the frame's under a left-to-right
 * one, as a value does (lib/textDirection.ts ownWords).
 */
export function MiddleTitle({ title, className, ...rest }: {
  title: string;
} & HTMLAttributes<HTMLSpanElement>) {
  const letters = Array.from(title);
  const both = wordsReadBothWays(title);
  const cut = both ? letters.length : letters.length - Math.min(KEPT_END, Math.ceil(letters.length / 2));
  const frame = appReadsFromRight() ? "rtl" : "ltr";
  const laid = both && frame === "ltr" ? frame : wordsDirection(title);
  const against = laid !== frame;
  const ref = useRef<HTMLSpanElement>(null);
  // Read again as its words change: the line's size alone may not.
  useLayoutEffect(() => (ref.current ? watchFit(ref.current) : undefined), [title]);
  return (
    <span ref={ref} {...rest} className={className ? `${styles.title} ${className}` : styles.title}
      dir={against ? laid : undefined} data-against-frame={against ? "" : undefined}>
      <span className={styles.whole}>{title}</span>
      <span className={styles.start} data-words={letters.slice(0, cut).join("")} aria-hidden="true" />
      {cut < letters.length ? <span className={styles.end} data-words={letters.slice(cut).join("")} aria-hidden="true" /> : null}
    </span>
  );
}
