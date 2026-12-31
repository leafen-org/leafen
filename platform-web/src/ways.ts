// What an app's screen reaches outside by itself — the addresses its
// administrator opened to it (network.direct), its peer connections — ends in
// a screen that stands open as it is shut: an app stopped or taken from its
// person, a door shut, every app's outside shut at once. The page around the
// screen hears that from the server at once (internal/platform
// screen_ways.go) and has the screen's page narrow itself
// (shared-web/src/narrowing.ts). The screen hears by its context what is shut
// (`can`), and that it opens anew (`reopens`) where it couldn't. A screen that
// reaches nothing by itself is followed by no one.
import { LiveSocket } from "@leafen/shared-web/liveSocket";
import { narrowing, type Reach } from "@leafen/shared-web/narrowing";
import { serverPath, serverWebSocketUrl } from "@leafen/shared-web/serverOrigin";

/** How that stands, and where it is followed. */
export type Ways = Reach & { at: string };

export type ScreenWays = {
  /** What the screen is told, with what is shut to it as it stands. */
  within: <C extends object>(context: C) => C;
  /** Hears what Leafen's own script in the screen's page says, and says whether it was of this. */
  takes: (message: { leafen?: unknown; of?: unknown; all?: unknown }) => boolean;
};

/** The server says how it stands every half a minute: silent for longer, its line is gone without a word. */
const SILENT_MS = 75_000;
const AGAIN_MOST_MS = 8_000;

const none: ScreenWays = { within: (context) => context, takes: () => false };

/** Follows what a screen reaches; `retell` tells it anew where it is. */
export function followWays(frame: HTMLIFrameElement, opened: Ways | null | undefined, retell: () => void): ScreenWays {
  if (!opened) return none;
  const narrows = narrowing(frame, opened, {
    retell,
    reopen: () => {
      frame.remove();
      window.location.reload();
    },
  });
  let tries = 0;

  const follow = () => {
    let heard = 0;
    const socket = new LiveSocket(serverWebSocketUrl(opened.at));
    const watch = window.setInterval(() => { if (heard && performance.now() - heard > SILENT_MS) socket.close(); }, SILENT_MS / 3);
    socket.onmessage = ({ data }) => {
      heard = performance.now();
      tries = 0;
      narrows.hear(JSON.parse(String(data)) as Ways);
    };
    socket.onclose = () => {
      window.clearInterval(watch);
      // One that never opened, as the server holds as many as it takes, is asked without it.
      if (!heard) void fetch(serverPath(opened.at)).then(async (response) => { if (response.ok) narrows.hear((await response.json()) as Ways); }).catch(() => undefined);
      window.setTimeout(follow, Math.min(AGAIN_MOST_MS, 1_000 * 2 ** tries++));
    };
  };
  follow();

  return {
    within: (context) => {
      const { can } = context as { can?: Record<string, boolean> };
      if (!can) return context;
      const has = narrows.has();
      const shut = { ...("network.direct" in can && !has.direct.length ? { "network.direct": false } : {}), ...("realtime.webrtc" in can && !has.webrtc ? { "realtime.webrtc": false } : {}) };
      return { ...context, can: { ...can, ...shut }, ...(narrows.leaves() ? { reopens: true } : {}) };
    },
    takes: narrows.takes,
  };
}
