import { useLayoutEffect, useRef, type ReactNode } from "react";
import styles from "./NativePhoneToolbar.module.css";

/**
 * A phone strip's row of tools, scrolled sideways by the finger. It goes
 * back to its start when its tools change — one comes or goes, or turns
 * usable or dimmed (`tools`, their keys with the dimmed marked) — so the
 * tools the change brought are in sight from the first; a press, a letter
 * or another line that leaves them as they were keeps the row where it was
 * scrolled. `back` false (a wider touch screen's tools) never moves it.
 */
export function StripToolsRow({ tools, back = true, children }: {
  tools: readonly { key: string; disabled?: boolean }[]; back?: boolean; children: ReactNode;
}) {
  const row = useRef<HTMLDivElement>(null);
  const mark = tools.map(tool => tool.disabled ? `${tool.key}-` : tool.key).join(" ");
  const shown = useRef(mark);
  useLayoutEffect(() => {
    if (shown.current === mark) return;
    shown.current = mark;
    if (back && row.current) row.current.scrollLeft = 0;
  }, [mark, back]);
  return <div ref={row} className={styles.tools}>{children}</div>;
}
