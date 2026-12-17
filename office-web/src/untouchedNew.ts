// The file a page opens, when it was just made new from a New menu (its
// address marked so, shared-web madeNew.ts) and is left as it was made —
// nothing written in it, nothing changed of it here —, goes as the page goes,
// as the original's untitled files do: the drive takes it away a little
// after, unless it is opened again meanwhile, as a page read again opens it
// (internal/drive/v3/editor_untouched.go). The mark is taken off the address
// and kept for this tab alone, so a page read again knows it still and an
// address copied elsewhere carries none.
import { MADE_NEW } from "@leafen/shared-web/madeNew";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { everUnsaved } from "./unsaved";

const keptAs = (fileId: string) => `leafen:office:made-new:${fileId}`;

const kept = (fileId: string, mark: boolean | null): boolean => {
  try {
    if (mark === true) sessionStorage.setItem(keptAs(fileId), "1");
    if (mark === false) sessionStorage.removeItem(keptAs(fileId));
    return sessionStorage.getItem(keptAs(fileId)) === "1";
  } catch {
    return Boolean(mark);
  }
};

/** Watches the file the page opens: one just made, left as it was made, goes as the page does. */
export function watchMadeNew(fileId: string): void {
  const address = new URL(window.location.href);
  const marked = address.searchParams.get(MADE_NEW) === "1";
  if (marked) {
    address.searchParams.delete(MADE_NEW);
    window.history.replaceState(window.history.state, "", `${address.pathname}${address.search}${address.hash}`);
  }
  if (!kept(fileId, marked || null)) return;
  // The version the file is opened at: it goes only while that is still its version, made and never changed.
  let version: string | null = null;
  void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=version,createdTime,modifiedTime`)
    .then((response) => (response.ok ? (response.json() as Promise<{ version?: string; createdTime?: string; modifiedTime?: string }>) : null))
    .then((facts) => {
      if (facts?.version && facts.createdTime === facts.modifiedTime) version = facts.version;
      else kept(fileId, false);
    }, () => undefined);
  window.addEventListener("pagehide", () => {
    if (!version) return;
    // Anything changed here, saved or not, keeps the file — and keeps it known as no new one.
    if (everUnsaved()) return void kept(fileId, false);
    void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/editor/untouched?supportsAllDrives=true`, {
      method: "POST", keepalive: true, headers: { "Content-Type": "application/json" }, body: JSON.stringify({ version }),
    }).catch(() => undefined);
  });
}
