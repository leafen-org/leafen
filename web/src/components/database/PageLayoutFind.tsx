import { useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { ArrowDown, ArrowUp } from "@/icons/leafen";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { lettersInOrder } from "@/lib/lettersInOrder";
import styles from "./PageLayoutFind.module.css";

/**
 * A layout card's property search that finds without hiding: every row
 * stays where it is, each property whose name holds the search's letters in
 * order (lettersInOrder, spaces before and after them aside) lit, the one it
 * stands on the stronger. Enter and ↓ go to the next found row, ↑ to the one
 * before, round from the last to the first; the field's end counts them.
 * `order` lists the card's properties in the order the steps take them.
 * Typing keeps the place it stood at while that many are still found, and
 * starts again at the first otherwise.
 */
export function usePageLayoutFind(query: string, order: readonly { id: string; name: string }[], within: RefObject<HTMLElement | null>) {
  const typed = query.trim();
  const found = typed ? order.filter((property) => lettersInOrder(property.name, typed)).map((property) => property.id) : [];
  const [at, setAt] = useState(0);
  // Its place goes back to the first once fewer are found than it stood at, or none.
  if (at !== 0 && at >= found.length) setAt(0);
  const index = found.length ? Math.min(at, found.length - 1) : -1;
  const current = index >= 0 ? found[index] : null;
  const step = (by: 1 | -1) => {
    if (found.length) setAt((index + by + found.length) % found.length);
  };
  // The row it stands on is scrolled into sight within the card's settings.
  const last = useRef<string | null>(null);
  useLayoutEffect(() => {
    if (current === last.current) return;
    last.current = current;
    if (!current) return;
    within.current?.querySelector(`[data-layout-find-match="current"]`)?.scrollIntoView({ block: "nearest" });
  }, [current, within]);
  return {
    searching: Boolean(typed),
    found: new Set(found),
    count: found.length,
    index,
    current,
    step,
    /** The search field's keys: Enter (with Shift too) and ↓ to the next, ↑ to the one before. */
    onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
      if (!found.length || imeComposing(event) || event.altKey || event.metaKey || event.ctrlKey) return;
      if (fieldEnter(event) || event.key === "ArrowDown") {
        event.preventDefault();
        step(1);
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        step(-1);
      }
    },
    /** A property's name, lit when found. */
    name(id: string, name: string): ReactNode {
      if (!found.includes(id)) return name;
      const here = id === current;
      return <span className={here ? `${styles.match} ${styles.current}` : styles.match} data-layout-find-match={here ? "current" : ""}>{name}</span>;
    },
  };
}

export type PageLayoutFind = ReturnType<typeof usePageLayoutFind>;

export { styles as findStyles };

/**
 * The search field's end while it finds: "2 of 6" with ↓ and ↑ to step
 * through them, or "찾을 수 없음" when none is found — grey words 4 after the
 * typed ones (12px, 15px in a phone's sheet), the steps 8 after the count
 * (20px with 14px arrows; 32px with 16px arrows in a phone's sheet).
 */
export function PageLayoutFindEnd({ find, phone = false }: { find: PageLayoutFind; phone?: boolean }) {
  const { t } = useTranslation("pageLayout");
  if (!find.searching) return null;
  const arrow = phone ? "small" : "tiny";
  return (
    <span className={styles.end} data-layout-find-end data-phone={phone ? "" : undefined}>
      <span className={styles.count} aria-live="polite">
        {find.count ? t("findCount", { current: find.index + 1, total: find.count }) : t("findNotFound")}
      </span>
      {find.count ? <span className={styles.steps}>
        <button type="button" className={styles.step} aria-label={t("findNext")} onClick={() => find.step(1)} data-layout-find-step="next">
          <ArrowDown size={arrow} aria-hidden="true" />
        </button>
        <button type="button" className={styles.step} aria-label={t("findPrevious")} onClick={() => find.step(-1)} data-layout-find-step="previous">
          <ArrowUp size={arrow} aria-hidden="true" />
        </button>
      </span> : null}
    </span>
  );
}
