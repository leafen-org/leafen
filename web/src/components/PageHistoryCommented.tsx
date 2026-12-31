import { useTranslation } from "react-i18next";
import { CommentSmallIcon } from "@/icons/leafen";
import changeMarks from "./PageHistoryChangeMarks.module.css";

/** At the end of a block a discussion was started on, why a version counts it among its changes: a speech bubble. */
export function PageHistoryCommented() {
  const { t } = useTranslation("updatesPanel");
  return (
    <span className={changeMarks.commented} role="img" aria-label={t("versions.commented")} title={t("versions.commented")} data-history-commented>
      <CommentSmallIcon lines aria-hidden="true" />
    </span>
  );
}
