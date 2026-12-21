// Where the reader is in the conversation open, kept as the tab it is in
// rests in the Leafen app's window and gone back to as it opens again
// (shared-web tabRest.ts): the message at the list's top, as the messages
// around it are read anew — none at the newest, where a conversation opens by
// itself. What is being written needs nothing here: it is a draft already.
import { useRef, useState } from "react";

import { onTabRests, takeTabSeen } from "@leafen/shared-web/tabRest";

const READ = "leafen.messenger.read";
// How near the end counts as at it (useListPlace.ts).
const NEAR = 40;

const kept = takeTabSeen<string>(READ) ?? "";

onTabRests(() => {
  const list = document.querySelector<HTMLElement>(".m-view .m-messages");
  if (!list || list.scrollHeight - list.scrollTop - list.clientHeight < NEAR) return null;
  const top = list.getBoundingClientRect().top;
  const first = [...list.querySelectorAll<HTMLElement>(".m-message [data-ts], .m-message[data-ts]")].find((one) => one.getBoundingClientRect().bottom > top);
  return first?.dataset.ts ? { [READ]: JSON.stringify(first.dataset.ts) } : null;
});

/** The message a conversation goes to as it opens: the one gone to last, at first the one the tab was read at. */
export function useJump() {
  const [jump, setJump] = useState<{ ts: string; n: number; top?: boolean } | undefined>(kept ? { ts: kept, n: 1, top: true } : undefined);
  const pending = useRef(kept);
  return { jump, setJump, pendingJump: pending };
}
