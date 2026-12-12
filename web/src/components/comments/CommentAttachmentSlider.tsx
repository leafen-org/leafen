import { Children, type ReactNode, useCallback, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ArrowLeft, ArrowRight } from "@/icons/leafen";
import { inlineSign } from "@/lib/readingDirection";
import styles from "./CommentAttachments.module.css";

/**
 * A comment's file cards, being written or sent: three or fewer stand one under another, 4 apart, at the
 * start of the words; four or more stand on one line that slides
 * (CommentAttachmentSlider). Pictures beside them don't count.
 */
export function CommentFileCards({ children }: { children: ReactNode }) {
  const cards = Children.toArray(children);
  return cards.length > 3 ? <CommentAttachmentSlider>{cards}</CommentAttachmentSlider>
    : <div className={styles.cardStack} data-comment-file-stack>{cards}</div>;
}

/**
 * A comment's files on one line that slides sideways: 4 apart, room over them for a card's
 * round "×"; at an end where more go on, the line fades over its last 30
 * into the menus' ground under a round 24 arrow, 12 from the line's top, which
 * slides it on four fifths of what shows.
 */
export function CommentAttachmentSlider({ children }: { children: ReactNode }) {
  const { t } = useTranslation("commentsPanel");
  const trackRef = useRef<HTMLDivElement>(null);
  const [goesOn, setGoesOn] = useState({ before: false, after: false });
  const measure = useCallback(() => {
    const track = trackRef.current;
    if (!track) return;
    // Read from the right, a line slides to a negative scrollLeft: how far along is its size.
    const along = Math.abs(track.scrollLeft);
    const before = along > 1, after = along + track.clientWidth < track.scrollWidth - 1;
    setGoesOn((now) => now.before === before && now.after === after ? now : { before, after });
  }, []);
  useLayoutEffect(() => {
    const track = trackRef.current;
    if (!track) return;
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(track);
    for (const child of track.children) observer.observe(child);
    return () => observer.disconnect();
  }, [children, measure]);
  const go = (side: -1 | 1) => {
    const track = trackRef.current;
    if (!track) return;
    track.scrollBy({ left: side * track.clientWidth * 0.8 * inlineSign(track), behavior: "smooth" });
  };
  return (
    <div className={styles.slider} data-comment-attachment-slider>
      <div ref={trackRef} className={styles.sliderTrack} onScroll={measure}>{children}</div>
      {goesOn.before ? (
        <div className={styles.sliderEdge} data-side="before">
          <button type="button" className={styles.sliderArrow} aria-label={t("attachments.slideBack")}
            onMouseDown={(event) => event.preventDefault()} onClick={() => go(-1)}>
            <ArrowLeft size="small" aria-hidden="true" />
          </button>
        </div>
      ) : null}
      {goesOn.after ? (
        <div className={styles.sliderEdge} data-side="after">
          <button type="button" className={styles.sliderArrow} aria-label={t("attachments.slideOn")}
            onMouseDown={(event) => event.preventDefault()} onClick={() => go(1)}>
            <ArrowRight size="small" aria-hidden="true" />
          </button>
        </div>
      ) : null}
    </div>
  );
}
