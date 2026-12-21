"use client";

import { shownFileName } from "../../../../shared-web/src/fileNames";
import { type MouseEvent, type ReactNode, useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppOpenedFile } from "@/components/apps/AppFileOpener";
import { useFileOpening } from "@/components/apps/fileOpenRule";
import { useProductPages } from "@/components/product/productPagesContext";
import { savesOnDevice, triggerBrowserLinkDownload } from "@/lib/browserFileDownload";
import { openPdfInNewTab, pageReadsPdfAt } from "@/lib/pdfPreview";
import { isActiveServerOrigin } from "@/lib/serverOrigin";
import type { FileAttachment } from "@/lib/types";
import { ImagePreviewDialog } from "../ImagePreviewDialog";
import { useCellReadOnly } from "./cellReadOnly";
import { isPdfAttachment, isPreviewableImageAttachment } from "./files";

/** The database page and the files property a file is one of, for the app that opens it to save it back there. */
export type AttachmentPlace = { pageId: string; propertyId: string; workspaceId: string };

export function AttachmentOpenLink({
  file,
  href,
  className,
  ariaLabel,
  place,
  children,
}: {
  file: FileAttachment;
  href: string;
  className: string;
  ariaLabel: string;
  place?: AttachmentPlace;
  children: ReactNode;
}) {
  const { t } = useTranslation("blockItem");
  const [previewOpen, setPreviewOpen] = useState(false);
  const [pdfViewerReady, setPdfViewerReady] = useState(false);
  const restorePreviewFocusRef = useRef(true);
  const image = isPreviewableImageAttachment(file);
  const pdf = isPdfAttachment(file);
  const closePreview = useCallback(() => setPreviewOpen(false), []);
  // A stored file opens by the one rule (fileOpenRule.ts), as a page's file
  // block does: its document app, which saves it back to this file of the
  // property, else Leafen's own preview of a Word, Excel, PowerPoint or PDF
  // file; a picture opens in the picture view as before, a linked file at
  // its address.
  const session = useProductPages()?.session;
  const readOnly = useCellReadOnly();
  const contentType = file.contentType || file.type || "";
  const fileId = file.source !== "external" && !image && file.fileId ? file.fileId : undefined;
  const appFile = place && fileId ? (): AppOpenedFile => ({
    workspaceId: place.workspaceId, pageId: place.pageId, blockId: "", propertyId: place.propertyId, fileId,
    name: file.name, contentType, size: file.size ?? 0, canEdit: !readOnly,
    version: file.sha256 ? `sha256:${file.sha256}` : `file:${fileId}`,
  }) : undefined;
  const opening = useFileOpening({ session, file: { name: file.name, contentType, fileId }, appFile,
    preview: session && href ? { resolve: async () => href, download: () => void triggerBrowserLinkDownload(href, file.name) } : null });

  if (!href) return <span className={className}>{children}</span>;

  function onClick(event: MouseEvent<HTMLAnchorElement>) {
    event.stopPropagation();
    if (image) {
      event.preventDefault();
      restorePreviewFocusRef.current = event.detail === 0;
      setPreviewOpen(true);
      return;
    }
    // ⌘, Ctrl or Shift with the press opens the file's address in a tab or window, as a link's does.
    if (opening && !event.metaKey && !event.ctrlKey && !event.shiftKey) {
      event.preventDefault();
      opening.open();
      return;
    }
    // This server's PDF is read and shown as the PDF it was checked to be; a
    // linked one on another site opens at its address, as its link does, the
    // page reading nothing from that site (pageReadsPdfAt).
    if (pdf && pageReadsPdfAt(href)) {
      event.preventDefault();
      setPdfViewerReady(false);
      void openPdfInNewTab(() => href, file.name, () => setPdfViewerReady(true));
      return;
    }
    // Any other file opens at its address in a new tab: the browser shows
    // what it can (a text file, product_file_download_capability.go) and
    // saves the rest. An app's window, which opens no tab, saves a file of
    // Leafen's own on the device (lib/browserFileDownload); another site's
    // link opens there.
    if (savesOnDevice() && (!/^https?:\/\//iu.test(href) || isActiveServerOrigin(new URL(href).origin))) {
      event.preventDefault();
      void triggerBrowserLinkDownload(href, file.name);
    }
  }

  return (
    <>
      <a
        className={className}
        href={href}
        target={image ? undefined : "_blank"}
        rel="noreferrer noopener"
        aria-label={ariaLabel}
        aria-haspopup={image || opening ? "dialog" : undefined}
        aria-expanded={image ? previewOpen : undefined}
        data-attachment-open
        data-attachment-kind={image ? "image" : pdf ? "pdf" : "file"}
        data-attachment-opens={opening?.way}
        data-pdf-viewer-ready={pdf && pdfViewerReady ? "true" : undefined}
        onClick={onClick}
        onAuxClick={(event) => event.stopPropagation()}
      >
        {children}
      </a>
      {previewOpen && (
        <ImagePreviewDialog
          src={href}
          alt={shownFileName(file.name)}
          label={t("image.preview")}
          closeLabel={t("image.closePreview")}
          openLabel={t("file.openNamed", { fileName: file.name })}
          openText={t("common.open")}
          downloadLabel={t("file.downloadNamed", { fileName: file.name })}
          downloadText={t("common.download")}
          toolbarLabel={t("image.previewControls")}
          zoomInLabel={t("image.zoomIn")}
          zoomOutLabel={t("image.zoomOut")}
          zoomLevelLabel={t("image.zoomLevel")}
          restoreFocusOnClose={restorePreviewFocusRef.current}
          fills
          onClose={closePreview}
        />
      )}
    </>
  );
}
