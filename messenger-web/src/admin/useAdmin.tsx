// The admin pages over the whole client: which is open, opened from the
// workspace's menu or by an address.
import { lazy, Suspense, useMemo, useState } from "react";

import type { Address } from "../address";
import { useLive } from "../liveBus";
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
  // The reader's own workspace, the one these pages look after.
  team: string;
  me?: { id: string } | null;
  // Whether the reader looks after the workspace; one who doesn't sees the
  // analytics alone, where the workspace lets them.
  admin: boolean;
  names: Record<string, string>;
  people: { id: string; name: string }[];
  // The channels the reader is in, of every workspace they are in.
  channels: { id: string; name: string; places?: string[] }[];
  say: (text: string) => void;
  // Goes by what asks before the address's own hook has run.
  go: { current: (address: Address) => void };
}) {
  const [part, setPart] = useState<AdminPart | "">("");
  // What the pages are headed by, the tab's title too, as Slack's: the
  // organization's pages by its name, a workspace's by the workspace's.
  const heading = part && !ORG_PARTS.includes(part) ? o.workspace : o.owner;
  // Its pickers (a guest's channels, an import's) offer that workspace's
  // channels, whichever the sidebar keeps to, as Slack's workspace admin
  // lists that workspace's.
  const channels = useMemo(() => o.channels.filter((one) => !one.places?.length || one.places.includes(o.team)), [o.channels, o.team]);
  // Back to the messages: where the reader was, or — the pages opened by
  // their address — where the messenger opens.
  const close = () => {
    setPart("");
    o.go.current({ kind: "none" });
  };
  useLive((event) => {
    if (event.type === "open_admin") setPart((event.part as AdminPart) ?? "members");
    // A profile or a group asked for (the reader's own menu, a member's
    // "프로필 보기") shows beside the messages, as Slack's app shows it: the
    // pages give way to it.
    if (part && (event.type === "open_profile" || event.type === "open_usergroup")) close();
    if (event.type === "open_tools") o.go.current({ kind: "tools", open: String(event.open ?? "") || undefined });
  });
  const page = part ? (
    <Suspense fallback={<div aria-busy="true" />}>
      <AdminPage
        t={o.t}
        language={o.language}
        workspace={o.workspace}
        heading={heading}
        me={o.me?.id ?? ""}
        admin={o.admin}
        names={o.names}
        people={o.people}
        channels={channels}
        say={o.say}
        part={part}
        onPart={setPart}
        onClose={close}
        onChannel={(id) => (setPart(""), o.go.current({ kind: "conversation", id }))}
        onApps={() => (setPart(""), o.go.current({ kind: "tools", open: "apps" }))}
      />
    </Suspense>
  ) : undefined;
  return { part, page, show: setPart, heading };
}
