import { useTranslation } from "react-i18next";
import { PersonCircleFillIcon } from "@/icons/leafen";
import styles from "./WorkspaceGuestList.module.css";

/**
 * Over 사람's guests, for whoever changes the security settings: who may
 * invite guests is set there, and its button opens them at that row's tab.
 */
export function GuestInviteSecurityNote({ onOpenSecurity }: { onOpenSecurity: () => void }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <div className={styles.securityNote} data-guests-security-note>
      <PersonCircleFillIcon size="small" aria-hidden="true" />
      <span>{t("guestsSecurityNote")}</span>
      <button type="button" onClick={onOpenSecurity} data-guests-security-open>{t("guestsSecurityOpen")}</button>
    </div>
  );
}
