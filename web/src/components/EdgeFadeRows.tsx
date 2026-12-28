import { type ReactNode, useRef } from "react";
import { useEdgeFadeAsSized } from "@/lib/edgeFade";
import styles from "./EdgeFadeRows.module.css";

/**
 * The rows of a list beside its row (a block menu's "색상 ›" and "전환 ›", a
 * column's "유형 변경 ›"), scrolling in a box of their own inside the list's:
 * each end they run on past fades out, so a list the window cuts says there
 * is more, its ground and shadow staying whole (lib/edgeFade.ts). The box
 * around it is a column the rows fill, with no padding of its own.
 */
export function EdgeFadeRows({ className, children }: { className?: string; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useEdgeFadeAsSized(ref, 1.7);
  return <div ref={ref} className={className ? `${styles.rows} ${className}` : styles.rows} data-edge-fade="">{children}</div>;
}
