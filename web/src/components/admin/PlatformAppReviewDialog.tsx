import { useId, useRef, useState, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AppCatalogNewer } from "@/appPlatformWire.generated";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { appDeveloperName } from "./administratorAppsApi";
import { AppOutsideNote } from "@/components/appMarket/AppOutsideNote";
import { changeWords, type AppChange } from "./appInstallWords";
import { AppPackageReadingBody } from "./AppPackageReading";
import { AppRowIcon } from "./AppRowIcon";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { PlatformAppAsks } from "./PlatformAppAsks";
import { PlatformAppBoxes } from "./PlatformAppBoxes";
import { PlatformAppFinalBoxes } from "./PlatformAppLinks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import { PlatformAppSummary } from "./PlatformAppSummary";
import { PlatformAppUnready } from "./PlatformAppUnready";
import { PlatformAppWho, type PlatformWhoChoice } from "./PlatformAppWho";
import { PlatformReviewCredentials } from "./PlatformReviewCredentials";
import { PlatformReviewGuests } from "./PlatformReviewGuests";
import type { PlatformGuestsLine, PlatformReviewedLink, PlatformUseNamed } from "./platformAppsApi";
import type { PlatformInstallAnswers } from "./platformAppsInstall";
import type { PlatformAskedBox, PlatformAskedLine, PlatformDriveFor, PlatformToGive, PlatformUnready, PlatformWho } from "./platformAskedApi";
import { ChevronRight } from "@/icons/leafen";
import type { Session } from "@/types";
import { seen } from "../../../../shared-web/src/askedWords";
import { fitsHereText } from "./selfUpdateWords";
import type { AppPackageReading } from "./useAppPackageRead";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import own from "./PlatformAppReview.module.css";

/** An app on the app platform as the platform read its package, before it is installed. */
export type PlatformReview = {
  /** The app's id. */
  id?: string;
  name: string;
  version: string;
  iconUrl?: string;
  developer?: string;
  /** The fingerprint of the key its package is signed by, "" for an unsigned one. */
  signedBy: string;
  /** Its source's license, as its manifest names it; none where it names none. */
  license?: string;
  /** What it asks, line by line, with the services it uses and the actions of other apps, theirs and its own, in full beside them. */
  asks: PlatformAskedLine[];
  /** The server is older than the list of what an app asks: it may ask more than its answer says. */
  olderServer?: boolean;
  uses: PlatformUseNamed[];
  links?: PlatformReviewedLink[];
  /** Whether Leafen's list reviewed it, what it reads of Leafen's, the boxes that open a part of it, and what of it wouldn't work here now. */
  reviewed?: boolean;
  reads?: readonly string[];
  boxes?: readonly PlatformAskedBox[];
  unready?: readonly PlatformUnready[];
  drive?: PlatformDriveFor;
  /** What the administrator is to give it once it is installed, by name. */
  toGive?: readonly PlatformToGive[];
  /** What its maker says it is for, and that this version changed. */
  description?: string;
  changes?: string;
  /** Who may use it once it is installed for the first time, unless the review says otherwise; none for an update, and from an older server. */
  who?: PlatformWho;
  /** The version installed now, and what installing this one does to it; none for an app that isn't there. */
  installedVersion?: string;
  change?: AppChange;
  /** What it asks of the guests it takes, a line to tick; none where it asks nothing. */
  guestLinks?: PlatformGuestsLine;
  /** Whether people may give it accounts of theirs, a line to tick; none where it asks for none anew. */
  peopleGive?: { ticked: boolean };
  revoked?: string;
  /** Its catalog's newest version, where this server is too old for that one. */
  newer?: AppCatalogNewer;
  /** Read from outside the lists — a package's file, a GitHub release — and so not reviewed by Leafen. */
  outside?: "file" | "github";
};

/** What the review was left at: what the install says, and who may use the app where people or groups were chosen. */
export type PlatformReviewed = PlatformInstallAnswers & { chosen?: { people: string[]; groups: string[] } };

type ReviewProps = {
  session: Session;
  review: PlatformReview;
  busy: boolean;
  error: string;
  onInstall: (answers: PlatformReviewed) => void;
  onClose: () => void;
};

/**
 * What an app on the app platform asks for, before it is installed or
 * updated: who made it, its version and whether Leafen reviewed it; what it
 * reads in Leafen, what goes out and who comes in, in a few rows
 * (PlatformAppSummary.tsx) with every line in full in the details
 * (PlatformAppAsks.tsx), where the key its package is signed by, its source's
 * license and what its maker says of it are too; the boxes that open a part of
 * it alone (PlatformAppBoxes.tsx); and, as it is first installed, who may use
 * it. All of it is Leafen's own words, made of the app's manifest: a name the
 * app gives stands apart in them. An unsigned package installs only with its
 * maker trusted, ticked here. One that takes guests has a line that allows its
 * invite links — or opens it to anyone with its address, which the line then
 * says in full, whether ticked or not —, ticked as the server says it may
 * start; an update has it only where it asks again. One that asks people for
 * accounts of theirs has a line that lets them give those, ticked. Until its package is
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
        {review ? <PlatformAppReviewBody key={read} {...props} review={review} titleId={titleId} entryRef={focusRef} />
          : reading ? <AppPackageReadingBody reading={reading} titleId={titleId} focusRef={focusRef} onClose={onClose} onAgain={onReadAgain} />
            : null}
      </section>
    </div>,
    document.body,
  );
}

function PlatformAppReviewBody({ session, review, busy, error, onInstall, onClose, titleId, entryRef }: ReviewProps & {
  titleId: string;
  /** The button of its foot the focus is on as it opens. */
  entryRef: RefObject<HTMLButtonElement | null>;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const [trusted, setTrusted] = useState(false);
  const { guestLinks, boxes = [], who } = review;
  const [guests, setGuests] = useState(guestLinks?.ticked === true);
  const [credentials, setCredentials] = useState(review.peopleGive?.ticked === true);
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const [ticked, setTicked] = useState<ReadonlySet<string>>(() => new Set(boxes.filter((box) => box.ticked).map((box) => box.door)));
  const [detailed, setDetailed] = useState(false);
  const [choice, setChoice] = useState<PlatformWhoChoice>({ of: who && who.of !== "everyone" ? "kept" : "everyone" });
  const [unchosen, setUnchosen] = useState(false);
  const detailsId = useId();
  const { change } = review;
  // The very package installed: there is nothing to install.
  const unchanged = change === "unchanged";
  const unsigned = !review.signedBy;
  // While "설치" is off the focus opens on "취소" beside it: left to the first control of the list, the window opened scrolled down to that, past all the app asks.
  const off = unsigned || Boolean(review.revoked);
  const asks = !unchanged && !review.revoked;
  const tick = (set: typeof setTicked) => (name: string, on: boolean) => set((current) => new Set(on ? [...current, name] : [...current].filter((each) => each !== name)));
  const why = review.uses.filter((use) => use.why);
  const guestBox = guestLinks && asks ? guestLinks : undefined;
  // An app that goes without them has a box for the part itself, which is this one too.
  const partBox = boxes.some((box) => box.door === "credentials"), credentialsOn = partBox ? ticked.has("credentials") : credentials;
  // What a box leaves off needs nothing set up, and comes of nothing people with no account do.
  const left = new Set(boxes.filter((box) => !ticked.has(box.door)).map((box) => box.door));
  const guestAlso = review.asks.map((line) => (line.kind !== "guestReaches" ? line
    : { ...line, items: line.items.filter((item) => !left.has(item.key === "hooks" ? "network.hooks" : "network.relay")) }))
    .filter((line) => line.items.some((item) => item.stands !== "shut")
      && (line.kind === "guestFiles" || line.kind === "guestMail" && !left.has("network.mail") || line.kind === "guestReaches"));
  const said = change ? review.changes : review.description;
  const chosen = choice.of === "some" ? { people: choice.people.map((person) => person.userId), groups: choice.groups.map((group) => group.ID) } : undefined;
  const nobody = Boolean(who && chosen && !chosen.people.length && !chosen.groups.length);
  const install = () => {
    setUnchosen(nobody);
    if (nobody) return;
    onInstall({
      trust: unsigned && trusted, ...(guestLinks ? { guests: guests ? guestLinks.yes : guestLinks.no } : {}), ...(opened.size ? { open: [...opened] } : {}),
      let: boxes.filter((box) => box.kind === "wide" && ticked.has(box.door)).map((box) => box.door),
      // An app's links with others are cut and let there, apart from its parts.
      close: boxes.filter((box) => !ticked.has(box.door) && box.door !== "links").map((box) => box.door),
      ...(who && choice.of !== "kept" ? { who: chosen ? "me" as const : choice.of === "me" ? "me" as const : "everyone" as const } : {}),
      ...(who && chosen ? { chosen } : {}),
      ...(review.peopleGive ? { credentials: credentialsOn ? "on" as const : "off" as const } : {}),
    });
  };
  return (
    <>
      <div className={reviewStyles.head}>
        <AppRowIcon className={rowStyles.memberAvatar} name={seen(review.name)} iconUrl={review.iconUrl} />
        <h2 id={titleId} className={`${styles.dialogTitle} ${own.title}`}>{sentenceWith((name) => t(change ? changeWords[change].title : "apps.review.title", { name }), [<Named key="name">{review.name}</Named>])}</h2>
      </div>
      <div className={styles.reviewMeta}>
        {review.reviewed === undefined || review.outside ? null : <span data-platform-app-review-reviewed={review.reviewed ? "true" : "false"}>{t(review.reviewed ? "apps.market.detail.reviewed" : "apps.market.detail.notReviewed")}</span>}
        {review.developer ? <span>{sentenceWith((developer) => t("apps.by", { developer }), [<Named key="maker">{appDeveloperName(review.developer, i18n.language)}</Named>])}</span> : null}
        <span>{t("apps.version", { version: review.version })}</span>
        {unsigned ? <span data-platform-app-signed="false">{t("apps.platform.unsigned")}</span> : null}
      </div>
      {review.outside ? <AppOutsideNote className={styles.note} /> : null}
      {review.revoked ? <p className={styles.note} role="alert" data-platform-app-review-revoked>{t("apps.platform.revoked", { reason: review.revoked })}</p> : null}
      {change ? (
        <p className={styles.note}>{t(changeWords[change].from, { current: review.installedVersion, next: review.version, version: review.version })}</p>
      ) : null}
      {review.newer ? <p className={styles.note} data-platform-app-review-newer={review.newer.version}>{fitsHereText(review.version, review.newer, t)}</p> : null}
      {review.olderServer ? <p className={styles.nameWarning} role="note" data-platform-app-review-older-server>{t("apps.platform.reviewOlderServer")}</p> : null}
      {unchanged ? null : <PlatformAppSummary asks={review.asks} update={Boolean(change)} guestsBelow={Boolean(guestBox)} onDetails={() => setDetailed(true)} />}
      <button type="button" className={own.toggle} aria-expanded={detailed} aria-controls={detailsId} data-platform-app-review-details
        onClick={() => setDetailed((now) => !now)}><ChevronRight size="tiny" aria-hidden="true" />{t("apps.platform.askDetails")}</button>
      {detailed ? (
        <div id={detailsId} className={own.details}>
          <PlatformAppAsks id={review.id ?? ""} asks={review.asks} uses={review.uses} links={review.links ?? []} />
          {why.length ? (
            <section className={own.group} data-platform-app-review-maker>
              <h3 className={styles.permissionGroupTitle}>{t("apps.platform.askMaker")}</h3>
              {why.map((use) => <p key={use.service} className={own.maker} dir="auto">{seen(use.why ?? "")}</p>)}
            </section>
          ) : null}
          <section className={own.group}>
            <h3 className={styles.permissionGroupTitle}>{t("apps.platform.askPackage")}</h3>
            <div className={styles.reviewMeta}>
              <span>{t("apps.kind.service-app")}</span>
              <span data-platform-app-signed={unsigned ? "false" : "true"}>{t(unsigned ? "apps.platform.unsigned" : "apps.platform.signed")}</span>
              {review.license ? <span data-platform-app-license>{t("apps.market.detail.license", { license: review.license })}</span> : null}
              {review.signedBy ? <span className={reviewStyles.key}>{t("apps.catalogs.key", { fingerprint: review.signedBy })}</span> : null}
            </div>
          </section>
        </div>
      ) : null}
      {said && !unchanged ? (
        <section className={own.group} data-platform-app-review-says={change ? "changes" : "description"}>
          <h3 className={styles.permissionGroupTitle}>{t(change ? "apps.platform.askMakerChanges" : "apps.platform.askMaker")}</h3>
          <p className={own.maker} dir="auto">{seen(said)}</p>
        </section>
      ) : null}
      {asks ? <PlatformAppBoxes kind="wide" boxes={boxes} reads={review.reads ?? []} reviewed={review.reviewed} ticked={ticked} busy={busy} onTick={tick(setTicked)} /> : null}
      {asks ? <PlatformAppFinalBoxes appId={review.id ?? ""} links={review.links ?? []} ticked={opened} busy={busy} onTick={tick(setOpened)} /> : null}
      {asks ? <PlatformAppBoxes kind="spare" boxes={boxes} reads={[]} ticked={ticked} busy={busy} onTick={tick(setTicked)} /> : null}
      {change || !asks ? null : who ? (
        <>
          <PlatformAppWho session={session} name={seen(review.name)} before={who} choice={choice} busy={busy} onChoose={(next) => { setUnchosen(false); setChoice(next); }} />
          {unchosen ? <div className={styles.error} role="alert">{t("apps.platform.whoPickFirst")}</div> : null}
        </>
      ) : (
        <>
          <div className={styles.permissionsTitle}>{t("apps.review.whoTitle")}</div>
          <p className={styles.note} data-platform-app-review-reach>{t("apps.platform.whoNote")}</p>
        </>
      )}
      {review.peopleGive && asks && !partBox ? <PlatformReviewCredentials checked={credentials} disabled={busy} onChange={setCredentials} /> : null}
      {guestBox ? (
        <PlatformReviewGuests line={guestBox} also={guestAlso} reads={review.reads ?? []} checked={guests} disabled={busy} onChange={setGuests} />
      ) : null}
      {asks ? (
        <PlatformAppUnready session={session} drive={review.drive} unready={(review.unready ?? []).filter((part) => !left.has(part.door))}
          toGive={(review.toGive ?? []).filter((each) => each.doors.some((door) => !left.has(door))).map((each) => each.name)}
          takesGuests={review.asks.some((line) => line.kind === "guests" || line.kind === "guestActions")} onLeave={onClose} />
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
          <button ref={entryRef} type="button" className={styles.primary} onClick={onClose}>{t("common:actions.close")}</button>
        ) : (
          <>
            <button ref={off ? entryRef : undefined} type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
            <button ref={off ? undefined : entryRef} type="button" className={styles.primary} disabled={busy || Boolean(review.revoked) || unsigned && !trusted}
              data-platform-app-review-install onClick={install}>
              {/* Its package comes from its catalog or GitHub, or goes up again, as it installs: that takes as long as it takes. */}
              {t(busy ? "apps.platform.installing" : change ? changeWords[change].action : "apps.review.install")}
            </button>
          </>
        )}
      </div>
    </>
  );
}
