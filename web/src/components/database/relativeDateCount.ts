import { useEffect, useState } from "react";

/**
 * A relative date's count field ("지난 3 주"), on the desktop's quick filter and rule rows and in the phone's sheet
 * and rule screen alike: a whole count over 0 is the filter's as it is typed, so however the window or sheet goes
 * — a press outside it, its shade, Escape — nothing typed is lost. Other text (empty, 0, a part of one) writes
 * nothing, and the field left shows the count the filter keeps.
 */
export function useRelativeDateCount(count: number, onChange: (count: number) => void) {
  const [draft, setDraft] = useState(String(count));
  // A count from outside shows, but text that already reads as it ("05") is left as typed.
  useEffect(() => setDraft((text) => (text.trim() && Number(text) === count ? text : String(count))), [count]);
  return {
    draft,
    type(text: string) {
      setDraft(text);
      const next = Number(text);
      if (text.trim() && Number.isSafeInteger(next) && next > 0 && next !== count) onChange(next);
    },
    leave() {
      setDraft(String(count));
    },
    clear() {
      setDraft("");
    },
  };
}
