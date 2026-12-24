// The question before an item's access that comes from a folder above it is
// lowered or taken away: the folder gives less too. It names whose access it
// is, a way to read more, and the folder — the highest up of those that change —
// over the item, each going from the role it gives to the one chosen, or to
// none; a mark between them stands for the folders on the way. A link's access
// is asked about the same way, the link going to restricted, or to a role.
import type { DriveFile } from "../api";
import { shownKind } from "../format";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { LearnMore, useEscape } from "./parts";
import { isFolder } from "./sharing";

/** `was`: what the folder and the item give now, by name; `to`: what both give then, null for nothing. `who`: whose access, by their address; none for the `link`'s. */
export type ParentTree = { folder: DriveFile; item: DriveFile; was: [string, string]; to: string | null; who?: string; link?: boolean };

export function ParentAsk({ tree, busy, onYes, onNo }: { tree: ParentTree; busy: boolean; onYes: () => void; onNo: () => void }) {
  useEscape(onNo);
  const keyboard = useDialogKeyboard();
  const about = `share.${tree.to === null ? "remove" : "lower"}${tree.link ? "Link" : "Parent"}`;
  const title = t(`${about}Title` as MessageKey);
  // The folder's mark 24 across and the item's 18.
  const line = (file: DriveFile, was: string, size: number) => (
    <>
      <KindIcon kind={shownKind(file)} color={file.folderColorRgb} size={size} />
      <span className="parent-name">{file.name}</span>
      <span className="parent-role">
        <s>{was}</s>
        <span className="parent-arrow" aria-hidden><Icon name="arrowRight" size={18} /></span>
        {tree.to ?? t(tree.link ? "share.restricted" : "share.removedRole")}
      </span>
    </>
  );
  return (
    <div className="scrim over" onMouseDown={(event) => event.target === event.currentTarget && onNo()}>
      <div className="share-confirm parent-ask" {...keyboard} role="alertdialog" aria-label={title}>
        <h2 className="dialog-title">{title}</h2>
        <p>
          {t(`${about}Body${isFolder(tree.item) ? "Folder" : ""}` as MessageKey, { who: tree.who ?? "" })} <LearnMore />
        </p>
        <div className="parent-tree">
          <div className="parent-folder">{line(tree.folder, tree.was[0], 24)}</div>
          <div className={`parent-item${tree.item.parents?.[0] === tree.folder.id ? "" : " far"}`}>{line(tree.item, tree.was[1], 18)}</div>
        </div>
        <div className="share-confirm-foot dialog-actions">
          <button className="text-button" onClick={onNo}>{t("share.cancel")}</button>
          <button className="share-pill filled" disabled={busy} onClick={onYes}>{t(tree.to === null ? "share.removeParent" : "share.lowerParent")}</button>
        </div>
      </div>
    </div>
  );
}
