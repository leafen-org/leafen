import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { VerifiedIcon } from "@/icons/leafen";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import type { Session } from "@/types";
import headerStyles from "./PageHeader.module.css";
import styles from "./PageVerification.module.css";
import { useVerifyOffered } from "./verifyOffered";
import { usePhoneVerifySheet } from "./PagePhoneVerifySheet";
import { AppDateField } from "@/components/database/ScheduleFieldPickers";
import { type PageVerificationChange, type PageVerificationFields, usePageVerificationStanding, useVerificationWrite } from "./pageVerificationWrite";
import { localDayAfter, verifiedUntilDay } from "./verifyPeriods";
import { VerifyPageList } from "./VerifyPageList";

/**
 * The "Verify" a page someone can edit offers when its header is hovered,
 * until a day or indefinitely, while it is not verified: one whose
 * verification ran out is verified again from its bar's "인증 만료됨"
 * (PageVerifiedBadge), as one verified changes from there, but in a peek,
 * whose bar has no such mark (`unmarked`), from here. A wiki's page is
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
  unmarked = false,
  onChange,
}: {
  page: PageVerificationFields;
  session: Session;
  className?: string;
  unmarked?: boolean;
  onChange?: (change: PageVerificationChange) => void;
}) {
  const { t } = useTranslation("pageHeader");
  const [open, setOpen] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const [until, setUntil] = useState("");
  const wrapRef = useRef<HTMLDivElement>(null), menuRef = useRef<HTMLDivElement>(null);
  const { failed, write } = useVerificationWrite(session, page, onChange);
  const offered = useVerifyOffered(page.workspaceId);
  const phoneSheet = usePhoneVerifySheet(page, session, onChange);
  const standing = usePageVerificationStanding(page);
  const held = standing === "verified" || (standing === "expired" && !unmarked);
  const close = () => { setOpen(false); setChoosing(false); };
  usePopoverAppear(open && !held, menuRef, () => wrapRef.current);
  const layer = useOverlayLayer(open && !held, { kind: "menu", ref: menuRef, inside: () => [wrapRef.current],
    onEscape: close, onOutsidePress: close });
  // The page shows verified as the period is picked, by the one who picked it.
  const verify = (expiresAt?: string) => {
    close();
    void write({ operation: "verify", ...(expiresAt ? { expiresAt } : {}) }, page.wikiRevision ?? 0, {
      wikiRevision: page.wikiRevision ?? 0, verifiedAt: new Date().toISOString(), verifiedBy: session.user.id,
      verificationExpiresAt: expiresAt ?? "",
    });
  };
  if (held || !offered) return phoneSheet;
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
          <VerifyPageList choosing={choosing} onVerify={(end) => verify(end?.toISOString())} onChoose={() => setChoosing((current) => !current)} />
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
