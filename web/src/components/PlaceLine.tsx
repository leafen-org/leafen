import { Fragment, type HTMLAttributes, type ReactNode } from "react";
import type { Place } from "@/lib/pagePath";
import styles from "./PlaceLine.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * Where a page or a data source sits, under its title in every list that
 * names it: one line of its place's titles (pagePlace, databaseSourcePlace)
 * with "/" between them; while the line is too narrow each title is cut with
 * "…" by the same share of its width, the "/"s and the "..." left whole.
 * Each title's words by drawTitle, where a list marks them. Under a
 * right-to-left screen the titles run from the right, each read its own way
 * and cut at its own end (ownWords), as a title in a list is: an English
 * parent under a Hebrew screen keeps its first letters.
 */
export function PlaceLine({ place, drawTitle, className, ...rest }: {
  place: Place;
  drawTitle?: (title: string) => ReactNode;
} & HTMLAttributes<HTMLSpanElement>) {
  return (
    <span {...rest} className={className ? `${styles.place} ${className}` : styles.place}>
      {place.map((piece, index) => (
        <Fragment key={index}>
          {index > 0 ? <span className={styles.slash}>/</span> : null}
          {piece === null ? <span className={styles.whole}>...</span> : <span className={styles.piece} {...ownWords()}>{drawTitle ? drawTitle(piece) : piece}</span>}
        </Fragment>
      ))}
    </span>
  );
}
