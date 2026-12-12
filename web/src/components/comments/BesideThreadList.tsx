import { forwardRef, useCallback, useImperativeHandle, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ArrowDown } from "@/icons/leafen";
import styles from "./BesideThreadList.module.css";

/** How far the list's end may lie below its foot before "↓ 더 보기" offers it. */
const END_OUT_OF_SIGHT = 50;

export type BesideThreadListHandle = {
  /** The next comment to show at the list's end brings the end into sight: a reply the reader sends. */
  followEnd(): void;
};

/**
 * An open card's comments beside their block, the thread's first and its
 * replies: at most 500px high, the rest scrolled to inside the card while
 * its reply row stays under them, so a long thread never runs down the
 * page. While the list's end lies 50px or more out of sight, "↓ 더 보기"
 * stands over its foot and brings the end in; pressing it leaves the caret
 * where it was. A reply the reader sends brings the end in as it shows.
 * The card opens at the thread's start.
 */
export const BesideThreadList = forwardRef<BesideThreadListHandle, { hostClassName: string; children: ReactNode }>(
  function BesideThreadList({ hostClassName, children }, ref) {
    const { t } = useTranslation("commentsPanel");
    const list = useRef<HTMLDivElement>(null);
    const inner = useRef<HTMLDivElement>(null);
    const following = useRef<number | null>(null);
    const [endOutOfSight, setEndOutOfSight] = useState(false);
    const measure = useCallback(() => {
      const element = list.current;
      if (!element) return;
      // The reply sent has shown once the list grew past where it was.
      if (following.current !== null && element.scrollHeight > following.current) {
        following.current = null;
        element.scrollTop = element.scrollHeight;
      }
      setEndOutOfSight(element.scrollHeight - element.clientHeight - element.scrollTop >= END_OUT_OF_SIGHT);
    }, []);
    useImperativeHandle(ref, () => ({
      followEnd: () => { following.current = list.current?.scrollHeight ?? 0; },
    }), []);
    useLayoutEffect(() => {
      measure();
      const observer = new ResizeObserver(measure);
      if (list.current) observer.observe(list.current);
      if (inner.current) observer.observe(inner.current);
      return () => observer.disconnect();
    }, [measure]);
    const showEnd = () => list.current?.scrollTo({ top: list.current.scrollHeight, behavior: "smooth" });

    return (
      <div className={styles.thread}>
        <div ref={list} className={styles.list} onScroll={measure} data-beside-thread-list>
          <div ref={inner} className={`${styles.comments} ${hostClassName}`} data-beside-thread>{children}</div>
        </div>
        {endOutOfSight ? (
          <div className={styles.foot}>
            <button type="button" className={styles.more} tabIndex={-1} data-beside-thread-more
              onMouseDown={(event) => event.preventDefault()} onClick={showEnd}>
              <ArrowDown size="micro" aria-hidden="true" />{t("margin.more")}
            </button>
          </div>
        ) : null}
      </div>
    );
  },
);
