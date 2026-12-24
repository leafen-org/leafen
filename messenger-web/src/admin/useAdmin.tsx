// The admin pages over the whole client: which is open, opened from the
// workspace's menu or by an address.
import { lazy, Suspense, useMemo, useState } from "react";

import type { Address } from "../address";
import { useLive } from "../liveBus";
import { ScreenBoundary } from "../ScreenBoundary";
import type { Words } from "../words";
import type { AdminPart } from "./AdminPage";
import { ORG_PARTS } from "./parts";

const AdminPage = lazy(() => import("./AdminPage").then((module) => ({ default: module.AdminPage })));

export function useAdmin(o: {
  t: Words;
  language: string;
  workspace: string;
  // What the messenger is called at its top (orgShown): the organization's
  // pages are headed by it.
  owner: string;
  // The reader's own workspace (teamID), the one these pages look after
  // unless they are opened for another of the reader's (places, where the
  // organization has several).
  ws: { teamID: string; places: { id: string; name: string }[] };
  me?: { id: string } | null;
  // The reader as the workspace has them: whether they look after it (one
  // who doesn't sees the analytics alone, where the workspace lets them),
  // and whether they own it.
  self?: { is_admin?: boolean; is_owner?: boolean };
  names: Record<string, string>;
  people: { id: string; name: string }[];
  // The channels the reader is in, of every workspace they are in.
  channels: { id: string; name: string; places?: string[] }[];
  say: (text: string) => void;
  // Goes by what asks before the address's own hook has run.
  go: { current: (address: Address) => void };
}) {
  const [part, setPart] = useState<AdminPart | "">("");
  // The tab a part opens on, where it was asked for one (the rail's admin tools).
  const [tab, setTab] = useState("");
  // The workspace the pages are of, by their own address: one of the reader's,
  // else their own.
  const [chosen, setChosen] = useState("");
  const place = o.ws.places.find((one) => one.id === chosen) ?? null;
  const team = place?.id ?? o.ws.teamID;
  const show = (next: AdminPart | "", at?: string, on = "") => {
    setPart(next);
    setTab(on);
    if (next) setChosen(at ?? "");
  };
  // What the pages are headed by, the tab's title too: the organization's pages
  // by its name, a workspace's by the workspace's.
  const heading = part && !ORG_PARTS.includes(part) ? place?.name ?? o.workspace : o.owner;
  // Its pickers (a guest's channels, an import's) offer that workspace's
  // channels, whichever the sidebar keeps to.
  const channels = useMemo(() => o.channels.filter((one) => !one.places?.length || one.places.includes(team)), [o.channels, team]);
  // Back to the messages: where the reader was, or — the pages opened by
  // their address — where the messenger opens.
  const close = () => {
    setPart("");
    o.go.current({ kind: "none" });
  };
  useLive((event) => {
    if (event.type === "open_admin") show((event.part as AdminPart) ?? "members", event.place ? String(event.place) : undefined, event.tab ? String(event.tab) : "");
    // A profile or a group asked for (the reader's own menu, a member's
    // "프로필 보기") shows beside the messages: the pages give way to it.
    if (part && (event.type === "open_profile" || event.type === "open_usergroup")) close();
    if (event.type === "open_tools") o.go.current({ kind: "tools", open: String(event.open ?? "") || undefined, log: event.log === true });
  });
  // Its code not coming, or a fault in it, is said in its place, with the way back to the messages.
  const page = part ? (
    <ScreenBoundary t={o.t} onClose={close}>
      <Suspense fallback={<div aria-busy="true" />}>
        <AdminPage
          t={o.t}
          language={o.language}
          workspace={place?.name ?? o.workspace}
          place={team}
          heading={heading}
          me={o.me?.id ?? ""}
          admin={Boolean(o.self?.is_admin)}
          several={o.ws.places.length > 1}
          owner={Boolean(o.self?.is_owner)}
          names={o.names}
          people={o.people}
          channels={channels}
          say={o.say}
          part={part}
          tab={tab}
          onPart={(next) => show(next, chosen)}
          onClose={close}
          onChannel={(id) => (setPart(""), o.go.current({ kind: "conversation", id }))}
          onApps={() => (setPart(""), o.go.current({ kind: "tools", open: "apps" }))}
        />
      </Suspense>
    </ScreenBoundary>
  ) : undefined;
  return { part, place: place?.id ?? "", page, show, heading };
}
