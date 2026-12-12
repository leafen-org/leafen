import type { RefObject } from "react";
import { blockItemText } from "./blockItemLabels";
import styles from "./editorStyles.generated.module.css";
import { PdfPages } from "./PdfPages";
import type { usePdfPreview } from "./usePdfPreview";

/**
 * What a PDF block's or a PDF embed's box shows: the pages drawn (PdfPages),
 * its line for one that will not draw, or why it is not read yet. A file read
 * but not drawable as a PDF keeps its box, tools and corners, its words at the
 * top left of the 320px box, in Leafen's own words.
 */
export function PdfViewer({ source, fileName, boxRef, height }: {
  source: ReturnType<typeof usePdfPreview>;
  fileName: string;
  boxRef: RefObject<HTMLDivElement | null>;
  /** A block's box height its corners set; an embed's box is its frame's height. */
  height?: number;
}) {
  const { previewURL, broken, setBroken, status, loading, externalURL } = source;
  const title = blockItemText("pdf.previewNamed", { fileName });
  // Uploaded or linked, a PDF shows as the local PDF it was checked to be, its
  // pages drawn by pdf.js.
  if (broken) {
    return <div ref={boxRef} className={styles.pdfPages} role="document" data-pdf-broken aria-label={title}
      style={height ? { height } : undefined}>
      <p className={styles.pdfBroken}>{blockItemText("pdf.previewFailed")}</p>
    </div>;
  }
  if (previewURL) return <PdfPages url={previewURL} title={title} boxRef={boxRef} height={height} onFailed={() => setBroken(true)} />;
  return <div className={styles.pdfUnavailable}>
    <span>{status ? blockItemText(status) : blockItemText("pdf.previewUnavailable")}</span>
    {externalURL && !loading ? <a href={externalURL} target="_blank" rel="noopener noreferrer"
      data-pdf-open-original>{blockItemText("pdf.openOriginal")}</a> : null}
  </div>;
}
