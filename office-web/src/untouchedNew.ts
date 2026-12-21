// The file a page opens, when it was just made new from a New menu (its
// address marked so, shared-web madeNew.ts) and is left as it was made —
// nothing written in it, nothing done to it here or anywhere —, goes as the
// page does, as the original's untitled files do: the drive puts it in the
// trash a little after, and has it back by itself when it is opened again
// (internal/drive/v3/editor_untouched.go). A page that goes may come back —
// read again, shown again from the browser's history —, so what it tells is
// never the end of the file. The mark, the version the file was made at, is
// taken off the address and kept for this tab alone, so a page read again
// knows it still and an address copied elsewhere carries none.
//
// A page that goes while its tab stays — the Leafen app ends, and opens its
// tabs again — tells nothing: the version is kept on the device for the tab
// to take back. Such a tab doesn't rest, so closing it still has the file go.
import { MADE_NEW } from "@leafen/shared-web/madeNew";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { holdsTab, tabStays } from "@leafen/shared-web/tabRest";
import { everUnsaved } from "./unsaved";
import { ticketsOf } from "./wopi";
import type { EditorUntouched } from "./editorWire.generated";

const keptAs = (fileId: string) => `leafen:office:made-new:${fileId}`;

/** Keeps the version the file was made at for this tab, or with null forgets it; the version kept, "" for none. */
function kept(fileId: string, version?: string | null): string {
  try {
    if (version) sessionStorage.setItem(keptAs(fileId), version);
    if (version === null) sessionStorage.removeItem(keptAs(fileId));
    return sessionStorage.getItem(keptAs(fileId)) ?? "";
  } catch {
    return version ?? "";
  }
}

/** Takes back the version kept on the device while the file's tab had no page, "" for none; given one, keeps it there. */
function carried(fileId: string, version?: string): string {
  try {
    if (version) localStorage.setItem(keptAs(fileId), version);
    const had = localStorage.getItem(keptAs(fileId)) ?? "";
    if (!version && had) localStorage.removeItem(keptAs(fileId));
    return had;
  } catch {
    return "";
  }
}

/** Watches the file the page opens: one just made, left as it was made, goes as the page does. */
export function watchMadeNew(fileId: string): void {
  const address = new URL(window.location.href);
  const marked = address.searchParams.get(MADE_NEW) ?? "";
  if (marked) {
    address.searchParams.delete(MADE_NEW);
    window.history.replaceState(window.history.state, "", `${address.pathname}${address.search}${address.hash}`);
  }
  const version = kept(fileId, [marked, carried(fileId)].find((one) => /^[1-9]\d*$/u.test(one)));
  if (!version) return;
  holdsTab(() => kept(fileId) !== "" && !everUnsaved());
  window.addEventListener("pagehide", () => {
    // Anything changed here, saved or not, keeps the file — and keeps it known as no new one.
    if (everUnsaved()) return void kept(fileId, null);
    if (!kept(fileId)) return;
    if (tabStays()) return void carried(fileId, version);
    void fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/editor/untouched?supportsAllDrives=true`, {
      method: "POST", keepalive: true, headers: { "Content-Type": "application/json" },
      // What the page opened it with, so the drive tells another place it is open in from this one.
      body: JSON.stringify({ version, openings: ticketsOf(fileId) } satisfies EditorUntouched),
    }).catch(() => undefined);
  });
}
