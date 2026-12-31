"use client";

import { isShownPictureCopy } from "@/lib/offlineFiles";
import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { shownFileName } from "../../../../shared-web/src/fileNames";
import { type MouseEvent, type ReactNode, useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppOpenedFile } from "@/components/apps/AppFileOpener";
import { useFileOpening } from "@/components/apps/fileOpenRule";
import { useProductPages } from "@/components/product/productPagesContext";
import { savesOnDevice, triggerBrowserLinkDownload } from "@/lib/browserFileDownload";
import { downloadLink } from "@/lib/linkDownload";
import { useOutsidePicture } from "@/lib/outsidePictures";
import { openPdfInNewTab, pageReadsPdfAt } from "@/lib/pdfPreview";
import { isActiveServerOrigin } from "@/lib/serverOrigin";
import type { FileAttachment } from "@/lib/types";
import { ImageLoadFailure } from "../editor/ImageLoadFailure";
import { ImagePreviewDialog } from "../ImagePreviewDialog";
import { useCellReadOnly } from "./cellReadOnly";
import { fileNameFromUrl, isImageAttachment, isPdfAttachment } from "./files";

/** The database page and the files property a file is one of, for the app that opens it to save it back there. */
export type AttachmentPlace = { pageId: string; propertyId: string; workspaceId: string };

export function AttachmentOpenLink({
  file,
  href,
  waits = false,
  className,
  ariaLabel,
  place,
  children,
}: {
  file: FileAttachment;
  href: string;
  /** It has no address because the server is away (useWorkspaceFile's `away`): it opens once connected. */
  waits?: boolean;
  className: string;
  ariaLabel: string;
  place?: AttachmentPlace;
  children: ReactNode;
}) {
  const { t } = useTranslation("blockItem");
  const [previewOpen, setPreviewOpen] = useState(false);
  const [pdfViewerReady, setPdfViewerReady] = useState(false);
  const restorePreviewFocusRef = useRef(true);
  const image = isImageAttachment(file);
  const pdf = isPdfAttachment(file);
  const closePreview = useCallback(() => setPreviewOpen(false), []);
  // A stored file opens by the one rule (fileOpenRule.ts), as a page's file
  // block does: its document app, which saves it back to this file of the
  // property, else Leafen's own preview of a Word, Excel, PowerPoint or PDF
  // file; a picture, uploaded or linked, a drawing too, opens in the picture
  // view, and any other linked file at its address.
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
    preview: session && href ? { resolve: async () => href, download: () => void downloadLink(href, file.name, pdf ? "pdf" : undefined) } : null });

  // A linked picture is shown large as it is small, where the server shows
  // it, its site asked nothing by the reader's browser; one the server
  // couldn't read says so there, with its original to open.
  const outside = useOutsidePicture(image && !file.fileId ? href : "");
  const shownAt = outside ? outside.url : href;
  // One named by its address is saved under that address's last part.
  const savedName = /^https?:\/\//iu.test(file.name) ? fileNameFromUrl(file.name) : shownFileName(file.name);

  if (!href) return <span className={className} title={waits ? t("opensWhenConnected") : undefined}>{children}</span>;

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
          src={shownAt}
          credit={href}
          failure={outside?.away ? <ShowsWhenConnected boxed /> : outside?.failedStatus ? <ImageLoadFailure url={href} /> : undefined}
          downloads={Boolean(shownAt) && !isShownPictureCopy(shownAt)}
          onDownload={() => void downloadLink(shownAt, savedName)}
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
