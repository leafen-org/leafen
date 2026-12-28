import { request } from "@/apiTransport";
import type { Session } from "@/types";

// A person's own start screen as the server keeps it
// (internal/app/account_start_screen.go): its places now, in their order,
// with those they hid, the same on every device of theirs — and for the
// server's administrator the services never on there.

/** A place of the start screen: a service by its name, or "app:" and an installed app's slug. */
export type StartScreenPlace = { id: string; name: string; hidden: boolean; unread?: number };

/**
 * A service never on here, offered to the server's administrator
 * (internal/app/account_start_screen_offered.go): how many of the places
 * shown stand before it, and the one that comes on with it where that is off
 * too.
 */
export type StartScreenOffered = { id: string; name: string; at: number; needs?: string };

export type StartScreenAnswer = { places: StartScreenPlace[]; offered?: StartScreenOffered[] };

/** A change: the places in the order they are to show, places to hide, places to show again. */
export type StartScreenChange = { order?: readonly string[]; hide?: readonly string[]; show?: readonly string[] };

/** The start screen; `counted` false asks for its places alone, none counting what waits unread there. */
export const readStartScreen = (session: Session, signal?: AbortSignal, counted = true) =>
  request<StartScreenAnswer>(counted ? "/account/start-screen" : "/account/start-screen?unread=false", { signal }, session);

export const changeStartScreen = (session: Session, change: StartScreenChange) =>
  request<StartScreenAnswer>("/account/start-screen", { method: "PATCH", body: JSON.stringify(change) }, session);
