import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useEffect, useState } from "react";
import { api } from "../../api";
import { isManagedFileBlock, type GraphBlock } from "../../contentGraph";
import { createFileDownloadCapabilityResolver } from "../../lib/fileDownloadCapability";
import { createPdfPreviewObjectURL, createPdfPreviewObjectURLFromResponse } from "../../lib/pdfPreview";
import { createUrlMetadataApi, readPublishedLinkedPdf } from "../../urlMetadataApi";
import { urlMetadataErrorCodes } from "../../urlMetadataWire.generated";
import { LeafenApiError } from "../../apiTransport";
import { usePublicFileUrl } from "../../lib/publicFileUrls";
import { safeMediaUrl } from "./mediaBlockUrl";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

// Status messages are kept as catalog keys and translated when shown.
export type PdfStatus =
  | ""
  | "pdf.loading"
  | "pdf.notFound"
  | "pdf.publicUnavailable"
  | "pdf.previewFailed"
  | "pdf.linkPreviewFailed";

/** A PDF's name: its kept one, else a link's address's last part, as a linked file's row (MediaBlockContent). */
export function pdfFileName(block: GraphBlock, externalURL: string) {
  return shownFileName(String(block.content.name || (externalURL && new URL(externalURL).pathname.split("/").filter(Boolean).at(-1)) || "")) || "PDF";
}

/**
 * The local PDF a PDF block, or an embed of a PDF, draws: an upload read by
 * its download address, a link read through the server and shown as the PDF
 * it was checked to be — on a published page by the block, so its visitor
 * names no address. `idle` reads nothing (a phone's PDF row).
 */
export function usePdfPreview(adapter: NativeEditorGraphAdapter, block: GraphBlock, idle = false) {
  const managed = isManagedFileBlock(block);
  const fileId = String(block.content.fileId ?? "");
  // A link opens as a media block's (safeMediaUrl); one kept that opens nothing,
  // as the block API keeps "mailto:…", can't be shown, as a link that fails to
  // draw.
  const externalURL = managed ? "" : safeMediaUrl(block.content.url);
  const unopened = !managed && !externalURL && typeof block.content.url === "string" && block.content.url.trim() !== "";
  const [previewURL, setPreviewURL] = useState("");
  const [status, setStatus] = useState<PdfStatus>(managed ? "pdf.loading" : "");
  const [loading, setLoading] = useState(managed);
  const publicFileUrl = usePublicFileUrl();
  // A file read but not drawable as a PDF (PdfViewer).
  const [broken, setBroken] = useState(false);
  // The linked address whose answer was no PDF: the server said so.
  const [notPdfAt, setNotPdfAt] = useState("");

  useEffect(() => {
    setBroken(false);
    setNotPdfAt("");
    // A phone's row reads nothing until it is pressed.
    if (idle) {
      setPreviewURL("");
      setStatus("");
      setLoading(false);
      return;
    }
    if (!managed) {
      // A linked PDF is read through the server and shown as the local PDF it
      // was checked to be, as an uploaded one: the browser's viewer draws
      // nothing in the isolated frame an outside page would get.
      setPreviewURL("");
      const session = adapter.session;
      const published = publicFileUrl?.linkedPdf;
      if (!externalURL || !(published || session)) {
        setStatus(externalURL || unopened ? "pdf.linkPreviewFailed" : "");
        setLoading(false);
        return;
      }
      let live = true;
      let linkedURL = "";
      const controller = new AbortController();
      setStatus("pdf.loading");
      setLoading(true);
      void (published ? readPublishedLinkedPdf(published(block.id), controller.signal)
        : createUrlMetadataApi().readLinkedPdf(session!, externalURL, controller.signal))
        .then(createPdfPreviewObjectURLFromResponse)
        .then((url) => {
          linkedURL = url;
          if (!live) return URL.revokeObjectURL(url);
          setPreviewURL(url);
          setStatus("");
          setLoading(false);
        })
        .catch((error: unknown) => {
          if (!live) return;
          if (error instanceof LeafenApiError && error.code === urlMetadataErrorCodes.notPdf) setNotPdfAt(externalURL);
          setStatus("pdf.linkPreviewFailed");
          setLoading(false);
        });
      return () => {
        live = false;
        controller.abort();
        if (linkedURL) URL.revokeObjectURL(linkedURL);
      };
    }
    setPreviewURL("");
    const readable = Boolean(adapter.session || publicFileUrl);
    if (!readable || !fileId) {
      setStatus(readable ? "pdf.notFound" : "pdf.publicUnavailable");
      setLoading(false);
      return;
    }
    let current = true;
    let objectURL = "";
    // A published page reads the file from its public route.
    const resolver = publicFileUrl ? null : createFileDownloadCapabilityResolver(
      () => api.managedFileCapability(adapter.session!, fileId),
    );
    setStatus("pdf.loading");
    setLoading(true);
    void createPdfPreviewObjectURL(async () => (
      resolver ? (await resolver.resolve()).url : publicFileUrl!(fileId)
    )).then((url) => {
      objectURL = url;
      if (!current) return URL.revokeObjectURL(url);
      setPreviewURL(url);
      setStatus("");
      setLoading(false);
    }).catch(() => {
      if (current) {
        // Read but no PDF (its bytes don't start as one): the broken box, as one pdf.js can't draw.
        setBroken(true);
        setStatus("");
        setLoading(false);
      }
    });
    return () => {
      current = false;
      resolver?.clear();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [adapter.session, block.id, externalURL, fileId, managed, idle, publicFileUrl, unopened]);

  return {
    managed, externalURL, unopened, previewURL, status, loading, broken, setBroken,
    notPdf: Boolean(notPdfAt) && notPdfAt === externalURL,
  };
}
