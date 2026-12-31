// A page opened while another server answered at its address (serverHere.ts)
// read nothing of its own server's: its first reads failed, and it shows that
// they did. Once its server is back it is opened anew by itself, as the band
// over it said it would go on. One its server answered before the other came
// has what it showed, and goes on where it is; so does one used meanwhile,
// till nobody is at it (tabRest.ts mayOpenAnew).
import { anotherServerHere, followServerHere, signInAnswered } from "./serverHere";
import { mayOpenAnew } from "./tabRest";

const TRIES = 20;

/** Has a page that read nothing before another server came to its address open anew once its own is back; answers how to stop. */
export function openAnewOnceServerBack(): () => void {
  let another = anotherServerHere(), live = true;
  const stop = followServerHere(() => {
    const before = another;
    another = anotherServerHere();
    if (!before || another || signInAnswered()) return;
    void (async () => {
      for (let tried = 0; tried < TRIES && live && !another; tried += 1) {
        if (await mayOpenAnew() && live && !another) return window.location.reload();
      }
    })();
  });
  return () => {
    live = false;
    stop();
  };
}
