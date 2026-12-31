import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { ownFrameCame } from "../../../shared-web/src/ownFrameCame";
import styles from "./OwnFrameAway.module.css";

/**
 * Stands beside a frame of one of Leafen's own pages — a site in its editor, a
 * shared page at another screen's size —, and in its place while that page
 * can't be had, with a button that asks for it at once: the browser would show
 * a page of its own there, for good (shared-web ownFrameCame.ts).
 */
export function OwnFrameAway({ frame }: { frame: HTMLIFrameElement | null }) {
  const { t } = useTranslation("common");
  const [again, setAgain] = useState<(() => void) | null>(null);
  useEffect(() => {
    if (!frame) return undefined;
    const stop = ownFrameCame(frame, { away: (now) => {
      frame.hidden = now !== null;
      setAgain(() => now);
    } });
    return stop;
  }, [frame]);
  if (!again) return null;
  return (
    <div className={styles.away} role="status" data-own-frame-away>
      <span>{t("appHost.unreachable")}</span>
      <button type="button" className={styles.action} onClick={again}>{t("appHost.retry")}</button>
    </div>
  );
}
