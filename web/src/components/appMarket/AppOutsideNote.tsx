import { useTranslation } from "react-i18next";
import css from "./AppOutsideNote.module.css";

/**
 * What an app from outside Leafen's lists means — a package's file or a
 * GitHub release, of either kind — said where it is read and reviewed:
 * Leafen's lists haven't reviewed it, a list's revocation reaches it only
 * through its key or package, and it updates only when installed again.
 */
export function AppOutsideNote({ className, plugin = false }: { className?: string; plugin?: boolean }) {
  const { t } = useTranslation("serverConsole");
  return (
    <div className={className ? `${css.outside} ${className}` : css.outside} data-app-outside-note>
      <strong>{t("apps.market.outside.title")}</strong>
      <ul>
        <li>{t("apps.market.outside.notReviewed")}</li>
        <li>{t("apps.market.outside.revocation", { context: plugin ? "plugin" : undefined })}</li>
        <li>{t("apps.market.outside.updates")}</li>
      </ul>
    </div>
  );
}
