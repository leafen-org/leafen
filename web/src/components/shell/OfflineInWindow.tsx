import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";
import { CloudOffIcon } from "@/icons/leafen";
import { useConnectionKnownLost } from "@/lib/offlinePill";
import styles from "./OfflineInWindow.module.css";

/**
 * A window whose contents need the server, while the connection is known
 * lost (offlinePill.ts — as the foot notice says it, once Leafen's quiet
 * seconds have passed): its contents give way to words saying so inside the
 * window, and come back as they were, choices and words kept, the moment the
 * connection does. "⋯ › 내보내기" gives
 * way to one line ("line"), the share sheet under its head to a state of a
 * mark, a title and a line ("state"; OfflineInWindow.module.css has their
 * measures). What had the focus inside gives it
 * to the words, so the window's keys still reach the window, and the window
 * takes it back as they go. `onBack` hears the connection come back, for a
 * window that reads again then.
 */
export function OfflineInWindow({ look, title, body, onBack, children }: {
  look: "line" | "state";
  /** The state's title, over its line. */
  title?: string;
  body: string;
  onBack?: () => void;
  children: ReactNode;
}) {
  const lost = useConnectionKnownLost();
  const note = useRef<HTMLDivElement>(null);
  const kept = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (!lost || !kept.current?.contains(document.activeElement)) return undefined;
    const words = note.current, windowRoot = kept.current.closest<HTMLElement>("[role='dialog']");
    words?.focus({ preventScroll: true });
    return () => { if (words && document.activeElement === words) windowRoot?.focus({ preventScroll: true }); };
  }, [lost]);
  const back = useRef(onBack);
  back.current = onBack;
  const wasLost = useRef(lost);
  useEffect(() => {
    if (wasLost.current && !lost) back.current?.();
    wasLost.current = lost;
  }, [lost]);
  return <>
    {lost ? (
      <div ref={note} tabIndex={-1} role="status" className={look === "line" ? styles.line : styles.state} data-window-offline={look}>
        {look === "state" ? <>
          <CloudOffIcon size="state" className={styles.mark} aria-hidden="true" />
          <p className={styles.title}>{title}</p>
          <p className={styles.body}>{body}</p>
        </> : body}
      </div>
    ) : null}
    <div ref={kept} className={lost ? styles.away : styles.kept}>{children}</div>
  </>;
}
