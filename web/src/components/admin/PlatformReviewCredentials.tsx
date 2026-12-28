import { useTranslation } from "react-i18next";
import reviewStyles from "./AppPackageReviewDialog.module.css";

/**
 * The review's box of people's own accounts, for an app that asks each person
 * for one anew: ticked as it opens, they may give theirs from the install on,
 * with nothing to turn on after it.
 */
export function PlatformReviewCredentials({ checked, disabled, onChange }: { checked: boolean; disabled: boolean; onChange: (on: boolean) => void }) {
  const { t } = useTranslation("serverConsole");
  return (
    <label className={reviewStyles.guestLinks} data-platform-app-review-credentials>
      <input type="checkbox" checked={checked} disabled={disabled} onChange={(event) => onChange(event.target.checked)} />
      <span>
        <strong>{t("apps.credentials.enabled")}</strong>
        <span>{t("apps.platform.reviewCredentialsNote")}</span>
      </span>
    </label>
  );
}
