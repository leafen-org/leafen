import { useState } from "react";
import { useTranslation } from "react-i18next";
import { displayDate } from "@/lib/displayDate";
import { ownWords } from "@/lib/textDirection";
import type { PlatformSetting } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppCertificate.module.css";

/**
 * The certificate trusted at an address the administrator set, under that
 * address: a server of a home's or a company's own has one no one known
 * signed. It is pasted as text, holds for this app at this address alone, and
 * is told from another by its fingerprint; one that ran out says so here.
 */
export function PlatformAppCertificate({ setting, busy, onSave }: {
  setting: Pick<PlatformSetting, "key" | "name" | "certificate">;
  busy: boolean;
  /** Saves what was pasted, "" to take the certificate back: "" once it is, or why it isn't. */
  onSave(certificate: string): Promise<string>;
}) {
  const { t } = useTranslation("serverConsole");
  const [text, setText] = useState<string | null>(null);
  const [refused, setRefused] = useState("");
  const given = setting.certificate;
  async function save(certificate: string) {
    const why = await onSave(certificate);
    setRefused(why);
    if (!why) setText(null);
  }
  return (
    <form className={own.certificate} data-platform-app-certificate={setting.key}
      onSubmit={(event) => { event.preventDefault(); if (text?.trim()) void save(text); }}>
      <div className={own.line}>
        <span className={styles.secretName}>
          {given ? (
            <>
              <strong>{t("apps.platform.certificate.given")}</strong>
              {given.certificates.map((each) => (
                <span key={each.fingerprint}>
                  <span {...ownWords()}>{each.by ? t("apps.platform.certificate.by", { name: each.name, by: each.by }) : each.name}</span>
                  {" · "}{t("apps.platform.certificate.until", { date: displayDate(each.until) })}
                  <br />SHA-256 <code className={own.fingerprint} dir="ltr">{each.fingerprint}</code>
                </span>
              ))}
              {given.why ? <span className={styles.unreadable} data-platform-app-certificate-ended={given.why}>{t("apps.platform.certificate.ended")}</span> : null}
            </>
          ) : <span>{t("apps.platform.certificate.note")}</span>}
        </span>
        {text === null ? (
          <button type="button" className={styles.secondary} disabled={busy} data-platform-app-certificate-open
            onClick={() => { setRefused(""); setText(""); }}>{t(given ? "apps.platform.certificate.change" : "apps.platform.certificate.add")}</button>
        ) : null}
        {given && text === null ? (
          <button type="button" className={styles.secondary} disabled={busy} data-platform-app-certificate-clear
            onClick={() => void save("")}>{t("apps.secrets.clear")}</button>
        ) : null}
      </div>
      {text !== null ? (
        <>
          <textarea rows={5} value={text} disabled={busy} autoFocus spellCheck={false} autoComplete="off" dir="ltr" placeholder="-----BEGIN CERTIFICATE-----"
            aria-label={t("apps.platform.certificate.label", { name: setting.name })} aria-invalid={refused ? true : undefined}
            onChange={(event) => { setText(event.target.value); setRefused(""); }} />
          <div className={own.actions}>
            <button type="submit" className={styles.primary} disabled={busy || !text.trim()}>{t("apps.secrets.save")}</button>
            <button type="button" className={styles.secondary} disabled={busy} onClick={() => { setText(null); setRefused(""); }}>{t("common:actions.cancel")}</button>
          </div>
        </>
      ) : null}
      {refused ? <p className={styles.error} role="alert">{refused}</p> : null}
    </form>
  );
}
