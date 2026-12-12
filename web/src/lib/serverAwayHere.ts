import { useEffect, useState } from "react";
import { onServerAnswersAgain, onServerAway, serverAway, serverHealthNow } from "./serverAnswers";

/**
 * Whether the server is out of reach: as the app's requests find it
 * (serverAnswers.ts), and, while `ask`, as its health says when asked once —
 * before the product's requests have gone anywhere, as a lock asking as the
 * tab opens.
 */
export function useServerAwayHere(ask: boolean): boolean {
  const [found, setFound] = useState(serverAway);
  const [asked, setAsked] = useState(false);
  useEffect(() => {
    setFound(serverAway());
    const stopAway = onServerAway(() => setFound(true));
    const stopBack = onServerAnswersAgain(() => setFound(false));
    return () => { stopAway(); stopBack(); };
  }, []);
  useEffect(() => {
    if (!ask) {
      setAsked(false);
      return undefined;
    }
    let live = true;
    void serverHealthNow().then((health) => { if (live) setAsked(health === "away"); });
    return () => { live = false; };
  }, [ask]);
  return found || (ask && asked);
}
