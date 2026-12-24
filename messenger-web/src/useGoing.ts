// Going where an address leads — opened at, a link or a notification
// pressed, the browser's back and forward — and the address following what
// is open.
import { useEffect, useRef, useState } from "react";

import { addressPath, adminPath, canvasPath, homePath, listPath, readAddress, spotNow, toolsPath, useAddress, useNoticeAddress, type Address, type Spot } from "./address";
import type { Conversation } from "./Frame";
import type { useAdmin } from "./admin/useAdmin";
import { broadcast, useLive } from "./liveBus";
import { keptPage, type PageState } from "./Pages";
import type { RawChannel } from "./raw";
import { goIn } from "./phone";
import { askView } from "./list/defaultView";
import { useOwnLinks } from "./useOwnLinks";
import type { useRailTabs } from "./useRailTabs";

/** What the address opened at, until the workspace is read to open it. */
export function useOpening() {
  const at = useRef<Address | null | undefined>(undefined);
  if (at.current === undefined) {
    const read = readAddress(window.location, spotNow());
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
  // Whether a search's results are shown, and showing again the one this tab had.
  searching: boolean;
  searchAgain: () => boolean;
  settle: () => void;
  // Goes by what asks before this hook has run (the tabs).
  go: { current: (address: Address) => void };
}) {
  const { tabs, channels, page, team } = o;
  const { rail } = tabs;
  // An app's address asking to be let in stays the tab's while it is asked: read again, it asks again.
  const [asking, setAsking] = useState("");
  useLive((event) => {
    if (event.type === "allow_ended") setAsking("");
  });
  // Where an address leads: its conversation, the to-dos, or a message in
  // its conversation (a reply's thread open too); one the reader can't see
  // opens the workspace's general channel, as opening with no address does.
  // step says the browser's back or forward leads there, not something pressed in the list beside it.
  function go(address: Address, step = false) {
    // What covers the conversation gives way to where the address leads.
    if (!["none", "shortcut", "section", "allow", "connect"].includes(address.kind)) o.endSearch();
    if (address.kind === "admin") return o.admin.show(address.part, address.place);
    if (address.kind !== "none" && address.kind !== "allow" && address.kind !== "connect") o.admin.show("");
    if (address.kind === "connect") return broadcast({ type: "connect_link", link: window.location.href });
    if (address.kind === "todos") return rail.showTodos();
    if (address.kind === "files") return rail.frame.onFiles();
    // A page comes back over the conversation there was, or the workspace's first.
    if (address.kind === "page") return (rail.atHome(), o.setPage(address.page), o.settle());
    if (address.kind === "dms") return rail.showDms(address.at ? o.placeOf(address.at) : null, address.page);
    if (address.kind === "search" && o.searchAgain()) return o.settle();
    // On a phone, what an address names fills the screen — a conversation, a
    // message, a canvas, a list, a workflow or the apps — its tab's list
    // behind it, a step back.
    if (["conversation", "message", "canvas", "list", "profile"].includes(address.kind) || (address.kind === "tools" && address.open)) goIn();
    // A workflow's link shows what it starts, over what is open — the canvas it was pressed in, if one is.
    if (address.kind === "shortcut") broadcast({ type: "open_workflow", link: address.link, origin: address.origin ?? "", canvas: o.page?.kind === "given" && o.page.view.startsWith("canvas:") ? o.page.view.slice(7) : "" });
    // A shared section's, what adds it, over what is open too.
    if (address.kind === "section") broadcast({ type: "open_shared_section", id: address.id });
    if (address.kind === "allow") {
      if (readAddress(window.location, {}).kind === "allow") setAsking(window.location.pathname + window.location.search);
      broadcast({ type: "allow_app", search: address.search });
    }
    if (address.kind === "tools") {
      rail.frame.onTools();
      tabs.tools.show(address.open, address.log);
      return;
    }
    if (address.kind === "canvas" || address.kind === "list") {
      // Their addresses are among the files.
      rail.frame.onFiles();
      if (address.kind === "list" && address.view) askView(address.id, address.view);
      o.setPage({ kind: "given", view: `${address.kind}:${address.id}`, part: address.kind === "canvas" ? address.section : address.item });
      return;
    }
    // The activity alone, until something in it is opened beside it.
    if (address.kind === "activity") return (rail.showList("activity"), o.settle());
    const id = address.kind === "message" || address.kind === "profile" ? (address.channel ?? "") : address.kind === "conversation" ? address.id : "";
    const place = id ? o.placeOf(id) : null;
    if (place) {
      rail.hideViews();
      // A conversation's own address is Home's; one the activity's list opens stays beside it.
      if (step || tabs.dms.on) rail.atHome();
      o.setPage(null);
      if (address.kind === "message") {
        o.thread(address.thread ?? "");
        o.goTo(address.channel, address.ts);
      } else if (place.id !== o.now()?.id) o.open(place);
      if (address.kind === "profile") broadcast({ type: "open_profile", user: address.user });
      if (address.kind === "conversation" && address.huddle) broadcast({ type: "open_huddle", channel: place.id });
      return;
    }
    const general = o.now() ? undefined : channels.find((channel) => channel.is_general && channel.is_member);
    if (general?.name) o.open({ kind: "channel", id: general.id, name: general.name, members: general.num_members ?? 0 });
    // Beside what is open, or the workspace's first channel.
    if (address.kind === "profile") broadcast({ type: "open_profile", user: address.user });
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
  const kept = keptPage(page);
  const address = () => {
    if (!team) return null;
    if (asking) return asking;
    if (o.admin.part) return adminPath(o.admin.place || team, o.admin.part);
    if (o.searching) return addressPath(team, "search");
    if (tabs.todos.on) return addressPath(team, "todos");
    if (tabs.tools.on) return toolsPath(team, tabs.tools.open);
    if (tabs.activity.on) return addressPath(team, "activity");
    if (page?.kind === "given") return (page.view.startsWith("list:") ? listPath : canvasPath)(team, page.view.slice(page.view.indexOf(":") + 1));
    if (tabs.dms.on) return addressPath(team, "dms");
    if (tabs.files.on) return addressPath(team, "files");
    if (kept) return homePath(team);
    return o.current ? addressPath(team, o.current.id) : null;
  };
  const path = address();
  const beside = path === addressPath(team, "dms") && !kept;
  const spot: Spot = { ...(kept && (path === homePath(team) || path === addressPath(team, "dms")) && { page: kept }), ...(beside && o.current && { at: o.current.id }) };
  useAddress(path, spot, go);
  useNoticeAddress(go);
  useOwnLinks(go);
  return go;
}
