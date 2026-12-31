import { VerificationExpiredIcon, VerifiedIcon } from "@/icons/leafen";
import { useTranslation } from "react-i18next";
import { useRedrawAt } from "@/lib/useRedrawAt";
import { verificationPropertySummary, verificationPropertyValue } from "./structuredPropertyValues";
import styles from "./databaseSheet";

/** What a verification's value says of itself: until when, how long ago it ran out, or that it is verified. */
export function useVerificationWords(value: unknown) {
  const { t } = useTranslation(["tableView", "topBar"]);
  const current = verificationPropertyValue(value);
  useRedrawAt(current?.state === "verified" ? current.date?.end : null);
  return verificationPropertySummary(value, {
    verified: t("tableView:verified"),
    expired: t("topBar:expired"),
    verifiedUntil: (date) => t("tableView:verifiedUntil", { date }),
    expiredAgo: (ago) => t("tableView:verificationExpiredAgo", { ago }),
  });
}

/** The mark before a verification's words: the blue seal of a page verified, a dashed one once that ran out. */
export function VerificationValueMark({ value }: { value: unknown }) {
  const state = verificationPropertyValue(value)?.state;
  return state === "verified" ? <VerifiedIcon size="small" weight="fill" className={styles.verifiedBadge} aria-hidden="true" />
    : state === "expired" ? <VerificationExpiredIcon size="small" className={`${styles.verifiedBadge} ${styles.verificationExpired}`} aria-hidden="true" />
    : null;
}

/** A verification's value only shown: its words, after its mark where its own cell would draw one (`marked`). */
export function VerificationValue({ value, marked }: { value: unknown; marked: boolean }) {
  const words = useVerificationWords(value);
  return words ? (
    <span className={styles.cardField} data-structured-property="verification">{marked ? <VerificationValueMark value={value} /> : null}{words}</span>
  ) : null;
}
