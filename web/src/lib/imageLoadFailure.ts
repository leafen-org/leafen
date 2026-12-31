import { useEffect, useState } from "react";
import { onServerAnswersAgain } from "./serverAnswers";
import { serverWentAway } from "./serverReach";

// Whether a picture couldn't be loaded, for every place that draws one; each
// place draws its own failure in its own room. One that didn't come because
// the server is away is no failure: it comes by itself once the server
// answers, and its place says so meanwhile (ShowsWhenConnected).

/** The address that came to nothing, `away` while that was for want of the server. */
type Missed = { url: string; away: boolean };
const NOTHING_MISSED: Missed = { url: "", away: false };

function useMissedPicture(url: string) {
  const [missed, setMissed] = useState(NOTHING_MISSED);
  const away = missed.away && missed.url === url;
  // Asked for again as the server answers: the place draws it anew.
  useEffect(() => away ? onServerAnswersAgain(() => setMissed(NOTHING_MISSED)) : undefined, [away]);
  return {
    away,
    failed: url !== "" && missed.url === url && !missed.away,
    miss: () => {
      // What this device holds itself didn't fail for the server.
      if (/^(?:blob|data):/iu.test(url)) setMissed({ url, away: false });
      else void serverWentAway().then((gone) => setMissed({ url, away: gone }));
    },
  };
}

/**
 * The image's address, and whether that address failed to load or the
 * server refused to give one (`refused`, its error: a file gone or damaged).
 * `away`: it waits for the server, which gave no address (`unanswered`,
 * useWorkspaceFile's `away`) or didn't send the picture.
 */
export function useImageLoadFailure(url: string, refused = 0, unanswered = false) {
  const { failed, away, miss } = useMissedPicture(url);
  return { failed: refused > 0 || failed, away: refused <= 0 && (away || (unanswered && !url)), fail: miss };
}

/**
 * Whether a picture drawn as a box's background failed to load: a background
 * can't say so, so the same address is asked for as an image, which the
 * browser answers from what it already has.
 */
export function useBackgroundImageFailure(url: string | undefined, refused = 0, unanswered = false) {
  const { failed, away, fail } = useImageLoadFailure(url ?? "", refused, unanswered);
  useEffect(() => {
    if (!url || away || url.startsWith("linear-gradient")) return;
    let live = true;
    const probe = new Image();
    probe.onerror = () => { if (live) fail(); };
    probe.src = url;
    return () => {
      live = false;
      probe.onerror = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url, away]);
  return { failed, away };
}
