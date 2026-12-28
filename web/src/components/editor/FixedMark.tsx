import { useLayoutEffect, useRef, type CSSProperties, type HTMLAttributes } from "react";
import { putFixedInWindow } from "@/lib/fixedInWindow";

/** A drag's mark, its box the window's, drawn there whatever box it is in — a page opened beside, over another or whole (fixedInWindow.ts). */
export function FixedMark({ style, onDrawn, ...rest }: Omit<HTMLAttributes<HTMLDivElement>, "style"> & {
  style: CSSProperties & { left: number; top: number };
  onDrawn?: (mark: HTMLDivElement) => void;
}) {
  const mark = useRef<HTMLDivElement | null>(null);
  useLayoutEffect(() => { putFixedInWindow(mark.current, style); });
  return <div {...rest} ref={(drawn) => { mark.current = drawn; if (drawn) onDrawn?.(drawn); }} aria-hidden="true" style={style} />;
}
