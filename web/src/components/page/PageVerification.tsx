import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ReadFailed } from "@/components/ReadFailed";
import { isPageBusyRefusal, usePageBusy } from "@/lib/pageBusy";
import { usePageFilling } from "@/lib/pageCopyProgress";
import { keepRowPageReads, readKeptRowPage } from "@/lib/keptRowPage";
import { isServerUnreachable } from "@/lib/serverReach";
import { useReadAgainWhenAnswered } from "@/lib/unansweredRead";
import type { Session } from "@/types";
import type { PageVerification } from "@/wikiWire.generated";
import styles from "./PageVerification.module.css";
import { errorField } from "@/lib/errorField";
import { type PageVerificationChange, type PageVerificationFields, type PageVerificationValues, readVerification } from "./pageVerificationWrite";
import { PageVerifiedBadge } from "./PageVerifiedBadge";
import { PageVerifyControl } from "./PageVerifyControl";

// A page's verification is drawn by its parts: the head's "인증 추가"
// (PageVerifyControl), the "인증됨" badge and its menu (PageVerifiedBadge) and
// the writes both send (pageVerificationWrite); this file reads a database's
// and a database page's verification for their heads.
export type { PageVerificationChange, PageVerificationFields, PageVerificationValues } from "./pageVerificationWrite";
export { PageVerifiedBadge } from "./PageVerifiedBadge";
export { PageVerifyControl } from "./PageVerifyControl";

/**
 * A database's verification, read as it opens as its own page, for its header to show.
 */
export function useDatabaseVerification(session: Session | null | undefined, pageId: string, blockId: string | undefined) {
  const [state, setState] = useState<PageVerification | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    setState(null);
    setFailed(false);
    if (!session || !blockId) return undefined;
    const controller = new AbortController();
    void readVerification(session, { id: pageId, databaseBlockId: blockId }, controller.signal)
      .then((next) => { if (!controller.signal.aborted) setState(next); })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); });
    return () => controller.abort();
  }, [attempt, blockId, pageId, session]);
  // An unread verification says so where its badge would be, rather than
  // look unverified.
  if (failed && blockId) return { failed: true as const, retry: () => setAttempt((current) => current + 1) };
  if (!state || !blockId) return null;
  const fields: PageVerificationFields = {
    // The page the database was opened on, whose block names it, even when
    // it shows a database kept on another page.
    id: pageId, databaseBlockId: blockId, wikiRevision: state.revision, verifiedAt: state.verifiedAt,
    verifiedBy: state.verifiedBy, verificationExpiresAt: state.verificationExpiresAt,
  };
  const onChange = (change: PageVerificationChange) => setState((current) => current && {
    ...current, revision: change.wikiRevision, verifiedAt: change.verifiedAt,
    verifiedBy: change.verifiedBy, verificationExpiresAt: change.verificationExpiresAt,
  });
  return { failed: false as const, fields, onChange };
}

const VERIFICATION_REFUSED_WAITS_MS = [500, 1_500, 4_000] as const;

/**
 * A database page's verification, read once: its "인증 추가" goes among the
 * head's options between the cover and the layout, and its badge after its path (RowPageVerifiedMark).
 */
export function useRowPageVerification(session: Session | null | undefined, rowId: string) {
  const [state, setState] = useState<PageVerification | null>(null);
  const [failed, setFailed] = useState(false);
  const [unanswered, setUnanswered] = useState(false);
  const [attempt, setAttempt] = useState(0);
  // A page refused a moment — one a copy is filling, as a template's
  // database copied into a page just made from it — is read
  // again before its read says it failed; one refused while it is known to
  // be held (lib/pageBusy.ts, lib/pageDatabaseCopies.ts) waits for the hold
  // to end, however long, and is read again then.
  const refusals = useRef({ rowId, count: 0 });
  if (refusals.current.rowId !== rowId) refusals.current = { rowId, count: 0 };
  const busy = usePageBusy(rowId);
  const filling = usePageFilling(rowId);
  const held = Boolean(busy) || filling;
  const heldNow = useRef(held);
  heldNow.current = held;
  const refusedHeld = useRef(false);
  useEffect(() => {
    if (held) {
      if (failed) refusedHeld.current = true;
      return;
    }
    if (!refusedHeld.current) return;
    refusedHeld.current = false;
    setAttempt((current) => current + 1);
  }, [failed, held]);
  useEffect(() => {
    if (!session) return;
    const controller = new AbortController();
    let again = 0;
    setState(null);
    setFailed(false);
    setUnanswered(false);
    void api.readPageVerification(session, rowId, controller.signal)
      .then((next) => {
        if (controller.signal.aborted) return;
        refusals.current.count = 0;
        setState(next);
        keepRowPageReads(session, rowId, { verification: next });
      })
      .catch(async (error: unknown) => {
        if (controller.signal.aborted) return;
        const status = errorField(error, "status"), refusedForHold = isPageBusyRefusal(error);
        const refused = refusedForHold || status === 403 || status === 404;
        if (refused && heldNow.current) { refusedHeld.current = true; return; }
        // One refused as held, the hold not known here yet, is asked for as long as it says so.
        if (refused && (refusedForHold || refusals.current.count < VERIFICATION_REFUSED_WAITS_MS.length)) {
          const wait = VERIFICATION_REFUSED_WAITS_MS[Math.min(refusals.current.count, VERIFICATION_REFUSED_WAITS_MS.length - 1)]!;
          refusals.current.count += 1;
          again = window.setTimeout(() => setAttempt((current) => current + 1), wait);
          return;
        }
        // Without the server it shows as the page kept it, and is read again
        // once it answers (keptRowPage.ts).
        if (!isServerUnreachable(error)) return setFailed(true);
        setUnanswered(true);
        const kept = (await readKeptRowPage(session, rowId))?.verification;
        if (kept && !controller.signal.aborted) setState(kept);
      });
    return () => {
      controller.abort();
      window.clearTimeout(again);
    };
  }, [attempt, rowId, session]);
  useReadAgainWhenAnswered(unanswered, () => setAttempt((current) => current + 1));
  if (!session) return null;
  if (failed) return { failed: true as const, retry: () => setAttempt((current) => current + 1) };
  if (!state) return null;
  const page: PageVerificationFields = {
    id: rowId, wikiRevision: state.revision, verifiedAt: state.verifiedAt,
    verifiedBy: state.verifiedBy, verificationExpiresAt: state.verificationExpiresAt,
  };
  const onChange = (change: PageVerificationChange) => setState((current) => current && {
    ...current, revision: change.wikiRevision, verifiedAt: change.verifiedAt,
    verifiedBy: change.verifiedBy, verificationExpiresAt: change.verificationExpiresAt,
  });
  return { failed: false as const, session, page, onChange, byProperty: state.byProperty };
}

type RowPageVerificationState = ReturnType<typeof useRowPageVerification>;

/** The database page's "인증 추가" among its head's options, for one who may verify it; `peek` where it opens over another page. */
export function rowPageVerifyControl(verification: RowPageVerificationState, readOnly: boolean, peek: boolean) {
  return verification && !verification.failed && !readOnly && !verification.byProperty ? (
    <PageVerifyControl page={verification.page} session={verification.session} unmarked={peek} onChange={verification.onChange} />
  ) : null;
}

/** Why the database page's verification couldn't be read, over its title. */
export function RowPageVerification({ verification }: { verification: RowPageVerificationState }) {
  const { t } = useTranslation("pageHeader");
  if (!verification?.failed) return null;
  return (
    <div className={styles.rowPage} data-row-page-verification>
      <ReadFailed message={t("verify.loadFailed")} onRetry={verification.retry} />
    </div>
  );
}

/**
 * The database page's "인증됨" after its path in its own top bar, as a page's
 * (PageVerifiedBadge); a peek shows none. One
 * its database's Verification property verifies changes as that value
 * (`values`, rowPageVerificationValues.ts).
 */
export function RowPageVerifiedMark({ verification, organizationId, readOnly, inTrash, values }: {
  verification: RowPageVerificationState;
  organizationId?: string;
  readOnly: boolean;
  /** The database page is in the trash: its badge says who verified it, nothing more. */
  inTrash?: boolean;
  values?: PageVerificationValues;
}) {
  if (!verification || verification.failed) return null;
  return (
    <PageVerifiedBadge page={verification.page} session={verification.session} organizationId={organizationId}
      readOnly={readOnly} inTrash={inTrash} values={values} onChange={verification.onChange} />
  );
}
