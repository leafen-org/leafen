import { useCallback, useRef, type MouseEvent } from "react";

// How long a button that just took its place lets a press go by.
const SETTLE_MS = 1_000;
// How long after the first the second press of a double press may come.
const AGAIN_MS = 500;

/**
 * Whether a button that just came where another stood — a job's "취소" turned
 * into "다운로드" as it finished, "에이전트 연결" into "새 코드" — has been there
 * long enough to take a press. Until then a press meant for what stood there
 * would land on it: a cancel became a download, a second press made the code
 * just shown anew (2026-11-06). `identity` names what stands in the place, null
 * for nothing yet: what comes there first takes a press at once, as none was
 * meant for anything else. The answer is asked as the press comes, so nothing
 * is drawn differently.
 */
export function useSettledPress(identity: unknown, ms = SETTLE_MS): () => boolean {
  const since = useRef(Number.NEGATIVE_INFINITY);
  const shown = useRef<unknown>(null);
  if (shown.current !== identity) {
    if (shown.current !== null) since.current = performance.now();
    shown.current = identity;
  }
  return useCallback(() => performance.now() - since.current >= ms, [ms]);
}

/**
 * Whether a press is the second of the one that brought these buttons — a
 * double press, a hand that shook. It comes soon after them, where the button
 * pressed first stood (`pressed`); one beside that place was meant for what it
 * is on and is taken however soon it comes (2026-12-30: an export's cancel
 * pressed in its first second did nothing). A key's second press falls where
 * the focus went on its own, wherever that stands.
 */
export function useSecondPress(identity: unknown) {
  const first = useRef<{ place: DOMRect; byKey: boolean } | null>(null);
  const settled = useSettledPress(identity, AGAIN_MS);
  const pressed = useCallback((event: MouseEvent<HTMLElement>) => {
    first.current = { place: event.currentTarget.getBoundingClientRect(), byKey: event.detail === 0 };
  }, []);
  const isSecond = useCallback((event: MouseEvent<HTMLElement>) => {
    if (!first.current || settled()) return false;
    const { place, byKey } = first.current;
    if (event.detail === 0) return byKey;
    return event.clientX >= place.left && event.clientX <= place.right && event.clientY >= place.top && event.clientY <= place.bottom;
  }, [settled]);
  return { pressed, isSecond };
}
