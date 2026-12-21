// Who is active, as Slack's clients keep it: the line to the server is told
// whose marks are on the screen (presence_sub) and hears when one of them
// becomes active or away (presence_change); whether their notifications are
// paused comes with it (dnd.teamInfo, dnd_updated_user). The reader's own
// hands are told to it too (a "tickle", at most one a minute), which is how
// the server knows they are here.
import { useEffect, useMemo, useSyncExternalStore } from "react";

import { callMethod } from "./api";
import type { DndUpdatedEvent } from "./dndWire.generated";
import type { PresenceChangeEvent } from "./presenceLiveWire.generated";
import { listen, sendLive } from "./liveBus";
import { pausedNow, type DndStatus } from "./useDnd";

const TICKLE_EVERY = 60_000;
// The most people followed at once, as the server follows: past it, the
// first shown are followed (the sidebar's before a long list's).
const FOLLOW_MOST = 5000;
const IDLE_AFTER = 600_000;

// Whose marks are shown, and how many of each.
const shown = new Map<string, number>();
const active = new Set<string>();
const dnd = new Map<string, DndStatus>();
const listeners = new Set<() => void>();
let timer = 0;
let clock = 0;
let acted = Date.now();
let told = 0;

function changed() {
  for (const listener of listeners) listener();
}

function askDnd(users: string[]) {
  if (users.length === 0) return;
  void callMethod("dnd.teamInfo", { users: users.join(",") }).then((answer) => {
    // quiet: do-not-disturb is shown once known.
    if (!answer.ok) return;
    for (const [id, status] of Object.entries(answer.users)) dnd.set(id, status);
    changed();
  });
}

// The people followed said again, once for a burst of marks coming and going.
function follow() {
  window.clearTimeout(timer);
  timer = window.setTimeout(() => {
    const users = [...shown.keys()].slice(0, FOLLOW_MOST);
    sendLive({ type: "presence_sub", ids: users });
    askDnd(users.filter((id) => !dnd.has(id)));
  }, 50);
}

function tickle() {
  acted = Date.now();
  if (acted - told < TICKLE_EVERY) return;
  told = acted;
  sendLive({ type: "tickle" });
}

listen((event) => {
  if (event.type === "presence_change") {
    const users = Array.isArray(event.users) ? (event as unknown as Required<PresenceChangeEvent>).users : [String(event.user)];
    for (const user of users) {
      if (event.presence === "active") active.add(user);
      else active.delete(user);
    }
    changed();
  } else if (event.type === "dnd_updated_user") {
    dnd.set(String(event.user), (event as unknown as DndUpdatedEvent).dnd_status ?? {});
    changed();
  } else if (event.type === "hello") {
    // A new line knows nothing of this screen: whom it follows, and whether
    // its reader is at it.
    told = 0;
    if (Date.now() - acted < IDLE_AFTER) tickle();
    dnd.clear();
    follow();
  }
});

/** Listens for the reader's hands while the messenger is open. */
export function startPresence(): () => void {
  const kinds = ["pointerdown", "pointermove", "keydown", "wheel"] as const;
  for (const kind of kinds) window.addEventListener(kind, tickle, { passive: true, capture: true });
  // A pause begins and ends by the clock too.
  clock = window.setInterval(changed, 30_000);
  return () => {
    for (const kind of kinds) window.removeEventListener(kind, tickle, { capture: true });
    window.clearInterval(clock);
  };
}

export type Presence = { active: boolean; paused: boolean };

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/** How a person stands now, followed while the component is there. */
export function usePresence(id: string): Presence {
  useEffect(() => {
    if (!id) return;
    const before = shown.get(id) ?? 0;
    shown.set(id, before + 1);
    if (before === 0) follow();
    return () => {
      const left = (shown.get(id) ?? 1) - 1;
      if (left > 0) shown.set(id, left);
      else {
        shown.delete(id);
        follow();
      }
    };
  }, [id]);
  const state = useSyncExternalStore(subscribe, () => `${active.has(id) ? "on" : "away"}${pausedNow(dnd.get(id)).paused ? "-z" : ""}`);
  return { active: state.startsWith("on"), paused: state.endsWith("-z") };
}

const nobody: ReadonlySet<string> = new Set();

/** Those active now among the people followed, as one changes; nobody, and
 * nothing drawn again as they change, where it isn't asked for. */
export function useActiveIds(asked: boolean): ReadonlySet<string> {
  const joined = useSyncExternalStore(subscribe, () => (asked ? [...active].sort().join(",") : ""));
  return useMemo(() => (joined ? new Set(joined.split(",")) : nobody), [joined]);
}
