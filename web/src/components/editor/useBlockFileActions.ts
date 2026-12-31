import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "@/api";
import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import type { Session } from "@/types";
import { triggerBrowserFileDownload, triggerBrowserURLDownload, withFileDownloadName } from "@/lib/browserFileDownload";
import { createFileDownloadCapabilityResolver } from "@/lib/fileDownloadCapability";
import { downloadLink } from "@/lib/linkDownload";
import { keptWorkspaceFileObjectUrl } from "@/lib/offlineFiles";
import { usePublicFileUrl } from "@/lib/publicFileUrls";
import { onServerAnswersAgain } from "@/lib/serverAnswers";
import { fileWaitsForServer, isServerUnreachable } from "@/lib/serverReach";
import { enterpriseDLPErrorCodes } from "@/enterpriseDLPWire.generated";
import { fileNameFromUrl } from "../database/files";
import { linkedFileAddress, safeMediaUrl } from "./mediaBlockUrl";
import { canPreviewPassively, createPassiveFilePreviewObjectURL } from "@/lib/passiveFilePreview";
import { errorField } from "@/lib/errorField";
import { openTabAhead, openTabNow, sendTabOn } from "../../../../shared-web/src/tabAhead";

/** File commands resolve at the current file authority, including published
 * readers. A response for a replaced file or closed reader cannot act. */
export function useBlockFileActions(block: GraphBlock, session: Session | null) {
  const publicFileUrl = usePublicFileUrl();
  const fileId = isManagedFileBlock(block) ? String(block.content.fileId ?? "") : "";
  // A file's link opens only where it is one (linkedFileAddress), as its row;
  // one that opens nothing ("abc", "javascript:…", spaces alone) keeps its
  // menu, replacing, renaming and copying it (a "data:" file's menu with
  // "바꾸기", "원본 보기" and "이름 바꾸기").
  const external = fileId ? "" : block.type === "file" ? linkedFileAddress(block.content.url) : safeMediaUrl(block.content.url);
  const kept = !fileId && block.type === "file" && typeof block.content.url === "string" && block.content.url !== "";
  const name = String(block.content.name ?? block.content.fileName ?? "");
  const contentType = String(block.content.contentType ?? "");
  const source = useMemo(() => ({ fileId, external, session, publicFileUrl,
    resolver: fileId && session && !publicFileUrl
      ? createFileDownloadCapabilityResolver(() => api.managedFileCapability(session, fileId)) : null,
  }), [fileId, external, session, publicFileUrl]);
  const current = useRef<typeof source | null>(source); current.current = source;
  // Why the last press opened or saved nothing, as a catalog key. The
  // organization's data loss prevention keeping the file in is said as that,
  // not as a file that failed to load (2026-11-06), and so is a server that is
  // away: the file opens once it answers.
  const [failure, setFailure] = useState<"" | "file.downloadBlocked" | "opensWhenConnected" | "file.loadFailed">("");
  const fail = async (cause: unknown) => {
    const waits = Boolean(source.fileId) && await fileWaitsForServer(cause);
    if (current.current !== source) return;
    setFailure(waits ? "opensWhenConnected"
      : errorField(cause, "code") === enterpriseDLPErrorCodes.policyBlocked ? "file.downloadBlocked" : "file.loadFailed");
  };
  useEffect(() => {
    current.current = source; setFailure("");
    return () => { source.resolver?.clear(); if (current.current === source) current.current = null; };
  }, [source]);
  // Connected again, it opens: the words that it waits go.
  useEffect(() => failure === "opensWhenConnected" ? onServerAnswersAgain(() => setFailure("")) : undefined, [failure]);
  // The server's address for the file, or the copy a page kept for offline use has of it here.
  async function addressNow(resolver: NonNullable<typeof source.resolver>) {
    try {
      return (await resolver.resolve()).url;
    } catch (cause) {
      const kept = isServerUnreachable(cause) ? await keptWorkspaceFileObjectUrl(source.fileId) : "";
      if (!kept) throw cause;
      window.setTimeout(() => URL.revokeObjectURL(kept), 5 * 60 * 1000);
      return kept;
    }
  }
  async function resolve() {
    const url = source.fileId ? source.publicFileUrl ? source.publicFileUrl(source.fileId)
      : source.resolver ? await addressNow(source.resolver) : "" : source.external;
    return current.current === source ? url : "";
  }
  // Each try starts clear: an earlier refusal doesn't outlive a try that works.
  function clear() { setFailure(""); }
  async function download() {
    clear();
    try {
      const url = await resolve();
      if (!url) return;
      const saved = source.fileId && url.startsWith("blob:") ? await triggerBrowserFileDownload(await (await fetch(url)).blob(), name, { revokeAfterMs: 60_000 })
        : source.resolver ? await triggerBrowserURLDownload(url, name)
        : source.fileId ? await downloadLink(withFileDownloadName(url, name), name)
          : await downloadLink(url, name || fileNameFromUrl(url), block.type === "image" ? "picture" : block.type === "pdf" ? "pdf" : undefined);
      if (saved === "failed") void fail(new Error("The file couldn't be saved."));
    } catch (cause) { void fail(cause); }
  }
  function open() {
    clear();
    // A link's address is known as it is pressed.
    if (!fileId) {
      if (external && !openTabNow(external)) void fail(null);
      return;
    }
    // A file no tab can show is a download; a tab reserved for it stays blank.
    if (!canPreviewPassively(contentType)) { void download(); return; }
    // Reserve the tab during the click, before an asynchronous capability
    // read loses browser activation. Untrusted bytes never see an opener.
    const tab = openTabAhead();
    if (!tab) { void fail(null); return; }
    tab.opener = null;
    void resolve().then(async url => {
      if (!url) { tab.close(); return; }
      const preview = await createPassiveFilePreviewObjectURL(url, contentType);
      if (current.current !== source || tab.closed) { if (preview) URL.revokeObjectURL(preview); tab.close(); return; }
      if (preview) window.setTimeout(() => URL.revokeObjectURL(preview), 5 * 60 * 1000);
      sendTabOn(tab, preview || url);
    }).catch((cause) => { tab.close(); void fail(cause); });
  }
  return { available: Boolean(external || kept || fileId && (session || publicFileUrl)), failure, resolve,
    /** Opening this file downloads it, as no tab can show it. */
    downloadsOnOpen: Boolean(fileId && !canPreviewPassively(contentType)),
    isCurrent: () => current.current === source,
    open, download: () => { void download(); } };
}
