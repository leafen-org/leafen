import { useRef } from "react";
import type { GraphBlock } from "@/contentGraph";
import { blockItemText } from "./blockItemLabels";
import { EmbedFrame } from "./EmbedFrame";
import { EmbedBlock } from "./LinkEmbedBlock";
import { PdfViewer } from "./PdfViewer";
import { useBlockFileActions } from "./useBlockFileActions";
import { pdfFileName, usePdfPreview } from "./usePdfPreview";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";

/**
 * An embed of a PDF shows its pages in the embed's frame and no browser
 * viewer, whether added to a page from a file's preview, uploaded through
 * the API or linked; on a phone, where a PDF block is its file's row, an
 * embed draws its pages too. Leafen draws both with pdf.js as its PDF block
 * does, a link's read through the server, and sends its address to no
 * outside viewer. A link whose address answers no PDF is framed as any
 * page's. A signed-in reader of an uploaded one has its tools — a comment
 * for whoever may comment, the original and the menu; a linked one's
 * reader, and a published page's visitor, open it in a tab.
 */
export function PdfEmbed({ adapter, block, nested }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested: boolean }) {
  const source = usePdfPreview(adapter, block);
  const fileActions = useBlockFileActions(block, adapter.session);
  const pagesRef = useRef<HTMLDivElement>(null);
  if (source.notPdf) return <EmbedBlock adapter={adapter} block={block} nested={nested} />;
  return (
    <EmbedFrame adapter={adapter} block={block} nested={nested} mode={source.managed ? "embed" : "web"}
      alignWhenNarrowed={source.managed} captionUnder frameClassName={styles.pdfEmbedFrame} readerTools={source.managed}
      marks={{ "data-managed-embed": source.managed ? "pdf" : undefined, "data-embed-pdf": "" }}>
      <PdfViewer source={source} fileName={pdfFileName(block, source.externalURL)} boxRef={pagesRef} />
      {source.previewURL && adapter.readOnly && !(source.managed && adapter.session) ? <div className={styles.pdfActions} data-reader-file-actions><button type="button"
        onClick={fileActions.open}>{blockItemText("common.openNewTab")}</button></div> : null}
      {fileActions.error ? <span className={styles.pdfStatus} role="alert" data-error>
        {blockItemText(fileActions.blocked ? "file.downloadBlocked" : "file.loadFailed")}</span> : null}
    </EmbedFrame>
  );
}
