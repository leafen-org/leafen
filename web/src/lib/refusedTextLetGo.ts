import { useEffect, useRef, type MutableRefObject } from "react";
import * as Y from "yjs";
import { listYgoRecoveryLocalEdits } from "@/offline";
import type { Session } from "@/types";
import { ownLockFlip } from "./ownLockFlips";
import { usePageLockedForMe } from "./pageLockedForMe";
import { pageShownInTrash } from "./pageShownInTrash";
import { afterKeptChangesWent } from "./pageTextBehindKeptChanges";
import { serverLacks, serverStillLacks } from "./serverTextLacks";
import { unsentPageLines, type UnsentLine } from "./unsentPageLines";

// How long a page that turned read-only waits for the server to store what
// it already took before asking what of this device's text it doesn't have.
const REFUSED_EDITS_SETTLE_MS = 1500;

/**
 * Told, with the page as it was here, when text written here was let go; with
 * the page's ID when its lock refused it, else with the lines written here.
 */
export type RefusedEditsHeard = (document: Y.Doc, lockedPageId?: string, written?: readonly UnsentLine[]) => void;

/**
 * Lets a page's copy here go when the server takes none of the person's text
 * — the page turned read-only for them, or is shown locked for them — and
 * lacks some of what was written here, and says what was let go
 * (usePageCollaboration).
 */
export function useRefusedTextLetGo(input: {
  session: Session | null;
  pageId: string | null;
  document: Y.Doc | null;
  editable: boolean | undefined;
  held: boolean;
  heldRef: MutableRefObject<boolean>;
  isHeld: MutableRefObject<(() => Promise<boolean>) | undefined>;
  onRefusedEdits: MutableRefObject<RefusedEditsHeard | undefined>;
  onTurnedReadOnly: MutableRefObject<(() => void) | undefined>;
  /** Lets the copy here go: the page opens again from the server's. */
  letGo: () => void;
}) {
  const { session, pageId, document, editable, held, heldRef, isHeld, onRefusedEdits, onTurnedReadOnly } = input;
  const letGo = useRef(input.letGo);
  letGo.current = input.letGo;
  const wasEditable = useRef(false);
  // A page that turned read-only for the person, while open or since this
  // device last edited it, takes none of what they wrote: the server refuses
  // it. When the server lacks any of their changes, text or deletions, their
  // copy here is let go so the page shows what everyone else sees, and they
  // are told so. When it holds them all, nothing of theirs is lost: the copy
  // and its drawn body stay as they are, the room bringing what else changes,
  // and they are told only that the page turned read-only. Let go then too,
  // the page was opened again for nothing, every line drawn anew: on a page
  // of 30,000 lines whose parent went to the trash, about a minute of frames
  // a second apart after the band showed (2026-12-17, CPU ×2).
  useEffect(() => {
    if (editable === true) wasEditable.current = true;
  }, [editable, pageId]);
  useEffect(() => {
    wasEditable.current = false;
  }, [pageId]);
  useEffect(() => {
    if (editable !== false || held || !session || !pageId || !document) return;
    let stopped = false;
    const stop = new AbortController();
    // Whether it was editable here stays known until this check finishes: a
    // re-run before then (a renewed session, a new copy) asks again.
    const timer = window.setTimeout(() => void (async () => {
      if (heldRef.current || await isHeld.current?.() || stopped) return;
      // A page shown in the trash may still take the person's text — a
      // draft of theirs, written in on a device away from the server (the
      // server's page_drafts.go): what was kept here of it goes first, its
      // text waiting behind it until then (pageTextBehindKeptChanges.ts),
      // and the room, opening again, takes the text after; the server is
      // asked what it lacks once that went, and again a few seconds while it
      // lacks some. Asked once before, that device's text coming back was let
      // go as refused.
      const mayTakeText = pageShownInTrash(pageId);
      if (mayTakeText) await afterKeptChangesWent(pageId, stop.signal);
      if (stopped || heldRef.current) return;
      const turnedReadOnly = wasEditable.current;
      const edited = turnedReadOnly
        ? [Y.encodeStateAsUpdate(document)]
        : (await listYgoRecoveryLocalEdits(session.user.id, { pageId }))[0]?.updates ?? [];
      if (stopped || edited.length === 0) return;
      const update = Y.mergeUpdates(edited);
      const lacking = mayTakeText ? await serverStillLacks(session, pageId, update, () => stopped) : await serverLacks(session, pageId, update);
      if (stopped || heldRef.current) return;
      wasEditable.current = false;
      if (!lacking) {
        if (turnedReadOnly) onTurnedReadOnly.current?.();
        return;
      }
      const { lines } = await unsentPageLines(session.user.id, pageId).catch(() => ({ lines: [] }));
      if (stopped || heldRef.current) return;
      onRefusedEdits.current?.(document, undefined, lines);
      letGo.current();
    })().catch(() => {
      // The next turn to read-only asks again.
    }), REFUSED_EDITS_SETTLE_MS);
    return () => {
      stopped = true;
      stop.abort();
      window.clearTimeout(timer);
    };
  }, [editable, held, document, session, pageId, heldRef, isHeld, onRefusedEdits, onTurnedReadOnly]);

  // A page shown locked for the person (lib/pageLockedForMe.ts) keeps their
  // access, but its room takes none of their text (ygo_access_recheck.go):
  // what this device wrote and the server doesn't hold — typed while away
  // as someone locked it, say — is let go and offered to copy, as the lock's
  // refusal of kept changes is (refusedEditsNotice.ts). Only text this
  // device may not have sent is asked of the server, so a locked page opened
  // or locked here asks nothing; a lock this tab just changed held only what
  // its room had taken.
  const locked = usePageLockedForMe(pageId ?? "");
  useEffect(() => {
    if (!locked || editable !== true || held || !session || !pageId || !document || ownLockFlip(pageId)) return;
    let stopped = false;
    const timer = window.setTimeout(() => void (async () => {
      const unsent = (await listYgoRecoveryLocalEdits(session.user.id, { unsent: true, pageId }))[0]?.updates ?? [];
      if (stopped || heldRef.current || unsent.length === 0) return;
      const lacking = await serverLacks(session, pageId, Y.mergeUpdates(unsent));
      if (stopped || heldRef.current || !lacking) return;
      onRefusedEdits.current?.(document, pageId);
      letGo.current();
    })().catch(() => {
      // Asked again as the page shows locked again.
    }), REFUSED_EDITS_SETTLE_MS);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [locked, editable, held, document, session, pageId, heldRef, onRefusedEdits]);
}
