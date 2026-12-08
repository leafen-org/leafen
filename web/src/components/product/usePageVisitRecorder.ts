import { useEffect, useRef } from "react";
import { api } from "@/api";
import { heldSignIn } from "@/lib/authSessionStore";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { afterPageShown } from "@/lib/pageSideWork";
import { notePageOpenHere } from "@/lib/pageOpensHere";
import { noteVisitHere } from "@/lib/pageVisitsHere";
import { saveLastOpenedPage } from "@/lib/startPage";
import type { Session } from "@/types";
import { pageReadAlone } from "@/lib/pageReadAlone";

/** The same page's visit is kept at most this often. */
const PAGE_VISIT_INTERVAL = 60_000;
// When each page's visit was last sent, by whichever recorder: a row's page
// and the view that opened it both record it, which sent it twice.
const recorded = new Map<string, number>();

/**
 * Keeps the reader's visit to the page they open, for their library's
 * "최근" and "마지막 방문 시간"; a visit that can't be sent is tried again
 * the next time the page opens. A page made on this device is visited once
 * the server has it (apiTransport.ts). This device keeps the page too, to
 * start with when the server can't be reached. The visit goes once the page
 * is drawn and has read what it shows (pageSideWork.ts), even if another
 * page opens meanwhile; until the server keeps it, the lists that read
 * visits as they are now (usePageVisitsNow) have it already.
 */
export function usePageVisitRecorder(session: Session | null | undefined, pageId: string | null, workspaceId?: string, visited = true) {
  // The open noted on this browser last, so the same open read again (a new
  // session, the workspace known later) is not another.
  const noted = useRef<string | null>(null);
  useEffect(() => {
    // A page read for its databases alone isn't its reader's to visit (pageReadAlone.ts).
    if (!pageId || !session || pageReadAlone(pageId)) return void (noted.current = null);
    if (workspaceId) saveLastOpenedPage(session.user.id, workspaceId, pageId);
    const now = Date.now(), key = `${session.user.id}:${pageId}`;
    // Noted on this browser at every open, however soon after the last, for
    // the lists that put first what it opened (lib/pageOpensHere.ts), and
    // visited — neither while it only holds the database opened alone
    // (usePageViewVisitRecorder); going back to it from there is an open again.
    if (!visited) return void (noted.current = null);
    if (noted.current !== key) notePageOpenHere(session.user.id, pageId, now);
    noted.current = key;
    if (now - (recorded.get(key) ?? 0) < PAGE_VISIT_INTERVAL) return;
    recorded.set(key, now);
    const visit = noteVisitHere(session.user.id, pageId, workspaceId);
    afterPageShown(() => {
      // With the sign-in held then: one signed out meanwhile keeps it for next time.
      const held = heldSignIn(session);
      if (!held) {
        visit.refused();
        return void recorded.delete(key);
      }
      void api.recordPageVisit(held, pageId).then(visit.kept, () => {
        visit.refused();
        recorded.delete(key);
      });
    });
  }, [pageId, session, visited, workspaceId]);
}

/**
 * Keeps the reader's visits to what the page view shows: its page
 * (usePageVisitRecorder) or, a database of its body opened alone as its own
 * page, that database's own visit, as Notion's "전체 페이지로 열기" makes one
 * (internal/app/database_visits.go) — sent to the server alone, as the lists
 * that read visits here are of pages. The page holding it is neither
 * visited then, as Notion's keeps that page's last visit (seen 2026-12-08 in
 * Chrome, two tabs at different times: "qzxgivo" opened alone by its address
 * and from the sidebar, its page's "마지막 방문 시간" as before), nor opened
 * on this browser, nor is the database: Notion's device keeps the database's
 * open alone, its page's not (seen 2026-12-08 in Chrome, two tabs at
 * different times: opened alone with "전체 페이지로 열기" or by its address,
 * its page's opens stayed as they were).
 */
export function usePageViewVisitRecorder(session: Session | null | undefined, pageId: string | null, workspaceId?: string) {
  const alone = pageId ? inlineDatabaseOpenedAlone() : null;
  usePageVisitRecorder(session, pageId, workspaceId, !alone);
  useEffect(() => {
    if (!alone || !session) return;
    const now = Date.now(), key = `${session.user.id}:${alone}`;
    if (now - (recorded.get(key) ?? 0) < PAGE_VISIT_INTERVAL) return;
    recorded.set(key, now);
    afterPageShown(() => {
      const held = heldSignIn(session);
      if (!held) return void recorded.delete(key);
      void api.recordPageVisit(held, alone).catch(() => recorded.delete(key));
    });
  }, [alone, session]);
}
