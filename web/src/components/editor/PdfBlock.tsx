import { type ReactNode, useRef, useState } from "react";
import { BlockEmptyRow } from "./BlockEmptyPopover";
import type { GraphBlock } from "../../contentGraph";
import { blockItemText } from "./blockItemLabels";
import { PdfRowIcon } from "@/icons/leafen";
import { MediaUploadForm, emptyText, missingFileRow } from "./MediaUploadForm";
import { emptyRowMark } from "./emptyRowMarks";
import { giveMediaLink } from "./mediaLinkBlock";
import { PdfViewer } from "./PdfViewer";
import { pdfFileName, usePdfPreview } from "./usePdfPreview";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import emptyStyles from "./BlockEmptyPopover.module.css";
import { ImageBlockTools } from "./ImageBlockTools";
import { fileBlockAlignment, uploadedFrameBox } from "./blockFileMenuModel";
import { useBlockFileActions } from "./useBlockFileActions";
import { type BlockBoxSize, BlockCornerHandles, frameShareStyle, PictureHandlePlace } from "./BlockCornerHandles";
import { keptWidthPatch, useKeptFrameShare } from "./frameKeptWidth";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { formatFileSize } from "../database/files";
import { openPdfPreview } from "./useBlockFileMenu";
import { FileRow } from "./FileRow";
import { useCaptionUnder } from "./mediaCaptionPlace";

export function PdfBlock({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  // A phone draws the PDF as its file's row (PhonePdfRow), reading nothing until pressed.
  const { phone } = useSidebarLayout(true);
  const source = usePdfPreview(adapter, block, phone);
  const { managed, externalURL, unopened, previewURL, status, loading, broken } = source;
  const fileName = pdfFileName(block, externalURL);
  const fileActions = useBlockFileActions(block, adapter.session);
  const figureRef = useRef<HTMLElement>(null), boxRef = useRef<HTMLDivElement>(null), frameRef = useRef<HTMLDivElement>(null);
  const [dragged, setDragged] = useState<BlockBoxSize | null>(null);
  // Dragged past the column it stays so (944 wide in a 704 column), its px kept (useKeptFrameShare).
  const storedWidth = useKeptFrameShare(figureRef, block.content, "pdf");
  const storedHeight = typeof block.content.height === "number" && block.content.height > 0 ? block.content.height : undefined;
  const width = dragged?.width ?? storedWidth, height = dragged?.height ?? storedHeight;
  const align = fileBlockAlignment(block.content.align, nested);
  // Its caption sits under its frame at the frame's width, following the frame made narrower
  // (a 368 frame in the middle of its column, the caption at its left and 368 wide).
  useCaptionUnder(frameRef, `${previewURL}\n${width ?? ""}\n${align}`);

  const statusText = status ? blockItemText(status) : "";

  // An empty PDF on a phone is a file's empty row, its words and mark, as its filled one is a file's row
  // (PhonePdfRow), and that row keeps the PDF block's own 8px round it, 16px in from the column and the
  // block's top where the other empty rows stand 8px in. A desktop's stands as the others.
  const emptyIcon = emptyRowMark(phone ? "file" : "pdf");
  // A PDF an import couldn't bring in names it, to add it again there.
  const emptyRow = missingFileRow(block) ?? emptyText(phone ? "file" : "pdf").row;
  const inset = (empty: ReactNode) => phone ? <div className={emptyStyles.phonePdfInset}>{empty}</div> : empty;
  // A reader's empty PDF keeps its row, not the box of a PDF that didn't draw.
  if (!externalURL && !managed && !unopened && adapter.readOnly) {
    return inset(<BlockEmptyRow name="pdf" icon={emptyIcon} label={emptyRow} />);
  }
  if (!externalURL && !managed && !unopened && !adapter.readOnly) {
    return inset(<MediaUploadForm adapter={adapter} block={block} kind="pdf" accept="" icon={emptyIcon} row={emptyRow}
      onLink={(value) => giveMediaLink(adapter, block, value, { caption: [] })} />);
  }

  if (phone) return <PhonePdfRow adapter={adapter} block={block} fileName={fileName} managed={managed} externalURL={externalURL}
    fileActions={fileActions} />;

  return <figure ref={figureRef} className={styles.pdfBlock} contentEditable={false} data-file-source={managed ? "managed" : "external"}
    data-align={align} data-upload-box={uploadedFrameBox(block, managed, width, align)} data-sized={width ? "true" : undefined} data-resizing={dragged ? "true" : undefined}
    style={frameShareStyle(width, "pdf")}
    aria-busy={loading || undefined}>
    <div ref={frameRef} className={styles.pdfFrame}>
      <PictureHandlePlace align={align} />
      <PdfViewer source={source} fileName={fileName} boxRef={boxRef} height={height} />
      {(previewURL || broken) && !adapter.readOnly ? <>
        <ImageBlockTools adapter={adapter} block={block} mode="pdf" align={align} />
        <BlockCornerHandles kind="pdf" figureRef={figureRef} boxRef={boxRef} onSize={setDragged} onEnd={(size) => {
          setDragged(null);
          const patch = keptWidthPatch(size, block.content);
          if (size && (patch || size.height !== storedHeight)) adapter.updateBlock(block, { ...patch, height: size.height });
        }} />
      </> : null}
      {/* A signed-in reader has the tools that change nothing, as a guest's PDF (ImageBlockTools); a
          published page's visitor, who has no menu or full screen, opens it in a tab or saves it by its name. */}
      {previewURL && adapter.readOnly && adapter.session ? <ImageBlockTools adapter={adapter} block={block} mode="pdf" align={align} /> : null}
      {previewURL && adapter.readOnly && !adapter.session ? <div className={styles.pdfActions} data-reader-file-actions><button type="button"
        onClick={fileActions.open}>{blockItemText("common.openNewTab")}</button>{managed ? <>{" "}<button type="button"
        aria-label={blockItemText("image.tools.download")} data-reader-file-download
        onClick={fileActions.download}>{blockItemText("common.download")}</button></> : null}</div> : null}
    </div>

    {statusText && previewURL ? <span className={styles.pdfStatus} role="status" aria-live="polite">{statusText}</span> : null}
    {fileActions.error ? <span className={styles.pdfStatus} role="alert" data-error>{blockItemText(fileActions.blocked ? "file.downloadBlocked" : "file.loadFailed")}</span> : null}
  </figure>;
}

/**
 * A PDF on a phone: its file's row, the PDF mark, the name and an upload's
 * size, 8px in from each side of its block as its viewer's box would be, the
 * row 28px in a 40px box in a 56px block. Its row pressed (FileRow), it
 * opens Leafen's preview of the PDF whole — an upload's with "다운로드하기"
 * and "페이지에 추가", a link's with close alone; its menu is the long
 * press's (useBlockLongPress).
 */
function PhonePdfRow({ adapter, block, fileName, managed, externalURL, fileActions }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; fileName: string; managed: boolean; externalURL: string;
  fileActions: ReturnType<typeof useBlockFileActions>;
}) {
  const size = Number(block.content.size);
  const fileSize = managed && block.content.sizeHidden !== true && Number.isFinite(size) && size >= 0 ? formatFileSize(size) : "";
  const open = () => {
    if (adapter.session) openPdfPreview(adapter, block, fileActions);
    else if (managed) fileActions.open();
    else if (externalURL) window.open(externalURL, "_blank", "noopener,noreferrer");
  };
  return <figure className={styles.pdfBlock} contentEditable={false} data-file-source={managed ? "managed" : "external"} data-pdf-row>
    <div className={styles.pdfRow}>
      <div className={styles.fileCard}>
        <FileRow kind="pdf" Icon={PdfRowIcon} name={fileName} open={open} disabled={managed && !fileActions.available}
          label={blockItemText("pdf.previewNamed", { fileName })} meta={fileSize ? <span className={styles.fileMeta}>{fileSize}</span> : null} />
      </div>
    </div>
    {fileActions.error ? <span className={styles.pdfStatus} role="alert" data-error>{blockItemText(fileActions.blocked ? "file.downloadBlocked" : "file.loadFailed")}</span> : null}
  </figure>;
}
