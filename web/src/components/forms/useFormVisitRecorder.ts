import { useEffect } from "react";
import { api } from "@/api";
import { useProductPages } from "@/components/product/productPagesContext";
import { heldSignIn } from "@/lib/authSessionStore";
import { afterPageShown } from "@/lib/pageSideWork";

/** The same form's visit is kept at most this often. */
const FORM_VISIT_INTERVAL = 60_000;
const recorded = new Map<string, number>();

/**
 * Keeps the reader's visit to a form they open — its view's builder in its
 * database, or its answer page as a page of the app or beside one — for an
 * open step's list, which offers the forms opened lately before a word is
 * typed (internal/app/form_visits.go). It goes by the page visit's route once
 * the screen is drawn, as a page's visit does (usePageVisitRecorder); one the
 * server can't keep is tried again the next time the form opens. None where
 * no one is signed in to the app.
 */
export function useFormVisitRecorder(viewId: string | null | undefined) {
  const session = useProductPages()?.session;
  useEffect(() => {
    if (!viewId || !session) return;
    const now = Date.now(), key = `${session.user.id}:${viewId}`;
    if (now - (recorded.get(key) ?? 0) < FORM_VISIT_INTERVAL) return;
    recorded.set(key, now);
    // It goes even if the form closes meanwhile, as a page's visit does.
    afterPageShown(() => {
      // With the sign-in held then: one signed out meanwhile keeps it for next time.
      const held = heldSignIn(session);
      if (!held) return void recorded.delete(key);
      void api.recordPageVisit(held, viewId).catch(() => recorded.delete(key));
    });
  }, [session, viewId]);
}
