import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { activeDateLocale } from "@/lib/i18n";
import { type AgentKeyLifetime, keyLifetimeOffered, keyLifetimesWithin } from "@/lib/heldKeyDays";
import { personalAccessTokenExpiry } from "@/lib/personalAccessTokens";
import styles from "./DeveloperSettings.module.css";

/** Each lifetime's word, as Notion's menu names them; an agent's key's "no expiry" last. */
export const KEY_LIFETIME_KEYS: Record<AgentKeyLifetime, string> = {
  "7d": "personalAccessTokenLifetime7d",
  "30d": "personalAccessTokenLifetime30d",
  "90d": "personalAccessTokenLifetime90d",
  "180d": "personalAccessTokenLifetime180d",
  "1y": "personalAccessTokenLifetime1y",
  never: "keyNoExpiry",
};

/**
 * The day a key made now with this lifetime ends, as the person reads dates:
 * sooner where an organization holds keys to `heldDays`, as the server ends
 * it; "" for a key of no end.
 */
export function keyLifetimeEnd(lifetime: AgentKeyLifetime, heldDays = 0) {
  if (lifetime === "never") return "";
  const ends = personalAccessTokenExpiry(lifetime);
  if (heldDays > 0) {
    const held = new Date();
    held.setDate(held.getDate() + heldDays);
    if (held < ends) ends.setTime(held.getTime());
  }
  return new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(ends);
}

/**
 * The expiry row of Notion's "새 개인 액세스 토큰" (seen 2026-10-02 and
 * 2026-11-13): "만료일" over the day the key ends, and the small "1년 ⌄" at
 * the row's end. Agent keys take the same lifetimes, so their windows share
 * it, with "no expiry" after a year (`endless`): a key that works until its
 * person disconnects it, as Notion's internal integration tokens don't
 * expire; a personal access token keeps Notion's five. Where an organization holds keys to fewer days,
 * only the lifetimes within them are offered, never no expiry
 * (lib/heldKeyDays).
 */
export function KeyLifetimeRow<Lifetime extends AgentKeyLifetime>({ value, onChange, heldDays = 0, endless = false }: {
  value: Lifetime;
  onChange(lifetime: Lifetime): void;
  heldDays?: number;
  endless?: boolean;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  // One chosen beyond the organization's days reads as the longest within them, as it is made.
  const shown = keyLifetimeOffered(value, heldDays, endless);
  const ends = keyLifetimeEnd(shown, heldDays);
  return (
    <div className={styles.expiryRow} data-key-lifetime={shown}>
      <span className={styles.expiryText}>
        <span className={styles.fieldLabel}>{t("personalAccessTokenExpiryLabel")}</span>
        <span className={styles.fieldNote}>{ends ? t("personalAccessTokenExpiryNote", { date: ends }) : t("keyNoExpiryNote")}</span>
      </span>
      <AppSelect look="value" plain="ticked" className={styles.expiryChoice} menuWidth={180} menuGap={8} menuAlign="end"
        aria-label={t("personalAccessTokenExpiryLabel")} value={shown}
        onChange={(event) => onChange(event.target.value as Lifetime)}>
        {keyLifetimesWithin(heldDays, endless).map((lifetime) => (
          <option key={lifetime} value={lifetime}>{t(KEY_LIFETIME_KEYS[lifetime])}</option>
        ))}
      </AppSelect>
    </div>
  );
}
