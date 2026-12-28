import type {
  PublicContentChange,
  PublicContentFollowWord,
  PublicContentSourceKind,
} from "@/publicContentWire.generated";
import { LiveSocket } from "../../../shared-web/src/liveSocket";
import { serverWebSocketUrl } from "./serverOrigin";

// A closed socket opens again after a pause twice as long each time, up to
// half a minute, a part of it by chance: everyone reading a site comes back
// as its server does.
const RETRY_FIRST_MS = 1_000;
const RETRY_MOST_MS = 30_000;
// Where no socket opens at all — a proxy before the server that carries
// none — what shows is read again this often instead, while it is seen.
const READ_AGAIN_MS = 30_000;

/** What a visitor's tab is at, as the server's reads name it. */
export type PublicContentFollowSource = {
  sourceKind: PublicContentSourceKind;
  token?: string;
  siteSlug?: string;
  /** What a view link opens with. */
  secret?: string;
};

export type PublicContentFollowing = {
  /**
   * Follows a page the tab shows: `marks` are those of what it has read of it,
   * asked each time the socket opens, and `hear` is told what changed since.
   * Returns what ends it.
   */
  follow: (pageId: string, marks: () => readonly string[], hear: (change: PublicContentChange) => void) => () => void;
  /** Whether the server tells the tab of changes now. */
  live: () => boolean;
};

type Followed = { pageId: string; marks: () => readonly string[]; hear: (change: PublicContentChange) => void };

function heardChange(data: unknown): PublicContentChange | null {
  try {
    const change: unknown = JSON.parse(String(data));
    return typeof change === "object" && change !== null && "pageId" in change ? change as PublicContentChange : null;
  } catch {
    return null;
  }
}

/**
 * The changes of a published page as they are made, for a visitor's open
 * tab: one socket for the pages the tab shows, held only while the tab is in
 * view and shows one. What it is at goes in its first word, never in its
 * address, which servers and proxies write down. Opened again, it says the
 * marks of what the tab has, and the server tells what changed meanwhile.
 */
export function createPublicContentFollowing(source: PublicContentFollowSource): PublicContentFollowing {
  const followed = new Set<Followed>();
  let socket: WebSocket | null = null;
  let retry = 0;
  let pause = RETRY_FIRST_MS;
  let again = 0;
  const say = (word: PublicContentFollowWord) => {
    if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify(word));
  };
  const pageOf = ({ pageId, marks }: Followed) => ({ pageId, marks: [...marks()] });
  const readsAgain = (on: boolean) => {
    window.clearInterval(again);
    again = on ? window.setInterval(() => {
      if (document.visibilityState !== "visible") return;
      for (const { pageId, hear } of [...followed]) hear({ pageId, again: true });
    }, READ_AGAIN_MS) : 0;
  };
  const open = () => {
    if (socket || !followed.size || document.visibilityState !== "visible") return;
    window.clearTimeout(retry);
    const opened = new LiveSocket(serverWebSocketUrl("/api/leafen/v1/public-content/changes"));
    socket = opened;
    let openedAt = 0;
    opened.onopen = () => {
      openedAt = Date.now();
      readsAgain(false);
      say({ ...source, follow: [...followed].map(pageOf) });
    };
    opened.onmessage = (message) => {
      const change = heardChange(message.data);
      if (!change) return;
      for (const { pageId, hear } of [...followed]) if (pageId === change.pageId) hear(change);
    };
    opened.onclose = () => {
      if (socket !== opened) return;
      socket = null;
      if (!followed.size) return;
      if (openedAt && Date.now() - openedAt > RETRY_MOST_MS) pause = RETRY_FIRST_MS;
      if (!openedAt && !again) readsAgain(true);
      retry = window.setTimeout(open, pause * (0.5 + Math.random() / 2));
      pause = Math.min(pause * 2, RETRY_MOST_MS);
    };
  };
  const close = () => {
    window.clearTimeout(retry);
    readsAgain(false);
    const closing = socket;
    socket = null;
    closing?.close();
  };
  const onSeen = () => {
    if (document.visibilityState !== "visible") {
      close();
      return;
    }
    pause = RETRY_FIRST_MS;
    open();
  };
  return {
    follow(pageId, marks, hear) {
      const page: Followed = { pageId, marks, hear };
      if (!followed.size) document.addEventListener("visibilitychange", onSeen);
      followed.add(page);
      if (socket) say({ follow: [pageOf(page)] });
      else open();
      return () => {
        if (!followed.delete(page)) return;
        if (!followed.size) {
          document.removeEventListener("visibilitychange", onSeen);
          close();
        } else if (![...followed].some((other) => other.pageId === pageId)) {
          say({ leave: [pageId] });
        }
      };
    },
    live: () => socket?.readyState === WebSocket.OPEN,
  };
}
