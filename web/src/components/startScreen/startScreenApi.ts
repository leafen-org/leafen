import { request } from "@/apiTransport";
import type { Session } from "@/types";

// A person's own start screen as the server keeps it
// (internal/app/account_start_screen.go): its places now, in their order,
// with those they hid, the same on every device of theirs — and for the
// server's administrator the app it offers to install.

/** A place of the start screen: a service by its name, or "app:" and an installed app's slug. */
export type StartScreenPlace = { id: string; name: string; hidden: boolean; unread?: number };

/**
 * The app offered to the server's administrator, not installed yet
 * (internal/app/account_start_screen_featured.go): its id and the catalog it
 * installs from, its name by language, its version and its icon.
 */
export type StartScreenFeatured = { app: string; catalog: string; name: Record<string, string>; version: string; iconUrl: string };

export type StartScreenAnswer = { places: StartScreenPlace[]; featured?: StartScreenFeatured };

/** A change: the places in the order they are to show, places to hide, places to show again, the app offered set aside by its id. */
export type StartScreenChange = { order?: readonly string[]; hide?: readonly string[]; show?: readonly string[]; setAside?: string };

/** The start screen; `counted` false asks for its places alone, none counting what waits unread there. */
export const readStartScreen = (session: Session, signal?: AbortSignal, counted = true) =>
  request<StartScreenAnswer>(counted ? "/account/start-screen" : "/account/start-screen?unread=false", { signal }, session);

export const changeStartScreen = (session: Session, change: StartScreenChange) =>
  request<StartScreenAnswer>("/account/start-screen", { method: "PATCH", body: JSON.stringify(change) }, session);
