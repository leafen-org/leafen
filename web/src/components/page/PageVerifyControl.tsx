import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { VerifiedIcon } from "@/icons/leafen";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { useNativeMenu } from "@/lib/nativeMenu";
import type { Session } from "@/types";
import headerStyles from "./PageHeader.module.css";
import styles from "./PageVerification.module.css";
import { useVerifyOffered } from "./verifyOffered";
import { usePhoneVerifySheet } from "./PagePhoneVerifySheet";
import { AppDateField } from "@/components/database/ScheduleFieldPickers";
import { type PageVerificationChange, type PageVerificationFields, usePageVerificationStanding, useVerificationWrite } from "./pageVerificationWrite";
import { localDayAfter, periodText, verifiedUntilDay, VERIFY_PERIODS, VerifyPeriodRows } from "./verifyPeriods";

/**
 * The "Verify" a page someone can edit offers when its header is hovered:
 * verified until a day or indefinitely, again once its verification ran
 * out. A wiki's page is
 * verified with its wiki's Verification property instead. A touch screen's
 * head and a workspace guest's leave it out (verifyOffered.ts:
 * "아이콘 추가 · 커버 추가 · 댓글 추가" there; a member's mouse head keeps it at
 * every width, 640 to 1440, with a side peek open or not); a phone's is a row
 * of the page's "…" sheet (usePhoneVerifySheet), verified or not.
 */
export function PageVerifyControl({
  page,
  session,
  className = headerStyles.ctrlBtn,
  onChange,
}: {
  page: PageVerificationFields;
  session: Session;
  className?: string;
  onChange?: (change: PageVerificationChange) => void;
}) {
  const { t } = useTranslation("pageHeader");
  const [open, setOpen] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const [until, setUntil] = useState("");
  const wrapRef = useRef<HTMLDivElement>(null), menuRef = useRef<HTMLDivElement>(null), periodsRef = useRef<HTMLDivElement>(null);
  const { failed, write } = useVerificationWrite(session, page, onChange);
  const offered = useVerifyOffered(page.workspaceId);
  const phoneSheet = usePhoneVerifySheet(page, session, onChange);
  const verified = usePageVerificationStanding(page) === "verified";
  const close = () => { setOpen(false); setChoosing(false); };
  usePopoverAppear(open && !verified, menuRef, () => wrapRef.current);
  const layer = useOverlayLayer(open && !verified, { kind: "menu", ref: menuRef, inside: () => [wrapRef.current],
    onEscape: close, onOutsidePress: close });
  // The page shows verified as the period is picked, by the one who picked it.
  const verify = (expiresAt?: string) => {
    close();
    void write({ operation: "verify", ...(expiresAt ? { expiresAt } : {}) }, page.wikiRevision ?? 0, {
      wikiRevision: page.wikiRevision ?? 0, verifiedAt: new Date().toISOString(), verifiedBy: session.user.id,
      verificationExpiresAt: expiresAt ?? "",
    });
  };
  const picker = useNativeMenu({ items: VERIFY_PERIODS, open: open && !verified, menuRef: periodsRef, quietOnPointer: true,
    label: t("verify.title"), keyOf: key => key, textOf: key => periodText(t, key), onAction: key => {
      if (key === "choose") setChoosing(current => !current);
      else verify(key === "indefinite" ? undefined : verifiedUntilDay(localDayAfter(Number(key))));
    } });
  if (verified || !offered) return phoneSheet;
  return (
    <div ref={wrapRef} className={styles.verifyWrap}>
      <button type="button" className={className} data-page-header-control data-page-verify
        aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen((current) => !current)}>
        <VerifiedIcon size="tiny" weight="fill" aria-hidden="true" />
        <span>{t("addVerification")}</span>
      </button>
      {open ? (
        <div ref={menuRef} className={`${styles.menu} ${styles.verifyMenu}`} role="dialog" aria-label={t("verify.title")}
          style={{ zIndex: layer.zIndex }} onKeyDown={layer.onKeyDown} data-page-verify-menu>
          <div className={styles.menuTitle}>{t("verify.title")}</div>
          <div {...picker.menuProps} ref={periodsRef} className={styles.periodList}>
          <VerifyPeriodRows state={picker.state} choosing={choosing} />
          </div>
          {choosing ? (
            <div className={styles.untilRow}>
              {/* From tomorrow on. */}
              <AppDateField label={t("verify.pickDate")} value={until} min={localDayAfter(1)} emptyLabel={t("verify.pickDate")}
                onChange={setUntil} />
              <button type="button" className={styles.primary} disabled={!until}
                onClick={() => verify(verifiedUntilDay(until))}>
                {t("verify.untilAction")}
              </button>
            </div>
          ) : null}
          {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
        </div>
      ) : null}
    </div>
  );
}
