// What an app told its person is counted, on the app's card and on the icon of
// the Leafen app, until they see it: opening the app is seeing it. An app
// stays open for days, so being at its page is, too: as they come back to it,
// press something in it, and leave it, what came till then is seen. Else a
// day's notices, each read on the screen as it came, waited in the count till
// the page was loaded again (2026-12-30).
import type { Session } from "@leafen/shared-web/authWire.generated";
import { rested } from "@leafen/shared-web/comingBack";
import { onFramePress } from "@leafen/shared-web/framePresses";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { appFrame } from "./appPress";

let over = () => undefined as void;

/** Says that the app's notices are seen: once, and where the page `stays` open, for as long as they are at it. */
export function followSeen(slug: string, session: Session, stays: boolean): void {
  over();
  // Kept on its way as the page goes: the last is said by a tab that closes.
  const say = () => void fetchSignedIn(`/a/${slug}/_/notices/seen`, { method: "POST", keepalive: true }, session).catch(() => undefined);
  if (!stays) return say();
  const { ask, stop } = rested(say), heard = new AbortController();
  let here = false;
  const at = () => {
    here = true;
    ask();
  };
  const left = () => {
    if (here) say();
    here = false;
  };
  // Opened in a tab behind, it is seen as they come to it.
  if (!document.hidden) at();
  // The keyboard going to the app's own frame leaves nothing, and from there the window's coming and going isn't told: a press in it is.
  window.addEventListener("focus", at, { signal: heard.signal });
  window.addEventListener("blur", () => { if (!document.hasFocus()) left(); }, { signal: heard.signal });
  document.addEventListener("visibilitychange", () => (document.hidden ? left() : at()), { signal: heard.signal });
  const deaf = onFramePress((frame) => { if (frame === appFrame()) at(); });
  over = () => {
    stop();
    heard.abort();
    deaf();
  };
}
