import { useCallback, useMemo, useRef } from "react";

/**
 * A list whose rows decide who gets in — the inbox's access requests, each
 * approved with the role its own row shows, and Settings › 요청 — keeps its
 * rows where they are while a pointer rests on it: what came from outside
 * meanwhile (someone else's new request, read as it comes, newest first)
 * waits until the pointer leaves, and is then read afresh. Notion's inbox
 * puts a new notice at its top at once, and at the list's top the rows under
 * a resting pointer go down by one (seen 2026-12-05 in Chrome at 1440, two
 * tabs at two times; once the list is scrolled the browser keeps them in
 * place): a press aimed at one request's 승인 then lands on the one above,
 * giving another person access, with the role that row shows. Leafen keeps
 * permissions narrow, so the row aimed at is the row pressed, whatever the
 * browser and wherever the list is scrolled. A touch holds while the finger
 * is down. The person's own changes — reading, archiving, deciding, choosing
 * a tab — show at once.
 */
export function useListHoldUnderPointer() {
  const held = useRef(false);
  const owed = useRef<(() => void) | null>(null);
  const release = useCallback(() => {
    held.current = false;
    const again = owed.current;
    owed.current = null;
    again?.();
  }, []);
  /** Shows a change read from outside now, or, while a pointer rests on the list, reads it again (`again`) once it leaves. */
  const settle = useCallback((show: () => void, again: () => void) => {
    if (held.current) owed.current = again;
    else show();
  }, []);
  /** For the list's element. */
  const bind = useMemo(() => ({
    onPointerEnter: () => { held.current = true; },
    onPointerLeave: release,
  }), [release]);
  return { bind, settle };
}
