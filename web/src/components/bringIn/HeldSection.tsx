import { ReadFailed } from "@/components/ReadFailed";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { HeldList } from "./HeldList";
import type { HeldRead } from "./useHeld";
import styles from "./BringIn.module.css";

/** What came in off, in its window's middle: `off` of it still, what it says over the list (`children`), and the list to choose from. Nothing where there is none. */
export function HeldSection({ things, off, title, children }: { things: HeldRead; off: number; title: string; children?: ReactNode }) {
  const { t } = useTranslation("bringIn");
  const { list, unread, read, chosen, setChosen, busy } = things;
  if (unread) return <ReadFailed message={t("held.readFailed")} onRetry={() => void read()} />;
  if (!list.length) return null;
  return (
    <section className={styles.section} data-bring-in-off={off}>
      {title ? <h3 className={`${styles.sectionTitle} ${styles.heldTitle}`}>{title}</h3> : null}
      {off ? <p className={styles.note}>{t("held.lead")}</p> : null}
      {children}
      <HeldList held={list} chosen={chosen} busy={busy} onChoose={setChosen} />
    </section>
  );
}

/** The window's foot: what came of the last press, and to turn on what is chosen or leave it for later. */
export function HeldFoot({ things, off, onClose }: { things: HeldRead; off: number; onClose(): void }) {
  const { t } = useTranslation("bringIn");
  const { said, busy, chosen, chosenCount, turnOn } = things;
  return (
    <>
      {said ? <p className={said.failed ? styles.failed : styles.said} role={said.failed ? "alert" : "status"} data-bring-in-said="">{said.text}</p> : null}
      {off ? (
        <>
          <button type="button" className={styles.secondary} onClick={onClose} data-icon-tip={t("held.laterAbout")} data-bring-in-later="">{t("held.later")}</button>
          <button type="button" className={styles.primary} disabled={busy || !chosen.size} onClick={() => void turnOn([...chosen])} data-bring-in-turn-on-chosen={chosen.size}>
            {busy ? t("held.turning") : chosenCount ? t("held.turnOn", { count: chosenCount }) : t("held.turnOnNone")}</button>
        </>
      ) : <button type="button" className={styles.primary} onClick={onClose} data-bring-in-done="">{t("brought.done")}</button>}
    </>
  );
}
