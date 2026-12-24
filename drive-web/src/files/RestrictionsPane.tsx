// The security limits alone in a pane of their own: what the editors and a preview open at their right from the File menu.
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { LimitsBox, useLimits } from "./DetailParts";

/** The limits on the file for the person, and nothing else. */
export function RestrictionsPane({ file, onClose }: { file: DriveFile; onClose: () => void }) {
  const limits = useLimits(file.id, String(file.version ?? ""));
  return (
    <aside className="details" aria-label={t("drives.restrictions")}>
      <div className="details-head">
        <span className="details-name"><span className="details-title">{t("drives.restrictions")}</span></span>
        <button className="icon-button small" aria-label={t("details.close")} onClick={onClose}>
          <Icon name="close" size={18} />
        </button>
      </div>
      <div className="limits-alone"><LimitsBox limits={limits} /></div>
    </aside>
  );
}
