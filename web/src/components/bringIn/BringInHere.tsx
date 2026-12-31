import { LinkIcon } from "@/icons/leafen";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import type { Session } from "@/types";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { lazyScreen } from "@/lib/lazyScreen";
import browseStyles from "../import/ImportBrowse.module.css";
import type { BringInAsked } from "./BringInFlow";
import { looksLikeSharedLink } from "./bringInModel";
import styles from "./BringIn.module.css";

const BringInFlow = lazyScreen(() => import("./BringInFlow").then((module) => ({ default: module.BringInFlow })));

/** The import screen's own place for a link or a file shared from another Leafen: it opens the same window as the start screen's. `file` is one put on the screen's drop area. */
export function BringInHere({ session, file, onFileTaken, onChanged }: { session: Session; file?: File | null; onFileTaken?(): void; onChanged?(): void }) {
  const { t } = useTranslation("bringIn");
  const [link, setLink] = useState("");
  const [opened, setOpened] = useState<BringInAsked | null>(null);
  const asked = file ? { file } : opened;
  const look = () => { if (link.trim()) setOpened({ link: link.trim(), look: true }); };
  return (
    <section className={browseStyles.section} data-import-by-link="">
      <h3>{t("settings.title")}</h3>
      <p>{t("settings.about")}</p>
      <div className={styles.fieldRow}>
        <input className={styles.field} type="url" inputMode="url" value={link} aria-label={t("paste.field")} placeholder={t("paste.placeholder")} dir="ltr"
          autoComplete="off" autoCapitalize="off" spellCheck={false} onChange={(event) => setLink(event.target.value)}
          onKeyDown={(event) => { if (fieldEnter(event)) { event.preventDefault(); look(); } }} data-import-link="" />
        <button type="button" className={styles.primary} disabled={!link.trim()} onClick={look} data-import-link-look="">{t("paste.look")}</button>
      </div>
      {asked ? <BringInFlow session={session} asked={asked} onChanged={onChanged} onClose={() => { setOpened(null); onFileTaken?.(); onChanged?.(); }} /> : null}
    </section>
  );
}

/** Where apps are looked for: a link shared from a Leafen typed there leads to the same window; nothing for any other words. */
export function BringInOffered({ session, words }: { session: Session; words: string }) {
  const { t } = useTranslation("bringIn");
  const [asked, setAsked] = useState<BringInAsked | null>(null);
  if (!asked && !looksLikeSharedLink(words)) return null;
  return (
    <>
      <button type="button" className={styles.offered} onClick={() => setAsked({ link: words.trim(), look: true })} data-bring-in-offered="">
        <LinkIcon size="regular" aria-hidden="true" /><span>{t("entry")}</span></button>
      {asked ? <BringInFlow session={session} asked={asked} onClose={() => setAsked(null)} /> : null}
    </>
  );
}
