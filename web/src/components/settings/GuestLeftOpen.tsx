import { useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { GuestInviteLinkRow } from "@/components/page/GuestInviteLinkRow";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { webLinkKey, type GuestLeftOpenStore } from "@/lib/guestLeftOpen";
import { listed } from "@/lib/sentenceGap";
import styles from "./GuestLeftOpen.module.css";

const useLeftOpen = (store: GuestLeftOpenStore) => useSyncExternalStore(store.subscribe, store.get, store.get);

/** The line under the question before guests are taken out: what closes to them, and how many of their pages on the web don't. */
export function GuestLeftOpenLine({ store }: { store: GuestLeftOpenStore }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { webPages } = useLeftOpen(store);
  return webPages === null ? t("guestRemoveConfirmDetailWeb")
    : webPages === 0 ? t("guestRemoveConfirmDetail") : t("guestRemoveConfirmDetailOpen", { count: webPages });
}

/** Under it, the links that stay on, each turned off there: of the pages on the web, then those that let a guest in. */
export function GuestLeftOpenLinks({ store }: { store: GuestLeftOpenStore }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { webLinks, guestLinks, off, busy, error } = useLeftOpen(store);
  const turnedOff = <span className={styles.off} data-guest-left-off>{t("guestLeftOff")}</span>;
  return <div className={styles.links} data-guest-left-open>
    {webLinks.length > 0 ? <section aria-label={t("guestLeftWeb")}>
      <strong className={styles.title}>{t("guestLeftWeb")}</strong>
      {webLinks.map((link, index) => {
        const key = webLinkKey(link);
        const kinds = [...(link.site ? [t("guestLeftWebSite")] : []), ...(link.link ? [t("guestLeftWebLink")] : [])];
        return <div key={link.pageId ? key : index} className={styles.link} data-guest-left-web={link.pageId ?? ""}>
          <span className={styles.text}>
            <span>{link.pageId ? titleWithClosedMentions(link.title ?? "") || t("publicUntitled") : t("guestLeftWebClosed")}</span>
            <span className={styles.kind}>{listed(kinds)}</span>
          </span>
          {off.has(key) && link.pageId ? turnedOff : link.closable ? <button type="button" className={styles.turnOff} disabled={Boolean(busy)}
            data-guest-left-web-off onClick={() => void store.turnOffWeb(link)}>{t("guestLeftWebOff")}</button> : null}
        </div>;
      })}
    </section> : null}
    {guestLinks.length > 0 ? <section aria-label={t("guestLinksOn")}>
      <strong className={styles.title}>{t("guestLinksOn")}</strong>
      <p className={styles.note}>{t("guestLeftLinksNote")}</p>
      {guestLinks.map((link) => <GuestInviteLinkRow key={link.id} link={link} maker disabled={Boolean(busy)}
        onTurnOff={(turned) => void store.turnOffLink(turned)} off={off.has(link.id) ? turnedOff : undefined} />)}
    </section> : null}
    {error ? <p className={styles.error} role="alert">{error}</p> : null}
  </div>;
}
