// Whether a thread the reader follows has replies they haven't read: its row
// in the sidebar stands out until they have.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

export function useThreadsWait(): boolean {
  const [waits, setWaits] = useState(false);
  const due = useRef<ReturnType<typeof setTimeout>>(undefined);
  // quiet: the mark stays as it was, read again as activity changes and the line comes back.
  const read = () => void callMethod("client.counts", { only: "threads" }).then((answer) => answer.ok && setWaits(Boolean((answer.threads as { has_unreads?: boolean } | undefined)?.has_unreads)));
  useEffect(() => {
    read();
    return () => clearTimeout(due.current);
  }, []);
  useLive((event) => {
    if (event.type !== "activity_changed" && event.type !== "hello") return;
    clearTimeout(due.current);
    due.current = setTimeout(read, 400);
  });
  return waits;
}
