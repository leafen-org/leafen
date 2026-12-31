import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { servicePath } from "@/components/startScreen/startPlaces";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import styles from "./BringIn.module.css";

/**
 * A part its importer has nowhere to put yet: its service is on, with no
 * workspace of theirs in it. It leads there to make one, and is looked at
 * again as they come back.
 */
export function BringInNowhere({ kind, onLook }: { kind: string; onLook(): void }) {
  const { t } = useTranslation("bringIn");
  const look = useRef(onLook);
  look.current = onLook;
  useEffect(() => {
    const back = () => { if (!document.hidden) look.current(); };
    window.addEventListener("focus", back);
    document.addEventListener("visibilitychange", back);
    return () => {
      window.removeEventListener("focus", back);
      document.removeEventListener("visibilitychange", back);
    };
  }, []);
  const service = kind.startsWith("pages.") ? "pages" : kind.startsWith("messenger.") ? "messenger" : null;
  return (
    <div className={styles.needs} data-bring-in-nowhere={service ?? ""}>
      <div className={styles.need}>
        <span>{t(service ? `needs.nowhere.${service}` : "ask.placeNowhere")}</span>
        {service ? <a className={styles.quiet} href={service === "pages" ? PAGES_PATH : servicePath("messenger")} target="_blank" rel="noopener noreferrer">
          {t(`needs.open.${service}`)}<ArrowUpRightIcon size="small" aria-hidden="true" /></a> : null}
      </div>
    </div>
  );
}
