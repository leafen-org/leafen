// The screens' live line to the server (the Web API's rtm.connect): one
// websocket that carries Slack-shaped events, opened again after it drops,
// waiting a little longer each time (up to half a minute) — but not for one
// signed out or kept out, whom the server turns away: asked once more, its
// answer says why, which the screen then shows (KeptOutWall.tsx).
import { callMethod, readMessengerAnswer, socketHere } from "./api";

export type LiveEvent = { type: string; [field: string]: unknown };

// What rtm.connect answers someone it will not let on again.
const TURNED_AWAY = new Set(["not_authed", "invalid_auth", "account_inactive", "access_paused", "two_factor_setup_required", "http_401", "http_403"]);

export type Live = {
  close: () => void;
  send: (event: LiveEvent) => void;
};

// How long a line stays up before a closed one is tried again after a
// second, not after the longer wait it had come to.
const STEADY_AFTER = 30_000;

/** Opens the live line; `onEvent` hears every event, `onState` whether it is
 * up, with the hello it came up with. */
export function openLive(onEvent: (event: LiveEvent) => void, onState: (up: boolean, hello?: LiveEvent) => void): Live {
  let socket: WebSocket | null = null;
  let closed = false;
  let wait = 1000;
  let steady = 0;
  let timer: number | undefined;

  async function connect() {
    if (closed) return;
    let address: URL;
    try {
      const answer = await callMethod("rtm.connect", { presence_aware: "true" });
      if (!answer.ok && TURNED_AWAY.has(answer.error)) {
        closed = true;
        onState(false);
        return;
      }
      if (!answer.ok || typeof answer.url !== "string") throw new Error(answer.ok ? "no_url" : answer.error);
      address = socketHere(answer.url);
    } catch {
      retry();
      return;
    }
    if (closed) return;
    socket = new WebSocket(address);
    socket.onmessage = (message) => {
      try {
        const event = readMessengerAnswer(String(message.data)) as LiveEvent;
        if (event.type === "hello") {
          // The wait goes back to a second once the line stayed up: one
          // closed again at once waits longer each time, as before.
          window.clearTimeout(steady);
          steady = window.setTimeout(() => (wait = 1000), STEADY_AFTER);
          onState(true, event);
        }
        onEvent(event);
      } catch {
        // Not an event; nothing to do.
      }
    };
    socket.onclose = () => {
      window.clearTimeout(steady);
      onState(false);
      socket = null;
      retry();
    };
  }

  function retry() {
    if (closed) return;
    timer = window.setTimeout(connect, wait);
    wait = Math.min(wait * 2, 30000);
  }

  void connect();
  return {
    close() {
      closed = true;
      window.clearTimeout(timer);
      window.clearTimeout(steady);
      socket?.close();
    },
    send(event) {
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(event));
    },
  };
}
