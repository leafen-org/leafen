import { useEffect } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import { isServerUnreachable, readUntilServerAnswers } from "./serverReach";
import { useStateUnlessSame } from "./useStateUnlessSame";
import type { DatabaseSourceTitle } from "@/components/editor/databaseTitles";
import type { CommentActorProfile, CommentRecord } from "@/commentWire.generated";
import { onCommentRevision } from "./commentRevisionEvents";
import { mentionPageTitlesNow } from "./peopleDirectory";
import { accessRevisionNow, followAccess } from "./workspaceChangeCheck";

// What a link block's target is for the person reading: a page, a database
// or a comment, the page that holds it, and its current name, or that they
// cannot open it. The editor asks the server once per page and target.

export type PageLinkTargetKind = "page" | "database" | "comment";

export type PageLinkTarget = {
  kind: PageLinkTargetKind;
  id: string;
  available: boolean;
  /** A page of a copy not yet made: it shows when it is. */
  copying?: boolean;
  /** The page holding the target is in the trash; it still opens there. */
  inTrash?: boolean;
  /** A page archived, itself or with a page above it the reader opens too. */
  archived?: boolean;
  pageId?: string;
  blockId?: string;
  title?: string;
  icon?: string;
  iconType?: string;
  /** A database without a name of several sources: their titles, which name it. */
  sourceTitles?: DatabaseSourceTitle[];
  /** A page's body holds something, which its document icon shows by its lines. */
  hasContent?: boolean;
  /** A page's verification: a verified one's mark after its name, a database's page too (PageNameVerifiedMark). */
  verifiedAt?: string;
  verificationExpiresAt?: string;
  /** The comment a link to one opens, as its reader reads it, and its writer; none for one they can't read, or gone. */
  comment?: CommentRecord;
  actorProfiles?: CommentActorProfile[];
};

type Pending = { resolve(target: PageLinkTarget | undefined): void; refuse(error: unknown): void; kind: PageLinkTargetKind; id: string };

// A target is read again after a short while, so a renamed, moved or
// trashed target shows as it is now; a page of a copy still being made is
// asked again sooner, so it shows once made while the copy goes on
// (2026-11-11: a large copy's sub-pages came only at its
// end, waiting for a page list that a copy's changes kept from finishing).
const CACHE_MS = 30_000;
const COPYING_ASKED_AGAIN_MS = 2_000;
// A read answers this many (the server's maxPageLinkTargets); a page with more
// links asks in parts (2026-11-05: 120 sub-pages were refused, each of them).
const TARGETS_PER_READ = 64;
// One read before the reader's access may have changed (`access`) is read again too.
const cache = new Map<string, { at: number; access: number; promise: Promise<PageLinkTarget | undefined> }>();
/** The targets read, as each was last. */
const known = new Map<string, PageLinkTarget>();
const batches = new Map<string, { session: Session; pageId: string; pending: Pending[] }>();

function flush(batchKey: string) {
  const batch = batches.get(batchKey);
  batches.delete(batchKey);
  if (!batch) return;
  for (let start = 0; start < batch.pending.length; start += TARGETS_PER_READ) {
    const part = batch.pending.slice(start, start + TARGETS_PER_READ);
    api.readPageLinkTargets(batch.session, batch.pageId, part.map(({ kind, id }) => ({ kind, id }))).then((response) => {
      for (const pending of part) {
        pending.resolve(response.targets.find((target) => target.kind === pending.kind && target.id === pending.id));
      }
    }, (error: unknown) => {
      // Unanswered, each is asked again once the server may answer (usePageLinkTarget).
      for (const pending of part) {
        if (isServerUnreachable(error)) pending.refuse(error);
        else pending.resolve(undefined);
      }
    });
  }
}

/** Reads a link target once for the session and page, with others asked in the same moment. */
const targetKey = (session: Session, pageId: string, kind: PageLinkTargetKind, id: string) =>
  `${session.token}\u0000${pageId}\u0000${kind}\u0000${id}`;

function readPageLinkTarget(session: Session, pageId: string, kind: PageLinkTargetKind, id: string) {
  const key = targetKey(session, pageId, kind, id);
  const cached = cache.get(key);
  if (cached && cached.access === accessRevisionNow() && Date.now() - cached.at < CACHE_MS) return cached.promise;
  const promise = new Promise<PageLinkTarget | undefined>((resolve, refuse) => {
    const batchKey = `${session.token}\u0000${pageId}`;
    let batch = batches.get(batchKey);
    if (!batch) {
      batch = { session, pageId, pending: [] };
      batches.set(batchKey, batch);
      queueMicrotask(() => flush(batchKey));
    }
    batch.pending.push({ resolve, refuse, kind, id });
  });
  cache.set(key, { at: Date.now(), access: accessRevisionNow(), promise });
  // A failed read is asked again next time.
  void promise.then((target) => { if (target) known.set(key, target); else cache.delete(key); }, () => cache.delete(key));
  return promise;
}

/** A link's target on a page as it was last read, for what can't wait for a read: a copy of the link as words. */
export function pageLinkTargetKnown(session: Session | null | undefined, pageId: string, kind: PageLinkTargetKind, id: string) {
  return session ? known.get(targetKey(session, pageId, kind, id)) : undefined;
}

/**
 * The target of a link on a page, once known; undefined while it is read or
 * where it cannot be. Read while the server doesn't answer, it is read again
 * once the server may (readUntilServerAnswers), what the link showed standing
 * meanwhile: taken for a target that can't be opened, a link read offline
 * kept its old name after the server was back (2026-11-25). So it is as the
 * reader's access may have changed: a share taken from them changes no page
 * linking to what it closes, and a link to a database kept its name until a
 * reload. A page their list holds opens to them, and isn't asked for.
 */
export function usePageLinkTarget(
  session: Session | null | undefined,
  pageId: string | undefined,
  kind: PageLinkTargetKind,
  id: string,
): PageLinkTarget | undefined {
  // A link drawn for the first time has nothing to clear, so it queues no update.
  const [target, setTarget] = useStateUnlessSame<PageLinkTarget | undefined>(undefined);
  useEffect(() => {
    setTarget(undefined);
    if (!session || !pageId || !id) return undefined;
    let again = 0;
    let stop = () => {}, commentsOn = "";
    const read = () => {
      stop = readUntilServerAnswers(() => readPageLinkTarget(session, pageId, kind, id), (next) => {
        setTarget(next);
        commentsOn = kind === "comment" ? next?.pageId ?? "" : "";
        if (next?.copying) again = window.setTimeout(() => {
          cache.delete(targetKey(session, pageId, kind, id));
          read();
        }, COPYING_ASKED_AGAIN_MS);
      });
    };
    read();
    const readAgain = () => {
      stop();
      window.clearTimeout(again);
      read();
    };
    const stopAccess = followAccess(() => { if (kind !== "page" || !mentionPageTitlesNow().has(id)) readAgain(); });
    // What a comment says is read again as it changes or goes on a page open
    // here, and for another page's as the person comes back to the window.
    const comeBack = () => { if (!document.hidden) readAgain(); };
    const unfollow = kind === "comment" ? onCommentRevision((change) => {
      if (change.pageId !== commentsOn) return;
      cache.delete(targetKey(session, pageId, kind, id));
      comeBack();
    }) : undefined;
    if (unfollow) document.addEventListener("visibilitychange", comeBack);
    return () => {
      stopAccess();
      unfollow?.();
      document.removeEventListener("visibilitychange", comeBack);
      stop();
      window.clearTimeout(again);
    };
  }, [id, kind, pageId, session]);
  return target;
}
