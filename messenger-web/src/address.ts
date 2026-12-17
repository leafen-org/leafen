// The messenger's address, as Slack's: /messenger/client/<team>/<conversation>
// while a conversation is open (/messenger/client/<team>/to-dos on the
// to-dos), kept as the reader moves so the browser's back and forward go
// through what they opened; and a message's link,
// /messenger/archives/<channel>/p<its time without the dot> (a reply with
// ?thread_ts=…), opening its conversation at it, its thread too for a reply;
// a channel's link (/messenger/archives/<channel>) the channel.
import { linkOrigin } from "@leafen/shared-web/serverOrigin";
import { useEffect, useRef } from "react";

import type { AdminPart } from "./admin/AdminPage";
import { backAtList, keepAddress } from "./phone";

export type Address =
  | { kind: "conversation"; id: string; huddle?: boolean }
  | { kind: "todos" }
  | { kind: "activity" }
  | { kind: "message"; channel: string; ts: string; thread?: string }
  | { kind: "canvas"; id: string; section?: string }
  | { kind: "list"; id: string; item?: string }
  // The workflows or the apps, one of them open: a workflow (Wf…), "apps",
  // or an app (A…).
  | { kind: "tools"; open?: string }
  // Looking after the workspace: one of its pages.
  | { kind: "admin"; part: AdminPart }
  // An app asking to be installed, by the address its own site sends to.
  | { kind: "allow"; search: string }
  | { kind: "connect" }
  | { kind: "shortcut"; link: string }
  | { kind: "none" };

const PREFIX = "/messenger/";
const ADMIN: AdminPart[] = ["workspaces", "members", "invites", "profiles", "rules", "about", "customize", "channels", "apps", "holds", "dlp", "barriers", "slack", "import", "export", "logs",
  "analytics", "analyticsMembers", "analyticsChannels", "security", "accessLogs", "deleteWorkspace", "connections", "accountTypes"];

/** An admin page's address. */
export const adminPath = (team: string, part: AdminPart) => `${PREFIX}client/${encodeURIComponent(team)}/admin/${part}`;

/** What an address names. */
export function readAddress(where: { pathname: string; search: string; hash?: string }): Address {
  const parts = where.pathname.startsWith(PREFIX) ? where.pathname.slice(PREFIX.length).split("/").filter(Boolean) : [];
  if (parts[0] === "client" && parts.length >= 3) {
    if (parts[2] === "activity" || parts[2] === "activity-inbox") return { kind: "activity" };
    // The workflows, one in its builder: …/platform/workflow/Wf…; the apps,
    // one set up: …/platform/apps/A….
    if (parts[2] === "platform") return { kind: "tools", open: parts[3] === "workflow" ? parts[4] : parts[3] === "apps" ? (parts[4] ?? "apps") : undefined };
    if (parts[2] === "admin") return { kind: "admin", part: ADMIN.find((part) => part === parts[3]) ?? "members" };
    return parts[2] === "to-dos" ? { kind: "todos" } : { kind: "conversation", id: decodeURIComponent(parts[2]) };
  }
  // A canvas's link: /messenger/docs/<team>/<canvas>, a section's after #.
  if (parts[0] === "docs" && parts[2]) return { kind: "canvas", id: decodeURIComponent(parts[2]), section: where.hash?.slice(1) || undefined };
  // A list's link: /messenger/lists/<team>/<list>, an item's named in it.
  if (parts[0] === "lists" && parts[2]) return { kind: "list", id: decodeURIComponent(parts[2]), item: new URLSearchParams(where.search).get("record_id") ?? undefined };
  // An app's install, and Sign in with Slack's, ask the person on the same page.
  if (parts.join("/") === "oauth/v2/authorize" || parts.join("/") === "openid/connect/authorize") return { kind: "allow", search: where.search };
  // A person-scopes-only app's (Slack's v2_user, as its MCP server's clients ask): its scope is the person's.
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
    return url.origin === window.location.origin || url.origin === linkOrigin() ? readAddress(url) : { kind: "none" };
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

/** Where a conversation, the to-dos or the activity is in the address. */
export function addressPath(team: string, place: "todos" | "activity" | string): string {
  return `${PREFIX}client/${encodeURIComponent(team)}/${place === "todos" ? "to-dos" : encodeURIComponent(place)}`;
}

/** The workflows' address, one's in its builder, or the apps'. */
export function toolsPath(team: string, open = ""): string {
  const part = open === "" ? "" : open === "apps" ? "/apps" : `/${open.startsWith("A") ? "apps" : "workflow"}/${encodeURIComponent(open)}`;
  return `${PREFIX}client/${encodeURIComponent(team)}/platform${part}`;
}

/** A canvas's address, a section's with it. */
export function canvasPath(team: string, id: string, section?: string): string {
  return `${PREFIX}docs/${encodeURIComponent(team)}/${encodeURIComponent(id)}${section ? `#${encodeURIComponent(section)}` : ""}`;
}

/** A list's address, an item's with it. */
export function listPath(team: string, id: string, item?: string): string {
  return `${PREFIX}lists/${encodeURIComponent(team)}/${encodeURIComponent(id)}${item ? `?record_id=${encodeURIComponent(item)}` : ""}`;
}

/**
 * Keeps the address with what is open (path, null for nothing yet): each
 * move a step of the browser's history, the first in place of the address
 * it opened at (a message's link becomes its conversation's); the browser's
 * back and forward go where the step names (go) — the address is then
 * already what opens, so nothing is added.
 */
export function useAddress(path: string | null, go: (address: Address) => void) {
  const first = useRef(true);
  const goRef = useRef(go);
  goRef.current = go;
  const shown = useRef("");
  useEffect(() => {
    if (!path) return;
    shown.current = path;
    if (path !== window.location.pathname) {
      keepAddress(path, first.current);
    }
    first.current = false;
  }, [path]);
  useEffect(() => {
    const back = () => {
      // A phone's step back to its list, or from what covers a conversation:
      // what is open stays as it is behind it, the address with it.
      if (window.location.pathname === shown.current) return;
      if (backAtList() && shown.current) window.history.replaceState(null, "", shown.current);
      else goRef.current(readAddress(window.location));
    };
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);
}
