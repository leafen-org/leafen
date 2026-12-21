import { useEffect, useRef } from "react";
import { request } from "@/apiTransport";
import { graphWriteWaitsForServer } from "@/lib/nativePageMutationFailure";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import { pagePresenceNow } from "@/lib/pagePresenceStore";
import { afterKeptChangesWent } from "@/lib/pageTextBehindKeptChanges";
import { replaceRoute, ROUTE_CHANGE_EVENT, routeInfoFromPath } from "@/lib/router";
import type { Page, Session } from "@/types";
import { freshPageBlank } from "./freshPages";

/*
 * A page "새로 › 페이지" or the sidebar's "새 페이지" shortcut makes is made a
 * draft (its making asks for one, pageCreationHere's draft): a page at its own
 * address, in its maker's private pages on each of their screens, that no one
 * else's list names until something is put in it (page_drafts.go). This tab
 * follows the drafts it made. Words typed in one, or anything pasted or
 * dropped in it, keep it at once — and the keep the server didn't take, this
 * device away from it or it off, goes again until it does, after a reload
 * too: the first thing put in a draft is told the server however late it
 * gets there (the server never lets go of a draft on its own, but keeps one
 * its screen never left a day on). Left with nothing done in it — another page
 * or screen opened, by the sidebar, a link, back or forward — it is left on
 * the server once what was done in it here has gone there: the server lets
 * it go only while it still holds nothing, and keeps it otherwise; gone, the
 * list here lets it go too. Opened on another device of its maker's too (one
 * may be writing in it away from the server), it goes to the trash, where what
 * that device sends still reaches it, and the list here shows it there. Read
 * again in this tab (a reload), a draft it made is kept, as a page made before is.
 */

type Draft = {
  /** The address it was opened from, which the way back to it shows once it is gone. */
  from: string;
  /** Something was done in it here: it is kept. */
  done: boolean;
  session?: Session;
};

const drafts = new Map<string, Draft>();
// The drafts this tab let go of, by the address each was opened from.
const gone = new Map<string, string>();
const goneListeners = new Set<(pageId: string, trashedAt?: string) => void>();
// The keeps of drafts made here the server hasn't taken yet, each with the
// sign-in to send it in, sent again until it does (sendOwedKeeps).
const owed = new Map<string, Session | undefined>();
// The drafts this tab made and neither kept nor left, and the ones whose keep
// is still owed, read again after a reload.
const MADE_HERE_KEY = "leafen:page-drafts-made-here";
// How long a keep the server didn't take waits before it goes again, longer
// each time it doesn't, and at once when the device is back online.
const KEEP_AGAIN_MS = [2_000, 5_000, 15_000, 30_000, 60_000];

const sameId = (left: string | null, right: string) => left !== null && left.replace(/-/g, "").toLowerCase() === right.replace(/-/g, "").toLowerCase();

function openPageId() {
  const route = routeInfoFromPath(window.location.pathname);
  return route.kind === "page" ? route.pageId : route.kind === "database" ? route.databaseId : null;
}

function madeHereBefore(): string[] {
  try {
    const kept: unknown = JSON.parse(window.sessionStorage.getItem(MADE_HERE_KEY) ?? "[]");
    return Array.isArray(kept) ? kept.filter((id): id is string => typeof id === "string").slice(-32) : [];
  } catch {
    return [];
  }
}

function writeMadeHere() {
  try {
    const ids = [...new Set([...[...drafts].flatMap(([id, draft]) => (draft.done ? [] : [id])), ...owed.keys()])];
    if (ids.length) window.sessionStorage.setItem(MADE_HERE_KEY, JSON.stringify(ids));
    else window.sessionStorage.removeItem(MADE_HERE_KEY);
  } catch {
    // A tab that can't keep it keeps none: after a reload such a draft is kept by the server a day on.
  }
}

// The drafts made before this tab was read again, kept once a sign-in can say so.
let reloaded = typeof window === "undefined" ? [] : madeHereBefore();

/** Opens a page just made as a draft, which this tab keeps or leaves. */
export function markDraftPage(page: Page) {
  if (typeof window === "undefined") return;
  drafts.set(page.id, { from: `${window.location.pathname}${window.location.search}${window.location.hash}`, done: false });
  writeMadeHere();
  follow();
}

/** Whether this tab made the page as a draft it hasn't kept or left yet, which the server lets go of as it is left. */
export function isDraftMadeHere(pageId: string) {
  return drafts.get(pageId)?.done === false;
}

/** Hears the drafts this tab let go of, to take them out of its list — into its trash, with when, those that went there; the returned function stops it. */
export function onDraftPageGone(listener: (pageId: string, trashedAt?: string) => void) {
  goneListeners.add(listener);
  return () => { goneListeners.delete(listener); };
}

const draftApi = {
  keep: (session: Session, pageId: string) => request<{ gone: boolean }>(
    `/pages/${encodeURIComponent(pageId)}/draft/keep`, { method: "POST", body: "{}" }, session),
  leave: (session: Session, pageId: string) => request<{ gone: boolean; trashedAt?: string }>(
    `/pages/${encodeURIComponent(pageId)}/draft/leave`, { method: "POST", body: "{}" }, session),
};

let following = false;
function follow() {
  if (following) return;
  following = true;
  window.addEventListener(ROUTE_CHANGE_EVENT, noteHistoryMove);
  window.addEventListener("popstate", noteHistoryMove);
  document.addEventListener("input", noteWriting, true);
  document.addEventListener("paste", notePutIn, true);
  document.addEventListener("drop", notePutIn, true);
}

// The way back or forward to a draft let go of shows the address it was opened from in its step.
function noteHistoryMove() {
  const open = openPageId();
  for (const [id, from] of gone) {
    if (sameId(open, id)) {
      replaceRoute(from);
      return;
    }
  }
}

function openDraft(target: EventTarget | null) {
  const open = openPageId();
  if (!open || !(target instanceof Node)) return null;
  const main = document.querySelector("[data-app-main]");
  if (!main?.contains(target)) return null;
  for (const [id, draft] of drafts) if (!draft.done && sameId(open, id)) return { id, draft, main };
  return null;
}

function keep(id: string, draft: Draft) {
  draft.done = true;
  owe(id, draft.session);
}

/** Owes the server a draft's keep, sent until it takes it; `session` the sign-in to send it in, once known. */
function owe(id: string, session: Session | undefined) {
  owed.set(id, session ?? owed.get(id));
  writeMadeHere();
  void sendOwedKeeps();
}

let sending = false, sendAgain = false, hearingOnline = false, keepTries = 0;
let keepTimer: ReturnType<typeof setTimeout> | undefined;

function keepAgainNow() {
  keepTries = 0;
  void sendOwedKeeps();
}

// Sends the keeps owed, one round at a time. One the server can't take now
// (by the rule a change kept on this device waits by) goes again later; one
// it refused for good — the page gone, or not this person's — is owed no more.
async function sendOwedKeeps() {
  if (sending) {
    sendAgain = true;
    return;
  }
  if (!hearingOnline) window.addEventListener("online", keepAgainNow);
  hearingOnline = true;
  sending = true;
  clearTimeout(keepTimer);
  let waiting = false;
  try {
    do {
      sendAgain = false;
      for (const [id, session] of [...owed]) {
        if (!session) continue;
        try {
          await draftApi.keep(session, id);
          owed.delete(id);
        } catch (error) {
          if (graphWriteWaitsForServer(error)) waiting = true;
          else owed.delete(id);
        }
      }
    } while (sendAgain);
  } finally {
    sending = false;
    writeMadeHere();
  }
  if (!waiting) keepTries = 0;
  else keepTimer = setTimeout(() => void sendOwedKeeps(), KEEP_AGAIN_MS[Math.min(keepTries++, KEEP_AGAIN_MS.length - 1)]);
}

// Words in its title or body keep it; an empty line alone doesn't.
function noteWriting(event: Event) {
  const found = openDraft(event.target);
  if (found && !freshPageBlank(found.main)) keep(found.id, found.draft);
}

function notePutIn(event: Event) {
  const found = openDraft(event.target);
  if (found) keep(found.id, found.draft);
}

async function leaveDraft(id: string, draft: Draft, session: Session) {
  // What was done in it here goes first: the server judges it with all of it.
  await afterOwnWrites();
  await afterKeptChangesWent(id);
  if (draft.done) return;
  const answer = await draftApi.leave(session, id);
  // In the trash, its address shows it there, as the way back to it does.
  if (answer.trashedAt) {
    for (const listener of [...goneListeners]) listener(id, answer.trashedAt);
    return;
  }
  if (!answer.gone) return;
  gone.set(id, draft.from);
  for (const listener of [...goneListeners]) listener(id);
}

/**
 * Follows the page open, when this tab made it as a draft: once another page
 * or screen took its place, it is left, unless something was done in it, or
 * another person, or this person's other tab or device, has it in sight.
 */
export function useDraftPageLeaving(page: Page | undefined, session: Session | undefined) {
  const latest = useRef(session);
  latest.current = session;
  const id = page?.id;
  useEffect(() => {
    if (!session) return;
    // Made before this tab was read again: kept, as a page made before a reload is.
    for (const made of reloaded) if (!drafts.has(made)) owed.set(made, session);
    reloaded = [];
    // A keep owed goes in the sign-in this tab has now.
    for (const id of owed.keys()) owed.set(id, session);
    if (owed.size) keepAgainNow();
    writeMadeHere();
  }, [session]);
  useEffect(() => {
    const draft = id ? drafts.get(id) : undefined;
    if (!id || !draft) return;
    draft.session = latest.current;
    return () => {
      // Drawn again in place, it is still the page open.
      if (sameId(openPageId(), id) || drafts.get(id) !== draft) return;
      drafts.delete(id);
      writeMadeHere();
      const who = latest.current ?? draft.session;
      const here = pagePresenceNow(id), others = here.peers.some((peer) => !peer.isCurrent) || (here.inSight ?? 0) > 1;
      if (draft.done || others || !who) return;
      void leaveDraft(id, draft, who).catch(() => undefined);
    };
  }, [id]);
}
