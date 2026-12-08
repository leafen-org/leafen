import { useEffect, useRef } from "react";

import { askServer, serverAway } from "@/lib/serverAnswers";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";

const RETRY_MS = 30_000;
const FIRST_ASK_MS = 1_000;
// As often as an open workspace's change check asks (useWorkspaceChangeFollow.ts).
const LONGEST_ASK_MS = 10_000;

/**
 * While there is no workspace to show, the list is asked again by itself.
 *
 * None left ("none", the server's answer): every so often while the tab is
 * in sight, on coming back online and on coming back to the tab, so a page
 * shared again brings the app back by itself.
 *
 * None read ("unread" — the server didn't answer as the page opened, and
 * this device kept no copy of the list): as soon as the server may answer
 * again (retryWhenServerMayAnswer), hidden or not. Nothing else here asks
 * the server then — with no workspace there is no change check or socket
 * (useWorkspaceChangeFollow.ts) — so this asks it, a second after the page
 * opened and twice as long each time after, up to ten seconds: once it
 * answers, the list is read, and what waits for the server on this page
 * (the changes kept here, the page text left behind) goes with it. A page
 * reloaded while the server was out of reach stood at no workspace and sent
 * nothing until it was opened again, its window hidden in the app.
 */
export function useNoWorkspaceRetry(waiting: "none" | "unread" | undefined, refresh: () => void) {
  const latest = useRef(refresh);
  latest.current = refresh;
  useEffect(() => {
    if (!waiting) return undefined;
    const again = () => latest.current();
    if (waiting === "unread") {
      const stopRetry = retryWhenServerMayAnswer(again);
      let pause = FIRST_ASK_MS;
      let timer = 0;
      const ask = () => {
        if (serverAway()) askServer();
        pause = Math.min(pause * 2, LONGEST_ASK_MS);
        timer = window.setTimeout(ask, pause);
      };
      timer = window.setTimeout(ask, pause);
      return () => {
        window.clearTimeout(timer);
        stopRetry();
      };
    }
    const visible = () => { if (document.visibilityState === "visible") again(); };
    // Only a tab in sight asks on the clock; one behind asks as it comes back.
    const timer = window.setInterval(visible, RETRY_MS);
    window.addEventListener("online", again);
    document.addEventListener("visibilitychange", visible);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("online", again);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [waiting]);
}
