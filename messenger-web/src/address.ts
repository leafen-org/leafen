// The messenger's address: /messenger/client/<team>/<conversation> while a
// conversation is open (/messenger/client/<team>/to-dos on the to-dos, …/dms,
// …/unified-files, …/search on a search's results; a page in the conversation's
// place — the threads, the directory — at the workspace's own), kept as the
// reader moves so the browser's back and forward go through what they opened,
// and what an address alone doesn't say (Spot) with it, which a reload comes
// back to; and a message's link, /messenger/archives/<channel>/p<its time
// without the dot> (a reply with ?thread_ts=…), opening its conversation at it,
// its thread too for a reply; a channel's link (/messenger/archives/<channel>)
// the channel; a person's (/messenger/team/<person>, or after a conversation's
// own address …/user_profile/<person>) their profile.
import { linkOrigin } from "@leafen/shared-web/serverOrigin";
import { useEffect, useRef } from "react";

import type { AdminPart } from "./admin/AdminPage";
import { ORG_ANALYTICS } from "./admin/parts";
import { keptPage, type PageState } from "./Pages";
import { backAtList, keepAddress } from "./phone";

export type Address =
  | { kind: "conversation"; id: string; huddle?: boolean }
  | { kind: "todos" }
  | { kind: "activity" }
  | { kind: "files" }
  // A page in the conversation's place, and the DMs with the one open beside them.
  | { kind: "page"; page: PageState }
  | { kind: "dms"; at?: string; page?: PageState }
  | { kind: "search" }
  | { kind: "message"; channel: string; ts: string; thread?: string }
  // Someone's profile, beside the conversation it names, if one.
  | { kind: "profile"; user: string; channel?: string }
  | { kind: "canvas"; id: string; section?: string; origin?: string }
  | { kind: "list"; id: string; item?: string; view?: string; origin?: string }
  // The workflows or the apps, one of them open: a workflow (Wf…), "apps",
  // or an app (A…).
  // log: what the workflow did, in place of its builder.
  | { kind: "tools"; open?: string; log?: boolean }
  // Looking after a workspace: one of its pages, of the workspace its
  // address names (place).
  | { kind: "admin"; part: AdminPart; place?: string }
  // An app asking to be installed, by the address its own site sends to.
  | { kind: "allow"; search: string }
  | { kind: "connect" }
  // A workflow's link; one of another server's, by its origin there.
  | { kind: "shortcut"; link: string; origin?: string }
  // A section of someone's sidebar, shared.
  | { kind: "section"; id: string }
  | { kind: "none" };

/** What the browser's history keeps of a step beside its address: the page
 * open, and the conversation beside the DMs. */
export type Spot = { page?: PageState; at?: string };
/** The spot of the step the browser is at now. */
export const spotNow = (): Spot => (window.history.state as Spot | null) ?? {};

const PREFIX = "/messenger/";
const ADMIN: AdminPart[] = ["workspaces", "members", "groups", "invites", "profiles", "rules", "about", "thisWorkspace", "customize", "channels", "apps", "holds", "dlp", "barriers", "slack", "import", "export", "logs",
  "analytics", "analyticsMembers", "analyticsChannels", "advisor", "security", "accessLogs", "deleteWorkspace", "transferOwnership", "connections", "accountTypes", ...ORG_ANALYTICS];

/** An admin page's address. */
export const adminPath = (team: string, part: AdminPart) => `${PREFIX}client/${encodeURIComponent(team)}/admin/${part}`;

/** What an address names, with what its step keeps beside it. */
export function readAddress(where: { pathname: string; search: string; hash?: string }, spot: Spot = {}): Address {
  const parts = where.pathname.startsWith(PREFIX) ? where.pathname.slice(PREFIX.length).split("/").filter(Boolean) : [];
  if (parts[0] === "client" && parts.length === 2 && keptPage(spot.page ?? null)) return { kind: "page", page: spot.page! };
  if (parts[0] === "client" && parts.length >= 3) {
    if (parts[2] === "dms") return { kind: "dms", at: spot.at, page: keptPage(spot.page ?? null) };
    if (parts[2] === "unified-files") return { kind: "files" };
    if (parts[2] === "activity" || parts[2] === "activity-inbox") return { kind: "activity" };
    if (parts[2] === "search") return { kind: "search" };
    // The workflows, one in its builder: …/platform/workflow/Wf…; the apps,
    // one set up: …/platform/apps/A….
    if (parts[2] === "platform") return { kind: "tools", open: parts[3] === "workflow" ? parts[4] : parts[3] === "apps" ? (parts[4] ?? "apps") : undefined };
    // A profile's: beside a conversation, or as links copied before were written.
    if (parts[3] === "user_profile" && parts[4]) return { kind: "profile", user: decodeURIComponent(parts[4]), channel: decodeURIComponent(parts[2]) };
    if ((parts[2] === "user" || parts[2] === "user_profile") && parts[3]) return { kind: "profile", user: decodeURIComponent(parts[3]) };
    if (parts[2] === "admin") return { kind: "admin", part: ADMIN.find((part) => part === parts[3]) ?? "members", place: decodeURIComponent(parts[1]) };
    return parts[2] === "to-dos" ? { kind: "todos" } : { kind: "conversation", id: decodeURIComponent(parts[2]) };
  }
  // A canvas's link: /messenger/docs/<team>/<canvas>, a section's after #.
  if (parts[0] === "docs" && parts[2]) return { kind: "canvas", id: decodeURIComponent(parts[2]), section: where.hash?.slice(1) || undefined };
  // A list's link: /messenger/lists/<team>/<list>, an item's or a view's named in it.
  if (parts[0] === "lists" && parts[2]) return { kind: "list", id: decodeURIComponent(parts[2]), item: new URLSearchParams(where.search).get("record_id") ?? undefined,
    view: new URLSearchParams(where.search).get("view_id") ?? undefined };
  // An app's install, and a sign-in to one (OpenID), ask the person on the same
  // page.
  if (parts.join("/") === "oauth/v2/authorize" || parts.join("/") === "openid/connect/authorize") return { kind: "allow", search: where.search };
  // A person-scopes-only app's (the Web API's v2_user, as an MCP server's clients ask): its scope is the
  // person's.
  if (parts.join("/") === "oauth/v2_user/authorize") {
    const asked = new URLSearchParams(where.search);
    asked.set("user_scope", asked.get("scope") ?? "");
    asked.delete("scope");
    return { kind: "allow", search: "?" + asked.toString() };
  }
  // Another server's person opening an invitation's link here: how to take it.
  if (parts[0] === "connect" && parts[1]) return { kind: "connect" };
  // A workflow's link: what starts it.
  if (parts[0] === "shortcuts" && parts[1]) return { kind: "shortcut", link: decodeURIComponent(parts[1]) };
  // A person's own link: their profile.
  if (parts[0] === "team" && parts[1]) return { kind: "profile", user: decodeURIComponent(parts[1]) };
  // A shared section's link: adding it to the reader's own.
  if (parts[0] === "channel-section" && parts[1]) return { kind: "section", id: decodeURIComponent(parts[1]) };
  // An app's own page, as the Slack CLI names it after a deploy: /messenger/apps/A….
  if (parts[0] === "apps" && parts[1] && !parts[2]) return { kind: "tools", open: decodeURIComponent(parts[1]) };
  // A huddle's link: its conversation, and the window before joining.
  if (parts[0] === "huddle" && parts[1]) return { kind: "conversation", id: decodeURIComponent(parts[1]), huddle: true };
  // A channel's own link: the channel.
  if (parts[0] === "archives" && parts[1] && !parts[2]) return { kind: "conversation", id: decodeURIComponent(parts[1]) };
  const time = parts[2]?.match(/^p(\d{10})(\d{6})$/);
  if (parts[0] === "archives" && parts[1] && time) {
    const thread = new URLSearchParams(where.search).get("thread_ts") ?? undefined;
    return { kind: "message", channel: decodeURIComponent(parts[1]), ts: `${time[1]}.${time[2]}`, thread: thread || undefined };
  }
  return { kind: "none" };
}

/** What a link names, where it is this server's: at the address the page is
 * open at, or at the one its links are copied with. */
export function ownAddress(link: string): Address {
  try {
    const url = new URL(link);
    if (url.origin === window.location.origin || url.origin === linkOrigin()) return readAddress(url);
    // A link of another server's: one connected with this one starts its
    // workflow here, for the reader, and shows its canvas or list here.
    const at = readAddress(url);
    return (at.kind === "shortcut" || at.kind === "canvas" || at.kind === "list") && url.protocol.startsWith("http") ? { ...at, origin: url.origin } : { kind: "none" };
  } catch {
    return { kind: "none" };
  }
}

/** Hears where a pressed notification leads, from the service worker: the
 * open tab goes there as by a link, nothing in its boxes lost. */
export function useNoticeAddress(go: (address: Address) => void) {
  const goRef = useRef(go);
  goRef.current = go;
  useEffect(() => {
    const worker = navigator.serviceWorker as ServiceWorkerContainer | undefined;
    if (!worker) return;
    const heard = (event: MessageEvent) => {
      const said = event.data as { type?: string; url?: string } | null;
      if (said?.type !== "leafen-open" || !said.url) return;
      event.ports[0]?.postMessage("going");
      goRef.current(readAddress(new URL(said.url, window.location.origin)));
    };
    worker.addEventListener("message", heard);
    return () => worker.removeEventListener("message", heard);
  }, []);
}

/** The workspace the address is of (…/client/<team>/…), "" for none. */
export function teamHere(): string {
  const parts = window.location.pathname.startsWith(PREFIX) ? window.location.pathname.slice(PREFIX.length).split("/").filter(Boolean) : [];
  return parts[0] === "client" && parts[1] ? decodeURIComponent(parts[1]) : "";
}

/** The workspace's own address: a page's in the conversation's place. */
export const homePath = (team: string) => `${PREFIX}client/${encodeURIComponent(team)}`;

/** Where a conversation, the to-dos, the activity, the DMs, the files or a search is in the address. */
export function addressPath(team: string, place: "todos" | "activity" | "dms" | "files" | "search" | string): string {
  return `${PREFIX}client/${encodeURIComponent(team)}/${place === "todos" ? "to-dos" : place === "files" ? "unified-files" : encodeURIComponent(place)}`;
}

/** The workflows' address, one's in its builder, or the apps'. */
export function toolsPath(team: string, open = ""): string {
  const part = open === "" ? "" : open === "apps" ? "/apps" : `/${open.startsWith("A") ? "apps" : "workflow"}/${encodeURIComponent(open)}`;
  return `${PREFIX}client/${encodeURIComponent(team)}/platform${part}`;
}

/** A person's profile as a link, at the address links are copied with. */
export const profileLink = (id: string) => `${linkOrigin()}${PREFIX}team/${encodeURIComponent(id)}`;

/** A canvas's address, a section's with it. */
export function canvasPath(team: string, id: string, section?: string): string {
  return `${PREFIX}docs/${encodeURIComponent(team)}/${encodeURIComponent(id)}${section ? `#${encodeURIComponent(section)}` : ""}`;
}

/** A list's address, an item's with it. */
export function listPath(team: string, id: string, item?: string): string {
  return `${PREFIX}lists/${encodeURIComponent(team)}/${encodeURIComponent(id)}${item ? `?record_id=${encodeURIComponent(item)}` : ""}`;
}

/**
 * Keeps the address with what is open (path, null for nothing yet, and its
 * spot): each move a step of the browser's history, the first in place of the
 * address it opened at (a message's link becomes its conversation's); the
 * browser's back and forward go where the step names (go) — the address is
 * then already what opens, so nothing is added.
 */
export function useAddress(path: string | null, spot: Spot, go: (address: Address, step: boolean) => void) {
  const first = useRef(true);
  const goRef = useRef(go);
  goRef.current = go;
  const shown = useRef<{ key: string; path: string; spot: Spot }>({ key: "", path: "", spot: {} });
  // A page is one place whatever part of it shows (the directory's tabs).
  const keyOf = (at: string, kept: Spot) => [at, kept.page?.kind, kept.at].join(" ");
  const key = path && keyOf(path, spot);
  useEffect(() => {
    if (!path || !key) return;
    shown.current = { key, path, spot };
    if (key !== keyOf(window.location.pathname, spotNow())) keepAddress(path, first.current, spot);
    first.current = false;
  }, [key]);
  useEffect(() => {
    if (path && key === shown.current.key && spot.page) keepAddress(path, true, (shown.current.spot = spot));
  }, [JSON.stringify(spot)]);
  useEffect(() => {
    const back = () => {
      // A phone's step back to its list, or from what covers a conversation:
      // what is open stays as it is behind it, the address with it.
      if (keyOf(window.location.pathname, spotNow()) === shown.current.key) return;
      if (backAtList() && shown.current.path) window.history.replaceState(shown.current.spot, "", shown.current.path);
      else goRef.current(readAddress(window.location, spotNow()), true);
    };
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);
}
