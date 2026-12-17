// The original's question before access that comes from a folder above is
// taken away on an item under it: the person's address, a way to read more,
// and the folder over the item, each losing that role.
import { type DriveFile } from "../api";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { LearnMore, useEscape } from "./parts";
import { isFolder } from "./sharing";

export type ParentTree = { folder: DriveFile; item: DriveFile; role: string; who: string };

export function ParentAsk({ tree, busy, onYes, onNo }: { tree: ParentTree; busy: boolean; onYes: () => void; onNo: () => void }) {
  useEscape(onNo);
  const keyboard = useDialogKeyboard();
  // The folder's mark 24 across and the item's 18, as the original's.
  const line = (file: DriveFile, size: number) => (
    <>
      <KindIcon kind={shownKind(file)} color={file.folderColorRgb} size={size} />
      <span className="parent-name">{file.name}</span>
      <span className="parent-role">
        <s>{tree.role}</s>
        <span className="parent-arrow" aria-hidden><Icon name="arrowRight" size={18} /></span>
        {t("share.removedRole")}
      </span>
    </>
  );
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()}>
      <div className="share-confirm parent-ask" {...keyboard} role="alertdialog" aria-label={t("share.removeParentTitle")}>
        <h2 className="dialog-title">{t("share.removeParentTitle")}</h2>
        <p>
          {t(isFolder(tree.item) ? "share.removeParentBodyFolder" : "share.removeParentBody", { who: tree.who })} <LearnMore />
        </p>
        <div className="parent-tree">
          <div className="parent-folder">{line(tree.folder, 24)}</div>
          <div className="parent-item">{line(tree.item, 18)}</div>
        </div>
        <div className="share-confirm-foot dialog-actions">
          <button className="text-button" onClick={onNo}>{t("share.cancel")}</button>
          <button className="share-pill filled" disabled={busy} onClick={onYes}>{t("share.removeParent")}</button>
        </div>
      </div>
    </div>
  );
}
