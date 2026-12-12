import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Switch } from "@/components/Switch";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import rotation from "./InternalConnectionRotation.module.css";

/**
 * "자동 교체" (Rotate automatically), a switch
 * row the new connection window and "새 토큰 만료일" show for a lifetime of 30
 * days or more: a week before the token expires a new one is made and its
 * owners told (internal/app/notion_internal_connection_auto_rotation.go). A
 * connection with a signing key gets its new tokens by token exchange, so the
 * switch stays off there, saying why.
 */
export function AutoRotateRow({ on, onChange, keysStop = false, labelClass = "", noteClass = "" }: {
  on: boolean; onChange(on: boolean): void; keysStop?: boolean; labelClass?: string; noteClass?: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const labelId = useId();
  return (
    <div className={`${rotation.switchRow} ${rotation.autoRotateRow}`} data-connection-auto-rotate={keysStop ? "keys" : on ? "on" : "off"}>
      <span className={dialogStyles.expiryText}>
        <span className={`${dialogStyles.fieldLabel} ${labelClass}`} id={labelId}>{t("developerTools.internal.autoRotate")}</span>
        <span className={`${dialogStyles.fieldNote} ${noteClass}`}>
          {t(keysStop ? "developerTools.internal.autoRotateKeys" : "developerTools.internal.autoRotateNote")}</span>
      </span>
      <Switch on={on && !keysStop} disabled={keysStop} aria-labelledby={labelId} onClick={() => onChange(!on)} />
    </div>
  );
}
