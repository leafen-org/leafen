import { shownFileName } from "../../../../shared-web/src/fileNames";
import { fileKindIcon, fileRowKindOf } from "./fileKindIcon";
import { fileOpening, type FileDocumentApp } from "@/components/apps/fileOpenRule";
import type { GraphBlock } from "../../contentGraph";
import type { Session } from "../../types";
import { formatFileSize } from "../database/files";
import { blockItemText } from "./blockItemLabels";
import { useBlockFileActions } from "./useBlockFileActions";
import { FileRow } from "./FileRow";
import styles from "./editorStyles.generated.module.css";

type ManagedFileBlockProps = {
  block: GraphBlock; session: Session | null; readOnly?: boolean; onReplace?: () => void;
  /**
   * The document app for the file's format: pressing the row opens the file in
   * it, as a row opens its preview (fileOpenRule.ts).
   */
  documentApp?: FileDocumentApp;
  /** What a press opens instead of the rule's, as a phone's sheet embed opening its sheet (phoneEmbedForm). */
  onPreview?: () => void;
  /** The page and workspace the block is on, for Leafen's preview to add the file to another page. */
  pageId?: string;
  workspaceId?: string;
};

/**
 * Whether a file's own actions on its row or player (open, download, replace)
 * are left to its block's menu: an editor's, and a signed-in reader's, whose
 * handle on a computer opens a menu with the download and the original — a
 * reader has no buttons on a file's row or over an audio player, whether
 * they may comment or only read — and whose press on the row on a touch
 * screen opens the file, a locked page's file showing as its name alone (no
 * buttons, a long press opening nothing). A published page's
 * visitor, who has no menu, keeps them on the row.
 */
export function fileActionsInMenu(readOnly: boolean | undefined, session: unknown) {
  return !readOnly || Boolean(session);
}

export function ManagedFileBlock({ block, session, readOnly = false, onReplace, documentApp, onPreview, pageId, workspaceId }: ManagedFileBlockProps) {
  const fileName = shownFileName(String(block.content.name ?? "")) || blockItemText("file.label");
  const size = Number(block.content.size);
  // A file an import brought shows no size, as a ZIP import's file does.
  const fileSize = block.content.sizeHidden === true ? ""
    : formatFileSize(Number.isFinite(size) && size >= 0 ? size : undefined) || blockItemText("file.label");
  const actions = useBlockFileActions(block, session);
  const rowKind = fileRowKindOf(fileName, String(block.content.contentType ?? ""));
  // A file of no kind is a page with an arrow up (an uploaded zip).
  const KindIcon = fileKindIcon(rowKind);
  // Pressed, the row opens the file by the one rule (fileOpenRule.ts): its
  // document app, else Leafen's own preview of a Word, Excel, PowerPoint or
  // PDF file, and of the kin its engines read (an .xls or .ods file opens
  // its preview of the sheet), signed in; else a tab or a download
  // as before (a CSV file too).
  const opening = fileOpening(documentApp,
    { name: fileName, contentType: String(block.content.contentType ?? ""), fileId: String(block.content.fileId ?? "") || undefined },
    session ? { resolve: actions.resolve, download: actions.download, pageId, blockId: block.id, workspaceId } : null);
  const open = onPreview ?? (opening ? opening.open : actions.open);
  return <figure className={styles.fileBlock} contentEditable={false} data-read-only={readOnly ? "true" : undefined}>
    <div className={styles.fileCard}>
      <FileRow kind={rowKind} Icon={KindIcon} name={fileName} open={open} disabled={!actions.available}
        label={opening?.way === "app" ? blockItemText("file.openNamedInApp", { fileName, app: opening.appName })
          : opening || onPreview ? blockItemText("file.previewNamed", { fileName })
          : blockItemText(actions.downloadsOnOpen ? "file.downloadNamed" : "file.openNamed", { fileName })}
        meta={<span className={styles.fileMeta}>{actions.error ? blockItemText(actions.blocked ? "file.downloadBlocked" : "file.loadFailed") : fileSize}</span>} />
      <span className={styles.fileActions}>
        {onReplace && !readOnly ? <button type="button" aria-label={blockItemText("file.replaceNamed", { fileName })}
          data-editor-file-action onClick={onReplace}>{blockItemText("common.replace")}</button> : null}
        {actions.available ? <a href="#" download aria-label={blockItemText("file.downloadNamed", { fileName })}
          data-editor-file-action={fileActionsInMenu(readOnly, session) ? "true" : undefined}
          onClick={event => { event.preventDefault(); actions.download(); }}>{blockItemText("common.download")}</a>
          : <span data-public-file-unavailable>{blockItemText("file.downloadUnavailable")}</span>}
      </span>
    </div>
  </figure>;
}
