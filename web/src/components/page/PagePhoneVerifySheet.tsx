import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { AlarmIcon, CalendarIcon, CheckIcon, InfinityIcon, UserIcon, VerificationExpiredIcon, VerifiedIcon, X } from "@/icons/leafen";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "@/components/shell/PhoneSheet";
import { ReadFailed } from "@/components/ReadFailed";
import { personLabel } from "@/lib/peopleDirectory";
import type { Session } from "@/types";
import type { PageVerification } from "@/wikiWire.generated";
import { PageVerificationOwners, ownerName } from "./PageVerificationOwners";
import { VerifiedDateView } from "./PageVerifiedMenu";
import styles from "./PageVerification.module.css";
import {
  type PageVerificationChange, type PageVerificationFields, type PageVerificationStanding, readVerification, usePageVerificationStanding,
  useVerificationWrite,
} from "./pageVerificationWrite";
import { formatDate, formatMenuDay, localDayAfter, localDayOf, periodOf, VERIFY_PERIOD_DAYS, verifiedUntilDay } from "./verifyPeriods";
import { useVerifyOfferedInSheet } from "./verifyOffered";

/** What a page's head offers its phone "…" sheet for its verification: its row, and the sheet it opens. */
type PhoneVerifyOffer = { standing: PageVerificationStanding; open(): void };

const offers = new Map<string, PhoneVerifyOffer>();
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};
const changed = () => { for (const listener of listeners) listener(); };

/** The verification page `pageId`'s head offers its phone sheet, if any. */
export function usePhoneVerifyOffer(pageId: string | undefined) {
  return useSyncExternalStore(subscribe, () => pageId ? offers.get(pageId) : undefined, () => undefined);
}

type View = "main" | "expiry" | "date" | "owners";

/**
 * A page's verification on a phone:
 * "인증 추가 ›" among the head's rows of the page's "…" sheet, after "이동
 * 경로 보기", "인증됨" at its end once verified; pressed, the whole "인증
 * 구성" sheet over it, "완료" taking it back — "만료일 ›" ("없음" for none),
 * "소유자 ›" and a red "인증 정보 제거", faint while it isn't verified, with
 * who verified it last and on which day at its foot. "만료일 ›" opens the
 * periods, 90, 30 and 7 days, each with the day it ends, then 무기한 and 날짜
 * 선택; one pressed verifies it, the sheet staying, the period ticked and its
 * verification heading the sheet. The head registers it while it is drawn on a
 * phone for one who may verify (useVerifyOfferedInSheet); `sheet` is what to
 * draw beside it.
 */
export function usePhoneVerifySheet(page: PageVerificationFields, session: Session, onChange?: (change: PageVerificationChange) => void) {
  const offered = useVerifyOfferedInSheet(page.workspaceId);
  const standing = usePageVerificationStanding(page);
  const [view, setView] = useState<View | null>(null);
  useEffect(() => {
    if (!offered) return undefined;
    const offer: PhoneVerifyOffer = { standing, open: () => setView("main") };
    offers.set(page.id, offer);
    changed();
    return () => {
      if (offers.get(page.id) !== offer) return;
      offers.delete(page.id);
      changed();
    };
  }, [offered, page.id, standing]);
  return offered && view ? <PhoneVerifySheets page={page} session={session} onChange={onChange} view={view} onView={setView} /> : null;
}

function PhoneVerifySheets({ page, session, onChange, view, onView }: {
  page: PageVerificationFields;
  session: Session;
  onChange?: (change: PageVerificationChange) => void;
  view: View;
  onView(view: View | null): void;
}) {
  const { t } = useTranslation(["pageHeader", "common"]);
  const { failed, write } = useVerificationWrite(session, page, onChange);
  const [state, setState] = useState<PageVerification | null>(null);
  const [readFailed, setReadFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const menuRef = useRef<HTMLDivElement>(null);
  const organizationId = useProductPagesSelect((pages) => pages?.workspaces?.find(({ id }) => id === (page.workspaceId ?? pages?.workspaceId))?.organizationId ?? undefined);
  useEffect(() => {
    const controller = new AbortController();
    setReadFailed(false);
    void readVerification(session, page, controller.signal)
      .then((next) => { if (!controller.signal.aborted) setState(next); })
      .catch(() => { if (!controller.signal.aborted) setReadFailed(true); });
    return () => controller.abort();
  }, [attempt, page.databaseBlockId, page.id, session]);
  const standing = usePageVerificationStanding(page);
  // One that ran out stays on the page, to verify again from or take away.
  const verified = standing === "verified", held = standing !== "none";
  const expiresAt = held ? page.verificationExpiresAt ?? "" : "";
  const revision = () => state?.revision ?? page.wikiRevision ?? 0;
  const closeAll = () => onView(null);
  // A period verifies it from now, by the one who chose it, at once; the sheet stays (the server's verify keeps its owners).
  const verifyUntil = (until?: string) => {
    const at = revision();
    void write({ operation: "verify", ...(until ? { expiresAt: until } : {}) }, at, {
      wikiRevision: at, verifiedAt: new Date().toISOString(), verifiedBy: session.user.id, verificationExpiresAt: until ?? "",
    }).then((result) => { if (result) setState(result); });
  };
  const remove = () => {
    const at = revision();
    closeAll();
    void write({ operation: "unverify" }, at, { wikiRevision: at, verifiedAt: "", verifiedBy: "", verificationExpiresAt: "" });
  };
  const owners = state?.owners ?? [];
  const setOwners = (next: PageVerification["owners"]) => {
    if (!state) return;
    const before = state.owners;
    setState({ ...state, owners: next });
    void write({ operation: "setOwners", owners: next.map(({ userId }) => userId) }, state.revision).then((result) => {
      if (result) setState(result);
      else setState((current) => current && { ...current, owners: before });
    });
  };
  // Its owners as the desktop menu names them, the reader before any is named (who a verification names first).
  const first = owners[0] ? ownerName(owners[0]) : session.user.name || session.user.email;
  const ownerNames = owners.length > 1 ? t("verify.ownersMore", { name: first, count: owners.length - 1 }) : first;
  const verifier = owners.find((owner) => owner.userId === page.verifiedBy);
  const verifierName = verifier ? ownerName(verifier) : (page.verifiedBy === session.user.id ? session.user.name : "")
    || (page.verifiedBy ? personLabel(page.verifiedBy, undefined, false) : t("verify.someone"));
  const foot = held ? (
    <div className={styles.phoneFoot} data-page-verified-last>
      <div>{t("verify.lastVerified", { name: verifierName })}</div>
      <div>{formatDate(page.verifiedAt ?? "")}</div>
    </div>
  ) : null;
  const notes = <>
    {readFailed ? <ReadFailed message={t("verify.loadFailed")} onRetry={() => setAttempt((current) => current + 1)} /> : null}
    {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
  </>;
  const done = (to: View | null) => ({ label: t("common:actions.done"), onPress: () => onView(to) });
  const removeRow = <PhoneSheetRow more={false} danger icon={<X size="regular" />} label={t("verify.remove")} disabled={!held} onPress={remove}
    data={{ "data-page-verification-remove": "" }} />;
  const main = (
    <PhoneSheet size="screen" bodyClassName={styles.phoneScreen} title={t("verify.configure")} onClose={closeAll} action={done(null)} foot={foot} data={{ "data-page-verify-sheet": "main" }}>
      <PhoneSheetGroup>
        <PhoneSheetRow icon={<CalendarIcon size="regular" />} label={t("verify.expiry")} onPress={() => onView("expiry")}
          value={expiresAt ? formatMenuDay(localDayOf(expiresAt)) : t("verify.noExpiry")} data={{ "data-page-verified-expiry": "" }} />
        <PhoneSheetRow icon={<UserIcon size="regular" weight="fill" />} label={t("verify.owners")} value={ownerNames} onPress={() => onView("owners")}
          data={{ "data-page-verified-owners-row": "" }} />
        {removeRow}
      </PhoneSheetGroup>
      {notes}
    </PhoneSheet>
  );
  if (view === "main") return main;
  if (view === "owners") return <>{main}
    <PhoneSheet size="screen" bodyClassName={styles.phoneScreen} title={t("verify.owners")} onClose={closeAll} action={done("main")} data={{ "data-page-verify-sheet": "owners" }}>
      <div ref={menuRef}>
        <PageVerificationOwners session={session} organizationId={organizationId} workspaceId={page.workspaceId} pageId={page.id}
          owners={owners} editable={held && state !== null && !state.byProperty} menuRef={menuRef} onOwners={setOwners} />
      </div>
    </PhoneSheet>
  </>;
  const checked = verified ? periodOf(expiresAt) : "";
  const tick = (key: string) => checked === key ? <CheckIcon size="regular" /> : undefined;
  const expiry = (
    <PhoneSheet size="screen" bodyClassName={styles.phoneScreen} title={t("verify.expiry")} onClose={closeAll} action={done("main")} foot={foot} data={{ "data-page-verify-sheet": "expiry" }}>
      {held ? (
        <PhoneSheetGroup>
          <PhoneSheetRow more={false} icon={verified ? <VerifiedIcon size="regular" weight="fill" className={styles.phoneVerified} />
            : <VerificationExpiredIcon size="regular" />} label={t(verified ? "verify.verified" : "verify.expired")}
            onPress={() => {}} data={{ "data-page-verified-now": standing }} />
        </PhoneSheetGroup>
      ) : null}
      <PhoneSheetGroup label={t(verified ? "verify.again" : "verify.title")}>
        {VERIFY_PERIOD_DAYS.map((days) => (
          <PhoneSheetRow key={days} more={false} icon={<AlarmIcon size="regular" />} label={t("verify.forDays", { count: days, days })}
            description={t("verify.verifiedUntil", { date: formatMenuDay(localDayAfter(days)) })} value={tick(String(days))}
            onPress={() => verifyUntil(verifiedUntilDay(localDayAfter(days)))} data={{ "data-verify-period": String(days) }} />
        ))}
        <PhoneSheetRow more={false} icon={<InfinityIcon size="regular" />} label={t("verify.indefinitely")} value={tick("indefinite")}
          onPress={() => verifyUntil(undefined)} data={{ "data-verify-period": "indefinite" }} />
        <PhoneSheetRow more={false} icon={<CalendarIcon size="regular" />} label={t("verify.pickDate")} onPress={() => onView("date")}
          data={{ "data-verify-period": "choose" }} />
      </PhoneSheetGroup>
      {held ? <PhoneSheetGroup>{removeRow}</PhoneSheetGroup> : null}
      {notes}
    </PhoneSheet>
  );
  if (view === "expiry") return <>{main}{expiry}</>;
  return <>{main}{expiry}
    <PhoneSheet size="screen" bodyClassName={styles.phoneScreen} title={t("verify.pickDate")} onClose={closeAll} action={done("expiry")} data={{ "data-page-verify-sheet": "date" }}>
      <VerifiedDateView expiresAt={expiresAt} onPick={(day) => verifyUntil(verifiedUntilDay(day))} />
    </PhoneSheet>
  </>;
}
