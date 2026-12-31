import { useId, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AppPackageReview } from "@/appPlatformWire.generated";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";
import { formatFileSize } from "../database/files";
import { appMaker, appText, makerText } from "./administratorAppsApi";
import { AppAgentChanges } from "./AppAgentChanges";
import { AppDataChanges } from "./AppDataChanges";
import { AppPackageReadingBody } from "./AppPackageReading";
import { AppDroppedPermissions, AppPermissionList, useRevealedLineFocus } from "./AppPermissionList";
import { AppOutsideNote } from "@/components/appMarket/AppOutsideNote";
import { changeWords } from "./appInstallWords";
import { AppRowIcon } from "./AppRowIcon";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { permissionChanges } from "./appPermissionWords";
import { fitsHereText } from "./selfUpdateWords";
import type { AppPackageReading } from "./useAppPackageRead";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";

type ReviewProps = {
  review: AppPackageReview;
  busy: boolean;
  /** The app is in the trash: it comes back first, so nothing installs over it. */
  inTrash: boolean;
  error: string;
  /** personCredentials: whether people may give the app their own account details, for an app that asks for them. */
  onInstall: (acceptDataRemovals: boolean, personCredentials?: boolean) => void;
  onClose: () => void;
};

/**
 * What an uploaded app asks for, before it is installed: who made it, how
 * far it is trusted, its address, and what it can do in plain words, by what
 * that is about, the widest first. An update says which version it replaces and whether
 * the list changed and what it changes in the app's data; installing
 * approves exactly this list. Until its package is read the same window says
 * what is being read (AppPackageReading.tsx).
 */
export function AppPackageReviewDialog({ review, reading, onReadAgain, returnFocusRef, ...props }: Omit<ReviewProps, "review"> & {
  /** The package's review, once read. */
  review: AppPackageReview | null;
  /** The package while it is read, before its review. */
  reading?: AppPackageReading | null;
  /** Choose another file, or read the catalog's app again, after a read failed. */
  onReadAgain?: () => void;
  /** What opened it when the review came after reading a file ("앱 파일로 설치"): the focus goes back there. */
  returnFocusRef?: RefObject<HTMLElement | null>;
}) {
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const focusRef = useRef<HTMLButtonElement>(null);
  const { busy, onClose } = props;
  // Reading, then its review, then a failure take the focus each as they show.
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: focusRef,
    returnFocusRef, focusKey: review?.packageHash ?? (reading?.failure === undefined ? "reading" : "failed"),
  });
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-app-review={review ? "" : undefined}
      data-app-package-reading={review ? undefined : reading?.failure === undefined ? "reading" : "failed"}>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || (!review && reading?.failure === undefined) || undefined}>
        {review ? <AppPackageReviewBody key={review.packageHash} {...props} review={review} titleId={titleId} entryRef={focusRef} />
          : reading ? <AppPackageReadingBody reading={reading} titleId={titleId} focusRef={focusRef} onClose={onClose} onAgain={onReadAgain} />
            : null}
      </section>
    </div>,
    document.body,
  );
}

function AppPackageReviewBody({ review, busy, inTrash, error, onInstall, onClose, titleId, entryRef }: ReviewProps & {
  titleId: string;
  /** The button of its foot the focus is on as it opens. */
  entryRef: RefObject<HTMLButtonElement | null>;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const [acknowledged, setAcknowledged] = useState(review.trust === "builtin" || review.trust === "catalog");
  const changes = review.dataChanges ?? [];
  const removes = changes.some((change) => change.destructive);
  const [removalsAccepted, setRemovalsAccepted] = useState(false);
  const acknowledging = !review.revoked && (review.trust === "signed" || review.trust === "unsigned");
  // An app that asks people for their own account details has that on with
  // its approval, as the review says; the administrator may turn it off here,
  // or later.
  const asksCredentials = review.permissions.some((permission) => permission.kind === "personCredential");
  const [personCredentials, setPersonCredentials] = useState(true);
  const name = appText(review.name, i18n.language);
  const update = review.installed ?? null;
  // What installing it does to the installed app, as the server reckons the
  // versions: an update, the same version again, an earlier one, or nothing
  // at all for the very package installed (2026-11-12: the same version was
  // called "업데이트").
  const change = update ? update.change || "update" : null;
  const unchanged = change === "unchanged";
  // An update shows what it changes; what stays is there to open.
  const [allShown, setAllShown] = useState(update === null);
  const { within: allLines, reveal: revealAll } = useRevealedLineFocus<HTMLDivElement>();
  const changed = update !== null && update.permissionsHash !== review.permissionsHash;
  const order = { high: 0, medium: 1, low: 2 } as const;
  const permissions = [...review.permissions].sort((left, right) => order[left.risk] - order[right.risk]);
  // An update marks the lines it adds and lists those it drops, against the
  // installed version's (2026-10-16: it said only that the list changed);
  // access to a person's data changes in place, up or down (permissionChanges).
  const { added, dropped } = permissionChanges(update?.permissions ?? [], update ? permissions : []);
  const isAdded = new Set(added);
  const linesChanged = dropped.length > 0 || added.length > 0;
  // While "설치" is off as the window opens the focus is on "취소" beside it: left to the list's first control, the window opened scrolled down to that.
  const [offAtFirst] = useState(inTrash || Boolean(review.revoked) || !acknowledged || Boolean(review.needsLeafen) || removes);
  return (
    <>
      {/* The package's own icon, as its row shows once installed, or its first letter. */}
      <div className={reviewStyles.head}>
        <AppRowIcon className={rowStyles.memberAvatar} name={name} iconUrl={review.iconUrl} />
        <h2 id={titleId} className={styles.dialogTitle}>
          {t(change ? changeWords[change].title : "apps.review.title", { name })}
        </h2>
      </div>
      <div className={styles.reviewMeta}>
        {review.trust === "builtin" ? null : (
          <span data-app-review-by>{makerText(
            appMaker(review.developer.name, { claimed: Boolean(review.developerLooksLike), outside: review.trust !== "catalog" }, i18n.language), t)}</span>
        )}
        <span>{t("apps.version", { version: review.version })}</span>
        <span data-app-trust={review.trust}>{t(`apps.trust.${review.trust}`)}</span>
      </div>
      <div className={styles.reviewMeta}>
        <span>{t("apps.review.address", { slug: review.slug, address: pagesAddress(`/apps/${review.slug}`) })}</span>
        <span>{t("apps.review.files", { count: review.fileCount, size: formatFileSize(review.size) })}</span>
      </div>
      {/* The key its signature was checked against, to compare with what its
          maker publishes; an unsigned package has none (appDeveloper). A line
          of its own, its label beside the start of the whole fingerprint,
          which breaks within the window's width. */}
      {review.developer.keyFingerprint ? (
        <div className={styles.reviewMeta}>
          <span className={reviewStyles.key} data-app-review-key>{t("apps.catalogs.key", { fingerprint: review.developer.keyFingerprint })}</span>
        </div>
      ) : null}
      {/* A package from outside the lists — its file, a GitHub release — says what that means. */}
      {review.trust === "signed" || review.trust === "unsigned" ? <AppOutsideNote plugin className={styles.note} /> : null}
      {review.revoked ? (
        <p className={styles.note} role="alert" data-app-review-revoked>
          {t("apps.review.revoked", { reason: review.revokedReason ?? "" })}
        </p>
      ) : (
        <>
          {update && change ? (
            <p className={styles.note} data-app-review-update={change}>
              {t(changeWords[change].from, { current: update.version, next: review.version, version: review.version })}
            </p>
          ) : null}
          {changed ? (
            <p className={styles.note} data-app-review-changed>
              {t(linesChanged ? "apps.review.permissionsChanged" : "apps.review.permissionsDetailsChanged")}
            </p>
          ) : update && !unchanged ? <p className={styles.note} data-app-review-same>{t("apps.review.permissionsSame")}</p> : null}
          {review.nameLooksLike ? (
            <p className={styles.nameWarning} data-app-review-name-looks-like>{t("apps.review.nameLooksLike", {
              name: review.nameLooksLike === "Leafen" ? t("apps.review.leafen") : review.nameLooksLike,
            })}</p>
          ) : null}
          {/* A maker that passes for Leafen, or for one of its apps' makers, on a
              package Leafen didn't give: the name is the package's own word. */}
          {review.developerLooksLike ? (
            <p className={styles.nameWarning} data-app-review-maker-looks-like>{t("apps.review.makerLooksLike", {
              name: review.developerLooksLike === "Leafen" ? t("apps.review.leafen") : review.developerLooksLike,
            })}</p>
          ) : null}
          {review.newer ? <p className={styles.note} data-app-review-newer={review.newer.version}>{fitsHereText(review.version, review.newer, t)}</p> : null}
          {review.needsLeafen ? (
            <p className={styles.note} data-app-review-needs-leafen>{t("apps.review.needsLeafen", { version: review.needsLeafen })}</p>
          ) : null}
          {allShown ? (
            <>
              <div className={styles.permissionsTitle}>{t("apps.review.permissionsTitle")}</div>
              {permissions.length ? (
                <AppPermissionList ref={allLines} permissions={permissions} t={t} language={i18n.language}
                  added={changed ? (permission) => isAdded.has(permission) : undefined} />
              ) : <p className={styles.note}>{t("apps.review.noPermissions")}</p>}
            </>
          ) : (
            <>
              {added.length ? (
                <>
                  <div className={styles.permissionsTitle}>{t("apps.review.permissionsAdded")}</div>
                  <AppPermissionList permissions={added} t={t} language={i18n.language} />
                </>
              ) : null}
              {permissions.length ? (
                <button type="button" className={styles.permissionsMore} style={{ marginInlineStart: 0 }} data-app-permissions-all
                  onClick={(event) => { setAllShown(true); revealAll(event); }}>{t("apps.review.showAllPermissions")}</button>
              ) : null}
            </>
          )}
          <AppDroppedPermissions permissions={dropped} t={t} language={i18n.language} />
          <AppAgentChanges changes={review.agentChanges ?? []} />
          <AppDataChanges changes={changes} accepted={removalsAccepted} busy={busy} onAccept={setRemovalsAccepted} />
          {/* Who it reaches once installed, approved with it: every organization's members (guests
              never), within the permissions above, until an organization turns it off in its own settings. */}
          {!update ? (
            <>
              <div className={styles.permissionsTitle}>{t("apps.review.whoTitle")}</div>
              <p className={styles.note} data-app-review-reach>{t("apps.review.whoNote")}</p>
              {review.narrowBefore ? <p className={styles.note} data-app-review-narrow>{t("apps.review.whoBefore", { count: review.narrowBefore })}</p> : null}
            </>
          ) : null}
          {!update && asksCredentials ? (
            <>
              <div className={styles.permissionsTitle}>{t("apps.credentials.title")}</div>
              <label className={styles.acknowledge}>
                <input type="checkbox" checked={personCredentials} disabled={busy} data-app-review-credentials
                  onChange={(event) => setPersonCredentials(event.target.checked)} />
                {t("apps.credentials.enabled", { context: "plugin" })}
              </label>
              <p className={styles.note}>{t("apps.review.credentialsNote")}</p>
            </>
          ) : null}
        </>
      )}
      {inTrash ? <div className={styles.error} role="alert">{t("apps.review.inTrash")}</div> : null}
      {error ? <div className={styles.error} role="alert">{error}</div> : null}
      {/* Why "설치" is off while the check beside it waits (2026-12-02: it went off with no word). Once
          checked the line keeps its room, so the check and the button beside it stay where the press was
          (2026-12-09: a short update window shrank and moved them up 29px). */}
      {acknowledging && !unchanged ? (
        <p className={`${styles.note} ${acknowledged ? reviewStyles.keptRoom : ""}`} aria-hidden={acknowledged || undefined}
          data-app-review-why-off={acknowledged ? undefined : ""}>
          {t(change ? changeWords[change].acknowledge : "apps.review.acknowledgeFirst")}
        </p>
      ) : null}
      <div className={styles.dialogActions}>
        {/* What "설치" waits for stands beside it at the window's foot, in
            sight however long the review above (2026-11-08: under the fold,
            the button showed off with no reason). */}
        {acknowledging && !unchanged ? (
          <label className={styles.acknowledge}>
            <input type="checkbox" checked={acknowledged} disabled={busy} data-app-review-acknowledge
              onChange={(event) => setAcknowledged(event.target.checked)} />
            {t("apps.review.unreviewedWarning")}
          </label>
        ) : null}
        {/* The very package installed has nothing to install: the window only closes. */}
        {unchanged ? (
          <button ref={entryRef} type="button" className={styles.primary} data-app-review-close onClick={onClose}>{t("common:actions.close")}</button>
        ) : (<>
          <button ref={offAtFirst ? entryRef : undefined} type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button ref={offAtFirst ? undefined : entryRef} type="button" className={styles.primary}
            disabled={busy || inTrash || Boolean(review.revoked) || !acknowledged || Boolean(review.needsLeafen) || removes && !removalsAccepted} data-app-review-install
            onClick={() => onInstall(removes && removalsAccepted, !update && asksCredentials ? personCredentials : undefined)}>
            {t(change ? changeWords[change].action : "apps.review.install")}
          </button>
        </>)}
      </div>
    </>
  );
}

