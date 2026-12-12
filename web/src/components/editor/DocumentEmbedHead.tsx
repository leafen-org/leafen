import type { HTMLAttributes, ReactNode } from "react";
import type { GraphBlock } from "@/contentGraph";
import { CommentAddIcon, DotsHorizontal, ExpandDiagonalIcon, PresentIcon } from "@/icons/leafen";
import type { EmbedDocumentKind } from "@/lib/documentKinds";
import { blockItemText } from "./blockItemLabels";
import styles from "./editorStyles.generated.module.css";
import headStyles from "./DocumentEmbedHead.module.css";
import { openBlockToolMenu, requestEditorBlockCommand } from "./editorCommands";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/**
 * A document's head (a CSV, an Excel, a Word, a PowerPoint or an HTML file
 * alike): its name — a plain-table sheet's tabs after it, an HTML file's "user
 * HTML" mark —, and at its end, while the pointer is on the block, "댓글 추가"
 * (a sheet's), "전체화면으로 열기" (a sheet's, a Word or an HTML file's) or
 * "프레젠테이션 모드" (a PowerPoint file's), then "더 보기" always; no tools
 * over the document.
 */
export function DocumentEmbedHead({ adapter, block, name, kind, tabs, mark, more, onPresent }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; name: string; kind: EmbedDocumentKind | "html";
  tabs?: ReactNode; mark?: ReactNode;
  /** "더 보기"'s own name and attributes, as an HTML file's. */
  more?: HTMLAttributes<HTMLButtonElement> & Record<`data-${string}`, string>;
  onPresent?: () => void;
}) {
  const sheet = kind === "csv" || kind === "xlsx" || kind === "sheet";
  return <div className={styles.documentEmbedHead} data-document-embed-head>
    <span className={headStyles.name}>{name}</span>
    {mark}
    {tabs}
    {!adapter.readOnly ? <span className={headStyles.tools} data-document-embed-tools>
      {sheet && adapter.session ? <button type="button" className={headStyles.hoverTool} aria-label={blockItemText("embed.documentTools.comment")}
        data-document-tool="comment" onClick={(event) => requestEditorBlockCommand(block.id, "comment", undefined, event.currentTarget)}>
        <CommentAddIcon size="small" aria-hidden="true" /></button> : null}
      {kind === "pptx" ? <button type="button" className={headStyles.hoverTool} aria-label={blockItemText("embed.documentTools.present")}
        data-document-tool="present" onClick={onPresent}>
        <PresentIcon size="small" aria-hidden="true" /></button>
        : <button type="button" className={headStyles.hoverTool} aria-label={blockItemText("embed.documentTools.fullScreen")}
          data-document-tool="full-screen" onClick={(event) => requestEditorBlockCommand(block.id, "imageFullScreen", undefined, event.currentTarget)}>
          <ExpandDiagonalIcon size="small" aria-hidden="true" /></button>}
      <button type="button" aria-label={blockItemText("embed.documentTools.more")} data-document-tool="menu" {...more}
        onClick={(event) => openBlockToolMenu(block.id, event)}>
        <DotsHorizontal size="small" aria-hidden="true" /></button>
    </span> : null}
  </div>;
}
