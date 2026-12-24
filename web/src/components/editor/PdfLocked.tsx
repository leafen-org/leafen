import { useState } from "react";
import { useTranslation } from "react-i18next";
import dialogButtons from "@/components/DialogButtons.module.css";
import { LockedDocumentIcon } from "@/icons/leafen";
import styles from "./PdfLocked.module.css";

/**
 * A PDF a password keeps shut, in the middle of its block's box: what it is
 * and a press to give its password, asked for there and again while it isn't
 * the file's. The password stays with the block's drawing (PdfPages).
 */
export function PdfLocked({ wrong, onGive }: { wrong: boolean; onGive: (password: string) => void }) {
  const { t } = useTranslation("blockItem");
  const [asking, setAsking] = useState(wrong);
  const [password, setPassword] = useState("");
  return <form className={styles.locked} data-pdf-locked onKeyDown={(event) => event.stopPropagation()}
    onSubmit={(event) => { event.preventDefault(); if (password) { onGive(password); setPassword(""); } }}>
    <LockedDocumentIcon className={styles.mark} aria-hidden="true" />
    <p className={styles.line} role={wrong ? "alert" : undefined}>{t(wrong ? "file.sealedWrong" : "pdf.locked")}</p>
    {asking ? <span className={styles.row}>
      <input className={styles.field} type="password" autoComplete="off" autoFocus aria-label={t("file.sealedPassword")}
        placeholder={t("file.sealedPassword")} value={password} onChange={(event) => setPassword(event.target.value)} />
      <button type="submit" className={dialogButtons.cancel} disabled={!password}>{t("file.sealedOpen")}</button>
    </span> : <button type="button" className={styles.unlock} onClick={() => setAsking(true)}>{t("pdf.unlock")}</button>}
  </form>;
}
