import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ExpandDiagonalIcon, ZoomInIcon, ZoomOutIcon } from "@/icons/leafen";
import styles from "./AppFileOpener.module.css";

/** Where a PDF's zoom stands in its preview's frame (preview.js showPDF). */
export type DocumentPreviewZoomState = { fitting: boolean; canZoomIn: boolean; canZoomOut: boolean };
export type DocumentPreviewZoomStep = "in" | "out" | "reset";

/** The frame's word of where its zoom stands, or null for any other message. */
export function documentPreviewZoomState(message: { type: string; fitting?: unknown; canZoomIn?: unknown; canZoomOut?: unknown }):
  DocumentPreviewZoomState | null {
  return message.type === "leafen:document-preview:zoom"
    ? { fitting: message.fitting === true, canZoomIn: message.canZoomIn === true, canZoomOut: message.canZoomOut === true } : null;
}

/**
 * A PDF's zoom in its preview's head, before "다운로드하기": zoom out, reset and zoom in, 28px
 * each 2px apart, the magnifiers 20px and the reset's two arrows 16px; the
 * reset is off while the page fits, zoom out at 25% and zoom in at 200%,
 * each off one drawn at 40%. Its page has no bar under it.
 */
export function DocumentPreviewZoom({ zoom, step }: { zoom: DocumentPreviewZoomState | null; step: (which: DocumentPreviewZoomStep) => void }) {
  const { t } = useTranslation("blockItem");
  if (!zoom) return null;
  const tool = (which: DocumentPreviewZoomStep, label: string, enabled: boolean, icon: ReactNode) => (
    <button type="button" className={styles.zoomTool} aria-label={label} data-icon-tip={label} data-tip-side="bottom"
      disabled={!enabled} data-document-preview-zoom={which} onClick={() => step(which)}>{icon}</button>
  );
  return <span className={styles.zoomTools}>
    {tool("out", t("file.previewZoomOut"), zoom.canZoomOut, <ZoomOutIcon size="regular" aria-hidden="true" />)}
    {tool("reset", t("file.previewResetZoom"), !zoom.fitting, <ExpandDiagonalIcon size="small" aria-hidden="true" />)}
    {tool("in", t("file.previewZoomIn"), zoom.canZoomIn, <ZoomInIcon size="regular" aria-hidden="true" />)}
  </span>;
}
