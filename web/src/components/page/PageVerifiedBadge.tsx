import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Trans, useTranslation } from "react-i18next";
import { HoverTip } from "@/components/IconTipButton";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ReadFailed } from "@/components/ReadFailed";
import { VerificationExpiredIcon, VerifiedIcon } from "@/icons/leafen";
import { personName } from "@/lib/peopleDirectory";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { Session } from "@/types";
import type { PageVerification } from "@/wikiWire.generated";
import styles from "./PageVerification.module.css";
import {
  type PageVerificationChange, type PageVerificationFields, type PageVerificationValues, readVerification, usePageVerificationStanding, useVerificationWrite,
} from "./pageVerificationWrite";
import { PageVerificationOwners } from "./PageVerificationOwners";
import { VerifiedDateView, VerifiedExpiryView, VerifiedMainView, type VerifiedMenuView, VerifiedViewHead } from "./PageVerifiedMenu";
import { useBarRoom } from "./TopBarEditedTime";
import { formatVerifiedTime, verifiedUntilDay } from "./verifyPeriods";

// The bar width below which "인증됨" is its mark alone: its words
// show in a bar 783px wide or more and go at 782. The bar's, not the window's: the edited time goes at 1149 (useBarRoom).
const VERIFIED_WORDS_MIN_BAR_WIDTH = 783;

/**
 * A verified page's "인증됨", shown in the top bar right after
 * the page's path: its blue mark and the words in the bar's
 * gray, nothing over the title; a page opened in a peek shows none. A bar
 * short of room keeps the mark alone, starting where the path ends. Resting
 * on it, or the keys bringing the focus to it — given back as Escape closes
 * its menu, a ring round it — names who verified it and until when, their
 * picture by their name, in the dark tip 6px under it ("〈이름〉님이 무기한으로 인증", "…님이
 * 2026년 12월 30일 오전 12:00까지 인증"). Pressed, its "인증 구성" menu opens
 * under it, its start at the badge's, and turns in place to the screen a row
 * opens (PageVerifiedMenu): the day it ends, its owners, whom an expiring
 * verification reminds, and taking it away. A page its database's
 * Verification property verifies — a wiki's, or another database's — reads
 * and changes that value and its Owner's (`values`), its menu as live as any
 * page's. Once the verification ran out the page says so there, "인증
 * 만료됨" behind a dashed mark in the bar's faint gray, its tip and its menu
 * as they were, no period checked: a period picked verifies it again. A page
 * in the trash keeps the tip alone — "인증됨" there is a dimmed button whose
 * press opens nothing, the tip staying. Escape closing the menu rings the
 * badge and shows the tip, the pointer away.
 */
export function PageVerifiedBadge({
  page,
  session,
  organizationId,
  readOnly,
  inTrash = false,
  values,
  onChange,
}: {
  page: PageVerificationFields;
  session: Session;
  organizationId?: string;
  readOnly: boolean;
  /** The page is in the trash, or under a page that is: the badge says who verified it, nothing more. */
  inTrash?: boolean;
  /** Its database's Verification property verifies it: the menu writes that value and its Owner's. */
  values?: PageVerificationValues;
  onChange?: (change: PageVerificationChange) => void;
}) {
  const { t } = useTranslation("pageHeader");
  usePeopleDirectoryRevision();
  const [open, setOpen] = useState(false);
  const [view, setView] = useState<VerifiedMenuView>("main");
  const [state, setState] = useState<PageVerification | null>(null);
  const [readFailed, setReadFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const [wrapNode, setWrapNode] = useState<HTMLDivElement | null>(null);
  const holdWrap = useCallback((node: HTMLDivElement | null) => { wrapRef.current = node; setWrapNode(node); }, []);
  const roomy = useBarRoom(wrapNode, VERIFIED_WORDS_MIN_BAR_WIDTH);
  const badgeRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const { failed, write } = useVerificationWrite(session, page, onChange);
  const standing = usePageVerificationStanding(page);
  const held = standing !== "none";
  const opened = open && !inTrash;

  useEffect(() => {
    if (!opened) return;
    const controller = new AbortController();
    setReadFailed(false);
    void readVerification(session, page, controller.signal)
      .then((next) => { if (!controller.signal.aborted) setState(next); })
      .catch(() => {
        if (!controller.signal.aborted) { setState(null); setReadFailed(true); }
      });
    return () => controller.abort();
  }, [attempt, opened, page.databaseBlockId, page.id, page.verifiedAt, session]);

  const close = () => { setOpen(false); setView("main"); };
  const layer = useOverlayLayer(opened && held, { kind: "menu", ref: menuRef, inside: () => [wrapRef.current],
    onEscape: close, onOutsidePress: close });
  // Out of the bar, whose path cuts what spills over it: right under the badge.
  const place = usePopoverPlacement(menuRef, opened && held ? (size, viewport) => placeAround(
    popoverRectOf(badgeRef.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 0 }) : null,
  [opened, held, view], undefined, false);
  // Changeable by one who may edit it — a page its property verifies where
  // that value can be written; its rows don't wait for the read, so its first
  // row is lit from the start.
  const editable = !readOnly && (values ? true : !state?.byProperty);
  const owners = state?.owners ?? [];
  // The owners show as they are added or taken away; a refusal puts them back.
  const setOwners = (next: PageVerification["owners"]) => {
    if (!state) return;
    const before = state.owners;
    setState({ ...state, owners: next });
    const ids = next.map(({ userId }) => userId);
    if (values) {
      void values.setOwners?.(ids).then((written) => {
        if (!written) setState((current) => current && { ...current, owners: before });
      });
      return;
    }
    void write({ operation: "setOwners", owners: ids }, state.revision).then((result) => {
      if (result) setState(result);
      else setState((current) => current && { ...current, owners: before });
    });
  };
  // A new end verifies it again from now, by the one who chose it (the
  // server's verify keeps its owners); it shows at once, the menu staying.
  const verifyUntil = (expiresAt?: string) => {
    if (values) return values.verify(expiresAt);
    const revision = state?.revision ?? page.wikiRevision ?? 0;
    void write({ operation: "verify", ...(expiresAt ? { expiresAt } : {}) }, revision, {
      wikiRevision: revision, verifiedAt: new Date().toISOString(), verifiedBy: session.user.id, verificationExpiresAt: expiresAt ?? "",
    }).then((result) => { if (result) setState(result); });
  };
  if (!held) return null;
  const expired = standing === "expired";
  const words = t(expired ? "verify.expired" : "verify.verified");
  // The one who verified, an owner or not, by the name the people here know
  // (2026-11-10: one who wasn't an owner read "누군가").
  const verifier = owners.find((owner) => owner.userId === page.verifiedBy);
  const verifierName = verifier?.name || verifier?.email || personName(page.verifiedBy ?? "") || t("verify.someone");
  const expiresAt = page.verificationExpiresAt ?? "";
  const tip = (
    <Trans t={t} i18nKey={expiresAt ? "verify.verifiedUntilTip" : "verify.verifiedIndefinitelyTip"}
      values={{ name: verifierName, date: expiresAt ? formatVerifiedTime(expiresAt) : "" }}
      components={{ name: <VerifierMark userId={page.verifiedBy ?? ""} /> }} />
  );
  const titles: Record<Exclude<VerifiedMenuView, "main">, string> = {
    expiry: t("verify.expiry"), date: t("verify.pickDate"), owners: t("verify.owners"),
  };
  return (
    <div ref={holdWrap} className={styles.badgeWrap} data-compact={roomy ? undefined : ""}>
      <HoverTip label={<span className={styles.tipSentence}>{tip}</span>} widest keepOnPress={inTrash} keys className={styles.badgeTip}>
        <button ref={badgeRef} type="button" className={styles.badge} data-page-verified={standing} aria-label={words}
          aria-haspopup={inTrash ? undefined : "dialog"}
          aria-expanded={inTrash ? undefined : open} aria-disabled={inTrash || undefined}
          onClick={() => { if (!inTrash) { setView("main"); setOpen((current) => !current); } }}>
          {expired ? <VerificationExpiredIcon size="small" aria-hidden="true" />
            : <VerifiedIcon size="small" weight="fill" aria-hidden="true" />}
          <span>{words}</span>
        </button>
      </HoverTip>
      {opened && typeof document !== "undefined" ? createPortal((
        <div ref={menuRef} className={`${styles.menu} ${styles.configMenu}`} role="dialog" aria-label={words}
          style={{ position: "fixed", ...popoverPlacementStyle(place), zIndex: layer.zIndex }} onKeyDown={layer.onKeyDown}
          data-page-verified-menu data-view={view}>
          {view === "main" ? (
            <VerifiedMainView expiresAt={expiresAt} verifiedAt={page.verifiedAt ?? ""} verifierName={verifierName} owners={owners}
              editable={editable} onView={setView}
              onRemove={() => {
                const revision = state?.revision ?? page.wikiRevision ?? 0;
                close();
                if (values) return values.unverify();
                void write({ operation: "unverify" }, revision,
                  { wikiRevision: revision, verifiedAt: "", verifiedBy: "", verificationExpiresAt: "" });
              }} />
          ) : (
            <>
              <VerifiedViewHead title={titles[view]} onBack={() => setView(view === "date" ? "expiry" : "main")} onClose={close} />
              {view === "expiry" ? <VerifiedExpiryView expiresAt={expiresAt} onPick={verifyUntil} onChoose={() => setView("date")} />
                : view === "date" ? <VerifiedDateView expiresAt={expiresAt} onPick={(day) => verifyUntil(verifiedUntilDay(day))} />
                : <PageVerificationOwners session={session} organizationId={organizationId} workspaceId={page.workspaceId} pageId={page.id}
                  owners={owners} editable={editable && state !== null && (!values || Boolean(values.setOwners))} menuRef={menuRef} onOwners={setOwners} />}
            </>
          )}
          {readFailed ? <ReadFailed message={t("verify.loadFailed")} onRetry={() => setAttempt((current) => current + 1)} /> : null}
          {failed ? <p className={`${styles.error} ${styles.configError}`} role="alert">{failed}</p> : null}
        </div>
      ), document.body) : null}
    </div>
  );
}

/** Who verified a page in its tip: their picture by their name (18px, the name beside it). */
function VerifierMark({ userId, children }: { userId: string; children?: ReactNode }) {
  return (
    <span className={styles.tipPerson}>
      <PersonAvatar userId={userId} size={18} />
      {children}
    </span>
  );
}
