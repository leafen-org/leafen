import type { GraphBlock } from "@/contentGraph";
import { documentKindOf } from "@/lib/documentKinds";
import { touchScreen } from "@/lib/screenKind";
import { blockItemText } from "./blockItemLabels";
import { requestEditorBlockCommand } from "./editorCommands";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { fileKindIcon, fileRowKindOf } from "./fileKindIcon";
import { FileRow } from "./FileRow";
import { fileActionsInMenu } from "./ManagedFileBlock";
import { openPdfPreview } from "./useBlockFileMenu";
import { useBlockFileActions } from "./useBlockFileActions";
import styles from "./editorStyles.generated.module.css";

/**
 * A file added by its link: its row opens it as an uploaded file's does
 * (FileRow) — a linked PDF in the preview, read through the
 * server from the address the block shows (openPdfPreview), and any other
 * file, or a PDF for a visitor signed out or on a touch screen, at its address
 * in a new tab (a phone's app hands a linked PDF to the browser, which keeps
 * it). An address kept that opens nothing (`url` empty: a
 * "mailto:…" the block API keeps, words its file window keeps as typed —
 * linkedFileAddress) is its mark and name alone. Its mark by its
 * kind, as an uploaded one's — a file of no kind a page with an arrow up, as
 * a linked text file's; its own actions are its
 * menu's, a reader's too where its menu holds them (fileActionsInMenu).
 */
export function LinkedFileBlock({ adapter, block, url, name }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; url: string; name: string;
}) {
  const actions = useBlockFileActions(block, adapter.session);
  const kind = fileRowKindOf(name, "");
  const pdf = kind === "pdf" || (url ? documentKindOf(linkPathName(url), "") === "pdf" : false);
  const preview = Boolean(url && pdf && adapter.session && !touchScreen());
  const open = !url ? undefined : preview ? () => openPdfPreview(adapter, block, actions) : actions.open;
  const inMenu = fileActionsInMenu(adapter.readOnly, adapter.session) ? "true" : undefined;
  return <figure className={styles.fileBlock} contentEditable={false} data-file-source="external">
    <div className={styles.fileCard}>
      <FileRow kind={kind} Icon={fileKindIcon(kind)} name={name} open={open}
        label={blockItemText(preview ? "file.previewNamed" : "file.openNamed", { fileName: name })} />
      <span className={styles.fileActions}>
        {!adapter.readOnly ? <button type="button" aria-label={blockItemText("file.replaceNamed", { fileName: name })} data-editor-file-action
          onClick={event => requestEditorBlockCommand(block.id, "mediaReplace", undefined, event.currentTarget)}>{blockItemText("common.replace")}</button> : null}
        {url ? <><a href={url} target="_blank" rel="noreferrer" aria-label={blockItemText("file.openNamed", { fileName: name })}
          data-editor-file-action={inMenu}>{blockItemText("common.open")}</a>
        <button type="button" aria-label={blockItemText("file.downloadNamed", { fileName: name })}
          data-editor-file-action={inMenu} onClick={actions.download}>{blockItemText("common.download")}</button></> : null}
      </span>
    </div>
  </figure>;
}

/** The last part of a link's path, its file's name there ("paper.pdf" for …/paper.pdf?x=1). */
function linkPathName(url: string) {
  try {
    return decodeURIComponent(new URL(url).pathname.split("/").filter(Boolean).at(-1) ?? "");
  } catch {
    return "";
  }
}
