import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useEffect, useRef, useState } from "react";
import { isManagedFileBlock, type GraphBlock } from "../../contentGraph";
import { fileWaitsForServer, retryWhenServerMayAnswer, triesInRow } from "../../lib/serverReach";
import { readStoredFileAt } from "../../lib/storedFileRead";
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
  | "showsWhenConnected"
  | "pdf.notFound"
  | "pdf.publicUnavailable"
  | "pdf.previewFailed"
  | "pdf.linkPreviewFailed";

/** Being read: one that waits for the server goes on saying so while it is asked for again. */
const stillWaiting = (status: PdfStatus): PdfStatus => status === "showsWhenConnected" ? status : "pdf.loading";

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
  // Read again, once the server may answer, a PDF it was away for.
  const [again, setAgain] = useState(0);
  const tries = useRef(triesInRow());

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
      let stopWaiting = () => {};
      const controller = new AbortController();
      setStatus(stillWaiting);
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
        .catch(async (error: unknown) => {
          const waits = await fileWaitsForServer(error);
          if (!live) return;
          if (waits) {
            setStatus("showsWhenConnected");
            setLoading(false);
            stopWaiting = retryWhenServerMayAnswer(() => setAgain((times) => times + 1), tries.current);
            return;
          }
          if (error instanceof LeafenApiError && error.code === urlMetadataErrorCodes.notPdf) setNotPdfAt(externalURL);
          setStatus("pdf.linkPreviewFailed");
          setLoading(false);
        });
      return () => {
        live = false;
        stopWaiting();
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
    let stopWaiting = () => {};
    setStatus(stillWaiting);
    setLoading(true);
    void readStoredFileAt(fileId, publicFileUrl, (address) => createPdfPreviewObjectURL(() => address)).then((url) => {
      objectURL = url;
      if (!current) return URL.revokeObjectURL(url);
      setPreviewURL(url);
      setStatus("");
      setLoading(false);
    }).catch(async (error: unknown) => {
      const waits = await fileWaitsForServer(error);
      if (current && waits) {
        setStatus("showsWhenConnected");
        setLoading(false);
        stopWaiting = retryWhenServerMayAnswer(() => setAgain((times) => times + 1), tries.current);
      } else if (current) {
        // Read but no PDF (its bytes don't start as one): the broken box, as one pdf.js can't draw.
        setBroken(true);
        setStatus("");
        setLoading(false);
      }
    });
    return () => {
      current = false;
      stopWaiting();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [adapter.session, block.id, externalURL, fileId, managed, idle, publicFileUrl, unopened, again]);

  return {
    managed, externalURL, unopened, previewURL, status, loading, broken, setBroken,
    notPdf: Boolean(notPdfAt) && notPdfAt === externalURL,
  };
}
