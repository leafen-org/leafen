// Going where an address leads — opened at, a link or a notification
// pressed, the browser's back and forward — and the address following what
// is open.
import { useEffect, useRef } from "react";

import { addressPath, adminPath, canvasPath, listPath, readAddress, toolsPath, useAddress, useNoticeAddress, type Address } from "./address";
import type { Conversation } from "./Frame";
import type { useAdmin } from "./admin/useAdmin";
import { broadcast } from "./liveBus";
import type { PageState } from "./Pages";
import type { RawChannel } from "./raw";
import { goIn } from "./phone";
import { useOwnLinks } from "./useOwnLinks";
import type { useRailTabs } from "./useRailTabs";

/** What the address opened at, until the workspace is read to open it. */
export function useOpening() {
  const at = useRef<Address | null | undefined>(undefined);
  if (at.current === undefined) {
    const read = readAddress(window.location);
    at.current = read.kind === "none" ? null : read;
  }
  return at as { current: Address | null };
}

export function useGoing(o: {
  ready: boolean;
  team: string;
  opening: { current: Address | null };
  channels: RawChannel[];
  tabs: ReturnType<typeof useRailTabs>;
  admin: ReturnType<typeof useAdmin>;
  page: PageState | null;
  setPage: (page: PageState | null) => void;
  current: Conversation | null;
  now: () => Conversation | null;
  placeOf: (id: string) => Conversation | null;
  open: (conversation: Conversation) => void;
  goTo: (channel: string, ts: string) => void;
  // The thread to open once its conversation is at the reply.
  thread: (ts: string) => void;
  endSearch: () => void;
  // Goes by what asks before this hook has run (the tabs).
  go: { current: (address: Address) => void };
}) {
  const { tabs, channels, page, team } = o;
  const { rail } = tabs;
  // Where an address leads: its conversation, the to-dos, or a message in
  // its conversation (a reply's thread open too); one the reader can't see
  // opens the workspace's general channel, as opening with no address does.
  function go(address: Address) {
    // What covers the conversation gives way to where the address leads.
    if (address.kind !== "none" && address.kind !== "shortcut" && address.kind !== "allow" && address.kind !== "connect") o.endSearch();
    if (address.kind === "admin") return o.admin.show(address.part);
    if (address.kind !== "none" && address.kind !== "allow" && address.kind !== "connect") o.admin.show("");
    if (address.kind === "connect") return broadcast({ type: "connect_link", link: window.location.href });
    if (address.kind === "todos") return rail.showTodos();
    // On a phone, what an address names fills the screen — a conversation, a
    // message, a canvas, a list, a workflow or the apps — its tab's list
    // behind it, a step back.
    if (["conversation", "message", "canvas", "list"].includes(address.kind) || (address.kind === "tools" && address.open)) goIn();
    // A workflow's link shows what it starts, over what is open — the canvas it was pressed in, if one is.
    if (address.kind === "shortcut") broadcast({ type: "open_workflow", link: address.link, canvas: o.page?.kind === "given" && o.page.view.startsWith("canvas:") ? o.page.view.slice(7) : "" });
    if (address.kind === "allow") broadcast({ type: "allow_app", search: address.search });
    if (address.kind === "tools") {
      rail.frame.onTools();
      tabs.tools.show(address.open);
      return;
    }
    if (address.kind === "canvas" || address.kind === "list") {
      // As Slack's addresses of them: among the files.
      rail.frame.onFiles();
      o.setPage({ kind: "given", view: `${address.kind}:${address.id}`, part: address.kind === "canvas" ? address.section : address.item });
      return;
    }
    // The activity, with the conversation open beside it (or the general one).
    if (address.kind === "activity") rail.showList("activity");
    const id = address.kind === "message" ? address.channel : address.kind === "conversation" ? address.id : "";
    const place = id ? o.placeOf(id) : null;
    if (place) {
      rail.hideViews();
      o.setPage(null);
      if (address.kind === "message") {
        o.thread(address.thread ?? "");
        o.goTo(address.channel, address.ts);
      } else if (place.id !== o.now()?.id) o.open(place);
      if (address.kind === "conversation" && address.huddle) broadcast({ type: "open_huddle", channel: place.id });
      return;
    }
    if (o.now()) return;
    const general = channels.find((channel) => channel.is_general && channel.is_member);
    if (general?.name) o.open({ kind: "channel", id: general.id, name: general.name, members: general.num_members ?? 0 });
  }
  o.go.current = go;
  // The address opened at, once the workspace is read; then the address
  // follows what is open.
  useEffect(() => {
    if (!o.ready || channels.length === 0 || !o.opening.current) return;
    const at = o.opening.current;
    o.opening.current = null;
    go(at);
  }, [o.ready, channels]);
  const address = () => {
    if (!team) return null;
    if (o.admin.part) return adminPath(team, o.admin.part);
    if (tabs.todos.on) return addressPath(team, "todos");
    if (tabs.tools.on) return toolsPath(team, tabs.tools.open);
    if (tabs.activity.on) return addressPath(team, "activity");
    if (page?.kind === "given") return (page.view.startsWith("list:") ? listPath : canvasPath)(team, page.view.slice(page.view.indexOf(":") + 1));
    return o.current ? addressPath(team, o.current.id) : null;
  };
  useAddress(address(), go);
  useNoticeAddress(go);
  useOwnLinks(go);
  return go;
}
