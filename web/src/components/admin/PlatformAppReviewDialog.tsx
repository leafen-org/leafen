import { useId, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { appDeveloperName } from "./administratorAppsApi";
import { AppOutsideNote } from "@/components/appMarket/AppOutsideNote";
import { changeWords, type AppChange } from "./appInstallWords";
import { AppPackageReadingBody } from "./AppPackageReading";
import { AppRowIcon } from "./AppRowIcon";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { PlatformAppUses } from "./PlatformAppUses";
import type { PlatformAgent, PlatformReach, PlatformUse, PlatformUseNamed } from "./platformAppsApi";
import type { AppPackageReading } from "./useAppPackageRead";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";

/** An app on the app platform as it is read before it is installed: from a catalog's entry or its package's file. */
export type PlatformReview = {
  name: string;
  version: string;
  iconUrl?: string;
  developer?: string;
  /** The fingerprint of the key its package is signed by, "" for an unsigned one. */
  signedBy: string;
  /** Its source's license, as its manifest names it; none where it names none. */
  license?: string;
  uses: PlatformUseNamed[];
  /** What it lets a person's agent do: by its actions from a file, whether at all from a catalog. */
  agent?: PlatformAgent | boolean | null;
  notices?: boolean;
  /** Its schedules by name from a file, how many from a catalog. */
  schedules?: string[] | number;
  /** The version installed now, and what installing this one does to it; none for an app that isn't there. */
  installedVersion?: string;
  change?: AppChange;
  installedUses?: PlatformUse[];
  /**
   * The outside addresses it reaches through Leafen, and those the version
   * installed reached, for an update — unknown for a list's entry, which
   * says where the new version reaches alone, so none is marked new there.
   */
  network?: PlatformReach[];
  installedNetwork?: PlatformReach[];
  /** The TCP and TLS addresses it opens, and what it asks each person to give it. */
  sockets?: PlatformReach[];
  credentials?: string[];
  /** The outside logins it asks for, and what its screen loads directly. */
  logins?: string[];
  direct?: string[];
  /** The calls outside services make to it, and where programs reach it. */
  webhooks?: string[];
  endpoints?: string[];
  publicEndpoints?: string[];
  tables?: string[];
  events?: string[];
  /** What its screen asks the browser for, and whether it keeps peer connections. */
  device?: string[];
  webrtc?: boolean;
  /** How many people with no account a room of it takes by a link, once the administrator lets it. */
  guests?: number;
  revoked?: string;
  /** Read from outside the lists — a package's file, a GitHub release — and so not reviewed by Leafen. */
  outside?: "file" | "github";
};

/** Whether the app reaches past Leafen, or lets something past it in: the review says where. */
const reachesOutside = (review: PlatformReview) => Boolean(
  review.network?.length || review.sockets?.length || review.credentials?.length || review.logins?.length || review.direct?.length
  || review.webhooks?.length || review.endpoints?.length || review.tables?.length || review.events?.length || review.device?.length
  || review.webrtc || review.guests);

type ReviewProps = {
  review: PlatformReview;
  busy: boolean;
  error: string;
  onInstall: (trustUnsigned: boolean) => void;
  onClose: () => void;
};

/**
 * What an app on the app platform asks for, before it is installed or
 * updated: who made it, its version, the key its package is signed by and
 * its source's license, what it does as the people at it, what it gives
 * their agents, and who may use it once installed. An unsigned package
 * installs only with its maker trusted, ticked here. Until its package is
 * read the same window says what is being read (AppPackageReading.tsx).
 */
export function PlatformAppReviewDialog({ review, reading, onReadAgain, ...props }: Omit<ReviewProps, "review"> & {
  /** The app's review, once read. */
  review: PlatformReview | null;
  /** Its package while it is read, before its review. */
  reading?: AppPackageReading | null;
  /** Choose another file, or read the release again, after a read failed. */
  onReadAgain?: () => void;
}) {
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const focusRef = useRef<HTMLButtonElement>(null);
  const { busy, onClose } = props;
  const read = review ? `${review.name}@${review.version}` : reading?.failure === undefined ? "reading" : "failed";
  // Reading, then its review, then a failure take the focus each as they show.
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: focusRef, focusKey: read,
  });
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-review={review ? "" : undefined}
      data-app-package-reading={review ? undefined : read}>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || read === "reading" || undefined}>
        {review ? <PlatformAppReviewBody key={read} {...props} review={review} titleId={titleId} installRef={focusRef} />
          : reading ? <AppPackageReadingBody reading={reading} titleId={titleId} focusRef={focusRef} onClose={onClose} onAgain={onReadAgain} />
            : null}
      </section>
    </div>,
    document.body,
  );
}

function PlatformAppReviewBody({ review, busy, error, onInstall, onClose, titleId, installRef }: ReviewProps & {
  titleId: string;
  installRef: RefObject<HTMLButtonElement | null>;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const [trusted, setTrusted] = useState(false);
  const { change } = review;
  const update = change !== undefined;
  // The very package installed: there is nothing to install.
  const unchanged = change === "unchanged";
  const unsigned = !review.signedBy;
  const agent = review.agent;
  const agentLines = agent && typeof agent === "object" ? [
    ...(agent.asks?.length ? [`${t("apps.platform.agentAsks")}: ${agent.asks.join(", ")}`] : []),
    ...(agent.does?.length ? [`${t("apps.platform.agentDoes")}: ${agent.does.join(", ")}`] : []),
  ] : [];
  const schedules = review.schedules;
  return (
    <>
      <div className={reviewStyles.head}>
        <AppRowIcon className={rowStyles.memberAvatar} name={review.name} iconUrl={review.iconUrl} />
        <h2 id={titleId} className={styles.dialogTitle}>{t(change ? changeWords[change].title : "apps.review.title", { name: review.name })}</h2>
      </div>
      <div className={styles.reviewMeta}>
        <span>{t("apps.kind.service-app")}</span>
        {review.developer ? <span>{t("apps.by", { developer: appDeveloperName(review.developer, i18n.language) })}</span> : null}
        <span>{t("apps.version", { version: review.version })}</span>
        <span data-platform-app-signed={unsigned ? "false" : "true"}>{t(unsigned ? "apps.platform.unsigned" : "apps.platform.signed")}</span>
        {review.license ? <span data-platform-app-license>{t("apps.market.detail.license", { license: review.license })}</span> : null}
      </div>
      {review.signedBy ? (
        <div className={styles.reviewMeta}>
          <span className={reviewStyles.key}>{t("apps.catalogs.key", { fingerprint: review.signedBy })}</span>
        </div>
      ) : null}
      {review.outside ? <AppOutsideNote className={styles.note} /> : null}
      {review.revoked ? <p className={styles.note} role="alert" data-platform-app-review-revoked>{t("apps.platform.revoked", { reason: review.revoked })}</p> : null}
      {change ? (
        <p className={styles.note}>{t(changeWords[change].from, { current: review.installedVersion, next: review.version, version: review.version })}</p>
      ) : null}
      <PlatformAppUses uses={review.uses} was={update ? review.installedUses : undefined} outside={Boolean(review.network?.length || review.sockets?.length)} />
      {/* What its agent part lets: its actions from a file, of which an agent only reads where none change; whether at all from a catalog. */}
      {agentLines.length ? agentLines.map((line) => <p key={line} className={styles.note}>{line}</p>)
        : agent ? <p className={styles.note}>{t(typeof agent === "object" ? "apps.platform.agentReads" : "apps.platform.agentSome")}</p> : null}
      {review.notices ? <p className={styles.note}>{t("apps.platform.sendsNotices")}</p> : null}
      {Array.isArray(schedules) && schedules.length ? <p className={styles.note}>{`${t("apps.platform.schedules")}: ${schedules.join(", ")}`}</p>
        : typeof schedules === "number" && schedules > 0 ? <p className={styles.note}>{t("apps.platform.scheduleCount", { count: schedules })}</p> : null}
      {reachesOutside(review) ? (
        <>
          <div className={styles.permissionsTitle}>{t("apps.platform.reviewNetwork")}</div>
          <ul className={styles.permissions} data-platform-app-review-network>
            {(review.sockets ?? []).map((socket) => (
              <li key={socket.url}>
                {[socket.setting ? t("apps.platform.socketAtSetting", { name: socket.setting, kind: socket.url.split(":")[0] }) : socket.url,
                  ...(socket.privateNetwork ? [t("apps.platform.privateNetwork")] : [])].join(" · ")}
              </li>
            ))}
            {review.credentials?.length ? <li>{t("apps.platform.reviewCredentials", { names: review.credentials.join(", ") })}</li> : null}
            {review.logins?.length ? <li>{t("apps.platform.reviewLogins", { names: review.logins.join(", ") })}</li> : null}
            {review.direct?.length ? <li>{t("apps.platform.reviewDirect", { names: review.direct.join(", ") })}</li> : null}
            {review.webhooks?.length ? <li>{t("apps.platform.reviewWebhooks", { names: review.webhooks.join(", ") })}</li> : null}
            {review.endpoints?.length ? <li>{t("apps.platform.reviewEndpoints", { names: review.endpoints.join(", ") })}</li> : null}
            {review.publicEndpoints?.length
              ? <li>{t("apps.platform.reviewPublicEndpoints", { names: review.publicEndpoints.join(", ") })}</li> : null}
            {review.tables?.length ? <li>{t("apps.platform.reviewTables", { names: review.tables.join(", ") })}</li> : null}
            {review.events?.length ? <li>{t("apps.platform.reviewEvents", { names: review.events.join(", ") })}</li> : null}
            {review.device?.length ? <li>{t("apps.platform.reviewDevice", { names: review.device.join(", ") })}</li> : null}
            {review.webrtc ? <li>{t("apps.platform.reviewWebRTC")}</li> : null}
            {review.guests ? <li>{t("apps.platform.reviewGuests", { count: review.guests })}</li> : null}
            {(review.network ?? []).map((reach) => {
              const fresh = update && review.installedNetwork !== undefined
                && !review.installedNetwork.some((was) => was.url === reach.url && !!was.privateNetwork === !!reach.privateNetwork);
              return (
                <li key={reach.url}>
                  {[reach.url, ...(reach.privateNetwork ? [t("apps.platform.privateNetwork")] : []),
                    ...(reach.secrets?.length ? [t("apps.platform.reviewSecrets", { names: reach.secrets.join(", ") })] : []),
                    ...(fresh ? [t("apps.platform.reviewNew")] : [])].join(" · ")}
                </li>
              );
            })}
          </ul>
          {[...(review.network ?? []), ...(review.sockets ?? [])].some((reach) => reach.privateNetwork) ? <p className={styles.note}>{t("apps.platform.privateNetworkNote")}</p> : null}
        </>
      ) : null}
      {!update ? (
        <>
          <div className={styles.permissionsTitle}>{t("apps.review.whoTitle")}</div>
          <p className={styles.note} data-platform-app-review-reach>{t("apps.platform.whoNote")}</p>
        </>
      ) : null}
      {error ? <div className={styles.error} role="alert">{error}</div> : null}
      <div className={styles.dialogActions}>
        {unsigned && !review.revoked && !unchanged ? (
          <label className={styles.acknowledge}>
            <input type="checkbox" checked={trusted} disabled={busy} data-platform-app-review-trust onChange={(event) => setTrusted(event.target.checked)} />
            {t("apps.platform.trustUnsigned")}
          </label>
        ) : null}
        {unchanged ? (
          <button ref={installRef} type="button" className={styles.primary} onClick={onClose}>{t("common:actions.close")}</button>
        ) : (
          <>
            <button type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
            <button ref={installRef} type="button" className={styles.primary} disabled={busy || Boolean(review.revoked) || unsigned && !trusted}
              data-platform-app-review-install onClick={() => onInstall(unsigned && trusted)}>
              {/* Its package comes from its catalog or GitHub, or goes up again, as it installs: that takes as long as it takes. */}
              {t(busy ? "apps.platform.installing" : change ? changeWords[change].action : "apps.review.install")}
            </button>
          </>
        )}
      </div>
    </>
  );
}
