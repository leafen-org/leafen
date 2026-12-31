import { useSyncExternalStore } from "react";
import type { WebsocketProvider } from "y-websocket";
import type * as Y from "yjs";
import { i18next } from "@/i18n";
import { serverHoldsText } from "./serverTextLacks";
import type { Session } from "@/types";

// The server closes a page's connection with this when the organization's
// DLP policy refused text written in it (ygo_dlp_write_check.go).
export const DLP_REFUSED_CLOSE_CODE = 4451;

// It closes so too for an address an agent's words would have the screen ask by
// itself (outside_words_written.go): what holds the page is told as this, a mark
// no line starts with, and the address.
const OUTSIDE = "\u0000";

/** What holds the page, as the close's reason says it: the start of the line that holds the refused term after "dlp:" (ygo_dlp_write_check.go), "" for none; or an address (OUTSIDE). */
export function dlpRefusedLine(reason: string | undefined) {
  if (reason?.startsWith("outside")) return OUTSIDE + reason.slice("outside:".length);
  return reason?.startsWith("dlp:") ? reason.slice(4) : "";
}

/**
 * The words of a held page's notice, naming the line that holds the term by
 * its start ("" for none): what stands in for the notice while it is closed
 * asks whether it shows by them (SyncStatusBadge).
 */
export function dlpHeldNoticeWords(line: string) {
  if (line.startsWith(OUTSIDE)) return i18next.t("syncStatusBadge:outsideRefusedEdits", { address: line.slice(OUTSIDE.length) });
  return line ? i18next.t("syncStatusBadge:dlpRefusedEditsInLine", { line }) : i18next.t("syncStatusBadge:dlpRefusedEdits");
}

// How long after the person's last edit a held page offers its text again.
const OFFER_AGAIN_AFTER_EDIT_MS = 1_000;

type Hold = { cleared: (() => void) | null; stop: () => void; page: DLPHeldPage | null };

// The held rooms, by their connection.
const holds = new WeakMap<WebsocketProvider, Hold>();

/** A page held here: the start of the line that holds the term, and how to say why again. */
export type DLPHeldPage = { line: string; sayAgain: () => void };

// The pages held here, by their id, for the bar to say why their text waits
// (SyncStatusBadge): their connection holds, so no "offline" stands for it.
const heldPages = new Map<string, DLPHeldPage>();
const heldListeners = new Set<() => void>();

function heldChanged() {
  for (const listener of heldListeners) listener();
}

function subscribeHeld(listener: () => void) {
  heldListeners.add(listener);
  return () => { heldListeners.delete(listener); };
}

/** The page's hold for a term the organization blocks, while its text waits here; null otherwise. */
export function useDLPHeldPage(pageId: string | null) {
  return useSyncExternalStore(subscribeHeld, () => (pageId ? heldPages.get(pageId) ?? null : null), () => null);
}

/**
 * Keeps text written here that the organization's DLP policy refused — its
 * room closed for it (ygo_dlp_write_check.go) — on the page as written,
 * unsent: the room stays closed, the page says why (`said`, which hands back
 * how to take that notice away), and after each edit, once the person
 * pauses, the room opens again and offers all that was written here since.
 * The server takes it once no block's text gains a term the policy blocks —
 * the person took the term out — and the notice goes once the server is seen
 * holding the page as it is here; refused again, the page stays held. Opened
 * again from the server's copy instead, the page lost what was typed after
 * the term, and what was typed while it opened landed after the cut line
 * (2026-12-02). While held, the page takes no one else's changes. `line`
 * is the start of the line that holds the term, which the notice names.
 */
export function holdDLPRefusedText(
  provider: WebsocketProvider,
  document: Y.Doc,
  pageId: string,
  session: () => Session,
  gone: () => boolean,
  said?: (document: Y.Doc, line: string) => () => void,
  line = "",
) {
  provider.disconnect();
  // The page says why in one notice: the one before goes first, as the line
  // it named may have grown since (each new start of the line once stacked
  // another notice, and the first stayed after the page was taken).
  const say = (hold: Hold) => {
    hold.cleared?.();
    hold.cleared = said?.(document, hold.page?.line ?? line) ?? null;
  };
  // Its bar says so too while it waits, naming the line as the notice does;
  // pressed, it says the notice again.
  const mark = (hold: Hold, at: string) => {
    hold.page = { line: at, sayAgain: () => { if (holds.get(provider) === hold) say(hold); } };
    heldPages.set(pageId, hold.page);
    heldChanged();
  };
  // Refused again after an edit, it says so again: a notice closed meanwhile
  // left only the bar's mark.
  const held = holds.get(provider);
  if (held) {
    mark(held, line);
    say(held);
    return;
  }
  let offer = 0;
  const hold: Hold = { cleared: null, stop: () => undefined, page: null };
  mark(hold, line);
  say(hold);
  const release = () => {
    hold.stop();
    holds.delete(provider);
    hold.cleared?.();
    if (hold.page && heldPages.get(pageId) === hold.page) {
      heldPages.delete(pageId);
      heldChanged();
    }
  };
  // Whether the server took the page as it is here; asked once its room is
  // in step again, and after an edit while it is.
  const look = () => {
    void serverHoldsText(session(), pageId, document).then((held) => {
      if (held && !gone() && holds.get(provider) === hold && provider.wsconnected) release();
    }, () => undefined);
  };
  const edited = (_update: Uint8Array, origin: unknown) => {
    if (origin === provider) return;
    window.clearTimeout(offer);
    offer = window.setTimeout(() => {
      if (gone()) return release();
      if (provider.wsconnected) look();
      else provider.connect();
    }, OFFER_AGAIN_AFTER_EDIT_MS);
  };
  const synced = (inStep: boolean) => {
    if (gone()) release();
    else if (inStep) look();
  };
  hold.stop = () => {
    window.clearTimeout(offer);
    document.off("update", edited);
    document.off("destroy", release);
    provider.off("sync", synced);
  };
  document.on("update", edited);
  // The page let go, its notice goes with it; its copy here keeps the text.
  document.on("destroy", release);
  provider.on("sync", synced);
  holds.set(provider, hold);
}
