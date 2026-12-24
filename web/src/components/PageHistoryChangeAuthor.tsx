import { type MouseEvent, type RefObject, useState } from "react";
import { createPortal } from "react-dom";
import type { PageHistoryMarked } from "@/lib/pageHistoryMakers";
import { PersonAvatar } from "./people/PersonAvatar";
import changeMarks from "./PageHistoryChangeMarks.module.css";
import type { PageHistoryMarks } from "./usePageHistoryMarks";
import styles from "./PageHistoryChangeAuthor.module.css";
import { ownWords } from "@/lib/textDirection";

type ChangeAuthor = NonNullable<ReturnType<PageHistoryMarks["author"]>>;

/**
 * Over a change the pointer is on in a version preview, who made it and
 * when: 4px over the block's
 * first changed words at their start, else 5px over the changed row; over a
 * block a restore brought back, 4px over its tint at its start; over a changed
 * value 4px over its box at its start, a database page's, one in a wiki's
 * bar and one in the list its "⋯" opens alike — that one drawn over the
 * list, which stands over the preview; nothing elsewhere. The article's mouse events give it
 * (`onMouseOver`, `onMouseLeave`), the list's reaching it through the page.
 */
export function usePageHistoryChangeAuthor(articleRef: RefObject<HTMLElement | null>, marks?: PageHistoryMarks) {
  const [at, setAt] = useState<{ top: number; left?: number; right?: number; over: HTMLElement | null; author: ChangeAuthor } | null>(null);
  const onMouseOver = (event: MouseEvent) => {
    const article = articleRef.current;
    const change = (event.target as Element | null)?.closest?.('[data-history-changed="true"], [data-history-row-change]');
    const author = change && marks?.author(markedAt(change));
    if (!article || !change || !author) {
      setAt(null);
      return;
    }
    // A value under a wiki's "⋯" stands in the list's own layer, outside the article: the chip goes there.
    const over = article.contains(change) ? null : change.closest<HTMLElement>('[role="dialog"]');
    const frame = over ? { top: 0, left: 0, right: window.innerWidth } : article.getBoundingClientRect();
    if (change.hasAttribute("data-history-returned")) {
      // The tint is the block's ::before (PageHistoryChangeMarks.module.css).
      const row = change.getBoundingClientRect(), tint = getComputedStyle(change, "::before");
      const start = getComputedStyle(change).direction === "rtl" ? { right: frame.right - row.right + parseFloat(tint.right) }
        : { left: row.left - frame.left + parseFloat(tint.left) };
      setAt({ top: row.top - frame.top + parseFloat(tint.top) - 28, ...start, over, author });
      return;
    }
    const words = change.querySelector("[data-history-change]");
    const box = (words ?? change).getBoundingClientRect();
    const near = Boolean(words) || change.classList.contains(changeMarks.value);
    const start = getComputedStyle(words ?? change).direction === "rtl" ? { right: frame.right - box.right } : { left: box.left - frame.left };
    setAt({ top: box.top - frame.top - (near ? 28 : 29), ...start, over, author });
  };
  const shown = at && marks ? (
    <span className={styles.author} data-over={at.over ? "true" : undefined} style={{ top: at.top, left: at.left, right: at.right }} aria-hidden="true" data-history-change-author>
      <PersonAvatar userId={at.author.userId} name={at.author.name} avatar={at.author.avatar} bot={at.author.bot} size={16} />
      <span className={styles.name} {...ownWords()}>{at.author.name}</span>
      <span className={styles.time}>· {at.author.time}</span>
    </span>
  ) : null;
  return {
    onMouseOver,
    onMouseLeave: () => setAt(null),
    chip: shown && at?.over ? createPortal(shown, at.over) : shown,
  };
}

/** The thing a change the pointer is on marks. */
function markedAt(change: Element): PageHistoryMarked {
  if (change.tagName === "H1") return { title: true };
  const row = change.getAttribute("data-history-row");
  if (row) return { row };
  const block = change.getAttribute("data-history-marked") ?? change.getAttribute("data-history-block")
    ?? change.querySelector("[data-history-block]")?.getAttribute("data-history-block");
  return { block: block ?? "" };
}
