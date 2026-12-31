import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { VerificationExpiredIcon, VerifiedIcon, X } from "@/icons/leafen";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { verificationEndIn } from "@/lib/verificationEnd";
import styles from "./PageVerification.module.css";
import { formatDate, periodText, VERIFY_PERIODS, VerifyPeriodRows } from "./verifyPeriods";

/**
 * The "페이지 인증" menu's list, one for the page head's "인증 추가" and a
 * verification value's cell: over the periods, for one verified before, a
 * strip saying until when; under them, past a line, "인증 해제" and who
 * verified it last. What chooses a day is its owner's (`onChoose`).
 */
export function VerifyPageList({ now, checked, choosing, last, onVerify, onChoose, onRemove }: {
  /** Where its verification stands, in words; none for one never verified. */
  now?: { standing: "verified" | "expired"; words: string } | null;
  /** The period it was verified for, ticked. */
  checked?: string;
  /** Whether "날짜 선택" shows its field under the list. */
  choosing?: boolean;
  last?: { name: string; at?: string | null } | null;
  /** Verifies it from now until `end`, or indefinitely. */
  onVerify(end: Date | null): void;
  onChoose(): void;
  onRemove?: () => void;
}) {
  const { t } = useTranslation("pageHeader");
  const listRef = useRef<HTMLDivElement>(null);
  const title = t(now?.standing === "verified" ? "verify.again" : "verify.title");
  const picker = useNativeMenu({ items: onRemove ? [...VERIFY_PERIODS, "remove"] : VERIFY_PERIODS, open: true, menuRef: listRef,
    quietOnPointer: true, label: title, keyOf: (key) => key, textOf: (key) => key === "remove" ? t("verify.remove") : periodText(t, key),
    onAction: (key) => {
      if (key === "remove") onRemove?.();
      else if (key === "choose") onChoose();
      else onVerify(key === "indefinite" ? null : verificationEndIn(Number(key)));
    } });
  return <>
    {now ? (
      <div className={styles.verifyNow} data-verification-now={now.standing}>
        {now.standing === "verified" ? <VerifiedIcon size="regular" weight="fill" aria-hidden="true" />
          : <VerificationExpiredIcon size="regular" aria-hidden="true" />}
        <span>{now.words}</span>
      </div>
    ) : null}
    <div {...picker.menuProps} ref={listRef} className={styles.verifyList} data-verification-list>
      <div className={styles.menuTitle} aria-hidden="true">{title}</div>
      <VerifyPeriodRows state={picker.state} checked={checked} choosing={choosing} />
      {onRemove ? <>
        <div className={styles.verifyRule} role="separator" />
        <NativeMenuItem state={picker.state} itemKey="remove" className={`${styles.periodItem} ${styles.configDanger}`} data-verification-choice="remove">
          {({ labelProps }) => <>
            <X size="regular" className={styles.configIcon} aria-hidden="true" />
            <span {...labelProps}>{t("verify.remove")}</span>
          </>}
        </NativeMenuItem>
      </> : null}
    </div>
    {last ? (
      <div className={`${styles.configFoot} ${styles.verifyFoot}`} data-verification-foot>
        <div>{t("verify.lastVerified", { name: last.name })}</div>
        {last.at ? <div>{formatDate(last.at)}</div> : null}
      </div>
    ) : null}
  </>;
}
