// What the preview says in place of a file it doesn't draw: one it has no
// view for, one that failed or is out of reach — with the download and the
// editor where they are there — and one its owner has put in their trash, which
// the others it is shared with see nothing of.
import type { DriveFile } from "../api";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import "./noPreview.css";

/** Whether the file is in its owner's trash as someone else opens it; a shared drive's trash is its members' own. */
export const inOwnersTrash = (file: DriveFile | null): boolean => file?.trashed === true && file.ownedByMe === false && !file.driveId;

export function NoPreview({ file, message, unreachable = false, onDownload, onOpen }: {
  file: DriveFile | null; message?: string; unreachable?: boolean; onDownload?: () => void; onOpen?: () => void;
}) {
  if (inOwnersTrash(file)) {
    return (
      <div className="pv-card owners-trash">
        <p>{t("preview.ownersTrashTitle")}</p>
        <p>{t("preview.ownersTrashBody")}</p>
      </div>
    );
  }
  return (
    <div className="pv-card">
      <h2>{t(unreachable ? "preview.unreachableTitle" : message ? "preview.failedTitle" : "preview.noPreview")}</h2>
      {(unreachable || message) && <p>{unreachable ? t("preview.unreachableBody") : message}</p>}
      <div className="pv-card-actions">
        {onDownload && (
          <button className="pill-button primary" onClick={onDownload}>
            <Icon name="download" size={18} /> {t("preview.download")}
          </button>
        )}
        {onOpen && file && (
          <button className="pill-button" onClick={onOpen}>
            <KindIcon kind={shownKind(file)} size={18} /> {t("preview.open")}
          </button>
        )}
      </div>
    </div>
  );
}
