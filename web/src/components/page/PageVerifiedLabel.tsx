import { useState } from "react";
import { useTranslation } from "react-i18next";
import { VerificationExpiredIcon, VerifiedIcon } from "@/icons/leafen";
import type { Page } from "@/types";
import styles from "./PageVerification.module.css";
import { usePageVerificationStanding } from "./pageVerificationWrite";
import { useBarRoom, VERIFIED_WORDS_MIN_BAR_WIDTH } from "./TopBarEditedTime";

/**
 * A verified page's "인증됨" after its path to a visitor, who changes nothing
 * and isn't told who verified it: the app's badge (PageVerifiedBadge) with
 * no menu and no tip, "인증 만료됨" once the verification ran out.
 */
export function PageVerifiedLabel({ page }: { page?: Partial<Pick<Page, "verifiedAt" | "verificationExpiresAt">> }) {
  const { t } = useTranslation("pageHeader");
  const [wrap, setWrap] = useState<HTMLSpanElement | null>(null);
  const roomy = useBarRoom(wrap, VERIFIED_WORDS_MIN_BAR_WIDTH);
  const standing = usePageVerificationStanding(page ?? {});
  if (standing === "none") return null;
  const words = t(standing === "expired" ? "verify.expired" : "verify.verified");
  return (
    <span ref={setWrap} className={styles.badgeWrap} data-compact={roomy ? undefined : ""}>
      <span className={styles.badge} data-page-verified={standing} data-shown-only="" role="img" aria-label={words}>
        {standing === "expired" ? <VerificationExpiredIcon size="small" aria-hidden="true" />
          : <VerifiedIcon size="small" weight="fill" aria-hidden="true" />}
        <span>{words}</span>
      </span>
    </span>
  );
}
