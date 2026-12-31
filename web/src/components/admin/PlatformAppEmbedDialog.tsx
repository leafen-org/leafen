import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { useCopyNotice } from "@/lib/copyNotice";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { Session } from "@/types";
import { setPlatformEmbed, type PlatformApp, type PlatformEmbed } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppEmbedDialog.module.css";

/** A text as an attribute of the page's code holds it. */
const inAttribute = (text: string) => text.replace(/&/gu, "&amp;").replace(/"/gu, "&quot;").replace(/</gu, "&lt;");

/**
 * What a website's page has to show the app: the frame tells the app which
 * website it is on, and nothing else of the page, whatever the page itself
 * says of its links.
 */
const codeOf = (page: string, name: string) =>
  `<iframe src="${inAttribute(page)}" title="${inAttribute(name)}" referrerpolicy="strict-origin" style="width: 100%; height: 640px; border: 0"></iframe>`;

/**
 * The websites whose pages may show an app's screen (internal/platform/embed_sites.go):
 * named one by one, by the server's administrator alone, with the code their
 * pages have. Whoever opens it there is someone with no account, one signed in
 * to this server too. One taken away shows it no more, and whoever is there leaves.
 */
export function PlatformAppEmbedDialog({ session, app, embed, onChanged, onClose }: {
  session: Session;
  app: PlatformApp;
  embed: PlatformEmbed;
  onChanged(embed: PlatformEmbed): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId(), siteId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const copy = useCopyNotice();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: closeRef,
  });

  async function change(site: string, on: boolean) {
    setBusy(true);
    setFailed("");
    try {
      onChanged((await setPlatformEmbed(session, app.id, site, on)).embed);
      if (on) setTyped("");
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setBusy(false);
    }
  }

  async function remove(site: string) {
    if (await confirmAction({ message: t("apps.platform.embed.removeConfirm", { site }), detail: t("apps.platform.embed.removeConfirmDetail"),
      confirmLabel: t("apps.platform.embed.remove"), danger: true })) await change(site, false);
  }

  const code = embed.page ? codeOf(embed.page, app.name) : "";
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-embed>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.embed.dialogTitle", { name: app.name })}</h2>
        <p className={styles.note}>{t("apps.platform.embed.body")}</p>
        {app.addressOn ? null : <p className={styles.note} data-platform-app-embed-shut>{t("apps.platform.embed.shut")}</p>}
        {embed.sites.length ? (
          <ul className={own.sites} aria-label={t("apps.platform.embed.sites")}>
            {embed.sites.map((site) => (
              <li key={site} data-platform-app-embed-site={site}>
                <bdi dir="ltr">{site}</bdi>
                <button type="button" className={styles.secondary} disabled={busy} aria-label={t("apps.platform.embed.removeLabel", { site })}
                  onClick={() => void remove(site)}>{t("apps.platform.embed.remove")}</button>
              </li>
            ))}
          </ul>
        ) : null}
        {embed.sites.length >= embed.most ? <p className={styles.note}>{t("apps.platform.embed.full", { count: embed.most })}</p> : (
          <form className={own.add} onSubmit={(event) => { event.preventDefault(); if (typed.trim()) void change(typed.trim(), true); }}>
            <label htmlFor={siteId}>{t("apps.platform.embed.site")}</label>
            <input id={siteId} type="url" inputMode="url" autoComplete="off" spellCheck={false} dir="ltr" disabled={busy} value={typed} placeholder="https://www.example.com"
              aria-invalid={failed ? true : undefined} data-platform-app-embed-typed onChange={(event) => { setTyped(event.target.value); setFailed(""); }} />
            <button type="submit" className={styles.primary} disabled={busy || !typed.trim()}>{t("apps.platform.embed.add")}</button>
          </form>
        )}
        {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
        {!code ? <p className={styles.note} data-platform-app-embed-no-address>{t("apps.platform.embed.noAddress")}</p> : embed.sites.length ? (
          <div className={own.code}>
            <div>
              <h3 className={styles.permissionsTitle}>{t("apps.platform.embed.code")}</h3>
              <button type="button" className={styles.secondary} data-platform-app-embed-copy onClick={() => void copy(code)}>{t("apps.platform.embed.copy")}</button>
            </div>
            <code dir="ltr" data-platform-app-embed-code>{code}</code>
            <p className={styles.note}>{t("apps.platform.embed.codeHint")}</p>
          </div>
        ) : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} disabled={busy} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
