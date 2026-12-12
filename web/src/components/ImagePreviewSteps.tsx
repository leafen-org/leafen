import { useEffect, useRef } from "react";
import { ArrowLeft, ArrowRight } from "@/icons/leafen";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { inlineEndKey, inlineStartKey } from "@/lib/readingDirection";
import styles from "./ImagePreviewDialog.module.css";

/** The pictures a picture view steps through, as a comment's (CommentPictureView). */
export type PictureSteps = {
  /** Where the shown picture stands among them, from 0. */
  at: number;
  count: number;
  go(by: -1 | 1): void;
  backLabel: string;
  nextLabel: string;
  /** The tip's dimmed note naming where the picture a step shows stands ("5개 중 3번째"). */
  placeNote(position: number, count: number): string;
};

/**
 * A picture view's back and next: a bar of its own like the zoom's, 56 wide, its two 28
 * boxes padded 4 more on their outer sides; the first picture's back and the
 * last one's next greyed and pressing nothing, never going round. Each names
 * itself in a tip with where the picture it shows stands, half white ("다음
 * 5개 중 2번째").
 */
export function ImagePreviewSteps({ steps }: { steps: PictureSteps }) {
  const { at, count } = steps;
  return (
    <div className={styles.stepBar} role="group" data-image-preview-steps>
      <button type="button" className={styles.control} title={steps.backLabel}
        data-tip-note={at > 0 ? steps.placeNote(at, count) : undefined}
        data-tip-note-half data-image-preview-control="back" disabled={at <= 0} onClick={() => steps.go(-1)}>
        <ArrowLeft size="regular" aria-hidden="true" />
      </button>
      <button type="button" className={styles.control} title={steps.nextLabel}
        data-tip-note={at < count - 1 ? steps.placeNote(at + 2, count) : undefined}
        data-tip-note-half data-image-preview-control="next" disabled={at >= count - 1} onClick={() => steps.go(1)}>
        <ArrowRight size="regular" aria-hidden="true" />
      </button>
    </div>
  );
}

/**
 * The arrow keys step as well toward the reading direction's end for the
 * next; a field being typed in keeps its own arrows.
 */
export function usePictureStepKeys(steps: PictureSteps | undefined) {
  const current = useRef(steps);
  current.current = steps;
  const stepping = Boolean(steps && steps.count > 1);
  useEffect(() => {
    if (!stepping) return;
    const step = (event: KeyboardEvent) => {
      const now = current.current;
      if (!now || event.defaultPrevented || imeComposing(event) || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const target = event.target instanceof HTMLElement ? event.target : null;
      if (target && (target.isContentEditable || target.closest("input, textarea, select"))) return;
      const by = event.key === inlineEndKey(document.documentElement) ? 1 : event.key === inlineStartKey(document.documentElement) ? -1 : 0;
      if (!by) return;
      event.preventDefault();
      const to = now.at + by;
      if (to >= 0 && to < now.count) now.go(by);
    };
    document.addEventListener("keydown", step);
    return () => document.removeEventListener("keydown", step);
  }, [stepping]);
}
