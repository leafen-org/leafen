import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { QuestionCircleIcon } from "@/icons/leafen/automationIcons";
import { guideSectionUrl } from "@/lib/guideSections";
import styles from "./TopBarShareHead.module.css";

/** Where the share window's help goes: Leafen's own guide, at its share menu. */
const SHARING_GUIDE = guideSectionUrl("sharing");
/** Where a touch screen's invite step's help goes: the guide's chapter on inviting someone. */
export const INVITE_GUIDE = guideSectionUrl("invite");

/**
 * The share window's head on a computer: its 공유 | 게시 tabs. The row hides
 * with the tabs while an invite is written or the advanced settings are open.
 * A phone's sheet keeps its two-part switch alone, its help at the sheet's
 * head (SharePhoneHelp).
 */
export function TopBarShareHead({ phone, hidden, children }: {
  phone: boolean;
  /** Whether the tabs are put away. */
  hidden: boolean;
  /** The tabs. */
  children: ReactNode;
}) {
  if (phone) return <>{children}</>;
  return <div className={styles.head} style={hidden ? { display: "none" } : undefined} data-share-head="">{children}</div>;
}

/** "ⓘ 공유 기능 사용법", at the window's foot beside "고급": it opens Leafen's own guide at its chapter on sharing, in a new tab. */
export function ShareHelp() {
  const { t } = useTranslation("topBar");
  return (
    <a className={styles.help} href={SHARING_GUIDE} target="_blank" rel="noopener noreferrer" data-share-help="">
      <QuestionCircleIcon size="small" aria-hidden="true" className={styles.helpIcon} />
      <span className={styles.helpWords}>{t("shareHelp")}</span>
    </a>
  );
}

/** The same help at the foot of "게시", under a line. */
export function ShareHelpFoot() {
  return <div className={styles.foot}><ShareHelp /></div>;
}

/**
 * A phone's share sheet's help, a circled "?" at the start of its head
 * ("공유 설정"): it opens the same
 * help as the computer's "공유 기능 사용법" in a new tab, the sheet staying
 * open under it — Leafen's, its own guide's chapter on sharing. A screen
 * inside the sheet with its own "‹" ("고급") takes the head's start (PhoneSheet).
 */
export function SharePhoneHelp() {
  const { t } = useTranslation("topBar");
  return (
    <a className={styles.phoneHelp} href={SHARING_GUIDE} target="_blank" rel="noopener noreferrer" aria-label={t("shareHelp")} data-share-help="">
      <QuestionCircleIcon size="wide" aria-hidden="true" />
    </a>
  );
}
