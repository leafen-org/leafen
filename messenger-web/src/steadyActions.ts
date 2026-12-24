// What can be done with a message, the same from one drawing of the screen to
// the next, so that a press that changes one message draws that one again and
// not the whole list (Message.tsx): each is done as it stands when it is
// pressed. New only as what a message shows of it changes — the to-dos, which
// threads hold a draft, and what is scheduled in them.
import { useMemo, useRef } from "react";

import type { MessageActions } from "./Message";

type Done = ((...args: unknown[]) => unknown) | undefined;

export function useSteadyActions(actions: MessageActions, todoAt: unknown, drafts: Record<string, unknown>, scheduled: unknown): MessageActions {
  const latest = useRef(actions);
  latest.current = actions;
  const threads = Object.keys(drafts).filter((place) => !place.endsWith("|")).sort().join();
  return useMemo(() => {
    const done = (name: string) => (...args: unknown[]) => (latest.current as unknown as Record<string, Done>)[name]?.(...args);
    return Object.fromEntries(Object.entries(latest.current).map(([name, what]) => [name, typeof what === "function" ? done(name) : what])) as MessageActions;
  }, [actions.me, todoAt, threads, scheduled]);
}
