import { i18next } from "@/i18n";
import { createUrlMetadataApi } from "@/urlMetadataApi";
import { openTabNow } from "../../../shared-web/src/tabAhead";
import { loadSession } from "./authSessionStore";
import { type FileDownloadResult, triggerBrowserFileDownload, triggerBrowserLinkDownload } from "./browserFileDownload";
import { pictureOriginalHref, pictureShownAt } from "./outsidePictures";
import { appToastStack } from "./productToast";

// A browser saves what a link leads to only on the page's own site. What
// another site keeps it opens instead, in the page's own window: the page went
// for that site's, with whatever was being read or written on it (2026-12-28).
// So a linked file is read first and saved from here — a picture and a PDF
// through the server, which reads them for the page too, any other file where
// its site lets a page read it — and one that can't be read is said to be on
// the other site, with its original to open in a tab of its own.

// How long the browser has to take a file it is given.
const TAKEN_WITHIN_MS = 60_000;

/** `elsewhere` is a file another site keeps that couldn't be read, which has been said. */
export type LinkDownloadResult = FileDownloadResult | "elsewhere";

/**
 * Downloads what an address holds, this server's file or one linked from
 * another site, the page staying where it is. `kind` is what a linked one is,
 * where the server reads it.
 */
export async function downloadLink(url: string, name: string, kind?: "picture" | "pdf"): Promise<LinkDownloadResult> {
  const original = pictureOriginalHref(url);
  if (!original) return triggerBrowserLinkDownload(url, name);
  try {
    const at = kind === "picture" ? await pictureShownAt(url) : url;
    if (at && !pictureOriginalHref(at)) return await triggerBrowserLinkDownload(at, name);
    if (at) return await triggerBrowserFileDownload(await bytesAt(at, kind), name, { revokeAfterMs: TAKEN_WITHIN_MS });
  } catch {
    // Not to be read from here: said below.
  }
  appToastStack()?.notify(i18next.t("blockItem:file.onAnotherSite", { site: new URL(original).host }), "error",
    { label: i18next.t("blockItem:image.openOriginal"), onClick: () => { openTabNow(original); } });
  return "elsewhere";
}

async function bytesAt(address: string, kind: "picture" | "pdf" | undefined): Promise<Blob> {
  const session = kind === "pdf" ? loadSession() : null;
  if (session) return (await createUrlMetadataApi().readLinkedPdf(session, address)).blob();
  const response = await fetch(address, { credentials: "omit", referrerPolicy: "no-referrer" });
  if (!response.ok) throw new Error(`The file couldn't be read (${response.status}).`);
  return response.blob();
}
