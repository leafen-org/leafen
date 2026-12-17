import { useEffect, useLayoutEffect } from "react";
import type { Session } from "@/types";

/*
 * The account's outbox, one in a tab. Made anew for each session object the
 * app drew — a name or an email read from the server as it opens, a sign-in
 * taken again, the account's first steps — and for each drawing thrown away
 * before it showed, a tab held two outboxes of the one store: the first went
 * on sending what it read there while the second read it too and took a page
 * the first had made for one still being made (a title typed in a new page
 * and the tab reloaded at once waited on that page, gave up, and the page
 * stayed untitled). So the tab keeps one for each account, made the first
 * time a drawing asks for it, its sends going with the session drawn last,
 * and lets it go once nothing that showed draws it (signed out, another
 * account) — a moment after, so a drawing that takes it again at once (the
 * same session drawn anew) keeps it.
 */

interface Disposable {
  dispose(): Promise<void> | void;
}

type Kept<Outbox> = { outbox: Outbox; session: Session; holders: number };

const kept = new Map<string, Kept<Disposable>>();

/**
 * The outbox of the session's account in this tab: made by `make` the first
 * time, given what reads the session drawn last, and the same one after.
 */
export function useAccountOutbox<Outbox extends Disposable>(session: Session, make: (sessionNow: () => Session) => Outbox): Outbox {
  const userId = session.user.id;
  let here = kept.get(userId) as Kept<Outbox> | undefined;
  if (!here) {
    const made = { session, holders: 0 } as Kept<Outbox>;
    made.outbox = make(() => made.session);
    kept.set(userId, made);
    here = made;
  }
  const own = here;
  // A sign-in renewed, a name read anew: sent with from now on.
  useLayoutEffect(() => { own.session = session; }, [own, session]);
  useEffect(() => {
    own.holders += 1;
    return () => {
      own.holders -= 1;
      queueMicrotask(() => {
        if (own.holders > 0 || kept.get(userId) !== own) return;
        kept.delete(userId);
        void own.outbox.dispose();
      });
    };
  }, [own, userId]);
  return own.outbox;
}
