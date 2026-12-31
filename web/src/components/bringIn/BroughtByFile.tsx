import type { Session } from "@/types";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { lazyScreen } from "@/lib/lazyScreen";
import styles from "./BringIn.module.css";

const BringInFlow = lazyScreen(() => import("./BringInFlow").then((module) => ({ default: module.BringInFlow })));

/**
 * What a Leafen file from another server brought in off, after its import: the
 * same window as a link's opens as the import ends on the screen, and again
 * from here. A file this server made has none (`id` is empty).
 */
export function BroughtByFile({ session, id, ended }: { session: Session; id: string; ended: boolean }) {
  const { t } = useTranslation("bringIn");
  const [open, setOpen] = useState(false);
  const before = useRef(ended);
  useEffect(() => {
    if (ended && !before.current && id) setOpen(true);
    before.current = ended;
  }, [ended, id]);
  if (!ended || !id) return null;
  return (
    <>
      <button type="button" className={`${styles.quiet} ${styles.byFile}`} onClick={() => setOpen(true)} data-bring-in-by-file={id}>{t("held.title")}</button>
      {open ? <BringInFlow session={session} asked={{ id }} onClose={() => setOpen(false)} /> : null}
    </>
  );
}
