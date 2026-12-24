// Which of the people shown in a list can't open it: asked of the server as
// they come to be shown, together, and again once who may open it changes.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { callMethod } from "../api";
import { useLive } from "../liveBus";

export type Lacking = { of: (person: string) => boolean; ask: (people: string[]) => void };

// As many as one call takes.
const MOST = 200;

export function useLacking(list: string): Lacking {
  const [found, setFound] = useState<ReadonlySet<string>>(new Set());
  const [turn, setTurn] = useState(0);
  const asked = useRef(new Set<string>()), waiting = useRef<string[]>([]);
  const again = () => ((asked.current = new Set()), (waiting.current = []), setTurn((now) => now + 1));
  useEffect(() => (setFound(new Set()), again()), [list]);
  useLive((event) => {
    if (event.type === "file_access_changed" && event.file_id === list) again();
  });
  const ask = useCallback((people: string[]) => {
    const mine = asked.current;
    const fresh = people.filter((one) => one && !mine.has(one));
    if (fresh.length === 0) return;
    for (const one of fresh) mine.add(one);
    waiting.current.push(...fresh);
    // Those of every cell drawn now go in one call.
    if (waiting.current.length > fresh.length) return;
    window.setTimeout(async () => {
      while (waiting.current.length > 0 && asked.current === mine) {
        const some = waiting.current.splice(0, MOST);
        const answer = await callMethod("slackLists.access.lacking", { list_id: list, user_ids: some.join(",") });
        // Not told, nobody is said to lack it.
        if (asked.current !== mine || !answer.ok) return;
        const lack = new Set(answer.without_access);
        setFound((now) => new Set([...[...now].filter((one) => !some.includes(one)), ...lack]));
      }
    });
  }, [list, turn]);
  return useMemo(() => ({ of: (person) => found.has(person), ask }), [found, ask]);
}
