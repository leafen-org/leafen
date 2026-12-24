// Whether a thread the reader follows has replies they haven't read: its row
// in the sidebar stands out until they have; and whether agents work in any of
// their threads, which the sidebar has a row for too (codeStates.ts).
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { noteAgentThreads } from "./codeStates";
import { useLive } from "./liveBus";
import { unheard } from "./unheard";

export function useThreadsWait(): boolean {
  const [waits, setWaits] = useState(false);
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  const read = () => void callMethod("client.counts", { only: "threads" }).then((answer) => {
    // quiet: the mark stays as it was, read again as activity changes and the line comes back.
    if (!answer.ok) return;
    setWaits(answer.threads.has_unreads);
    noteAgentThreads(answer.threads.has_agent_sessions);
  });
  useEffect(() => {
    read();
    return () => clearTimeout(due.current);
  }, []);
  useLive((event) => {
    if (event.type !== "activity_changed" && !(event.type === "agent_session" && event.thread_ts) && !unheard(event, /^activity_changed$/)) return;
    clearTimeout(due.current);
    due.current = setTimeout(read, 400);
  });
  return waits;
}
