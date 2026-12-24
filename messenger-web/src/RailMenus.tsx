// The small menus at the frame's corners: what can be made new, the places
// opened lately, and the workspace.
import { useContext, useEffect, useRef, useState, type ReactNode } from "react";

import { acted } from "./act";
import { MarkOf } from "./channelMark";
import * as I from "./icons";
import { emptyList } from "./list/templates";
import { useChannelMaking, useFrontline, useGuest } from "./guest";
import { HuddleStartPicker, type HuddlePlaces } from "./huddle/HuddlesTop";
import { KitPlaceContext } from "./kit/screen";
import { broadcast, useLive } from "./liveBus";
import { InParts, MenuLineBetween } from "./MenuParts";
import { focusFirstItem } from "./menuKeys";
import { MAKES } from "./menuOrder";
import { useNameRules } from "./quick";
import { readRecent, type Recent } from "./QuickSearch";
import { WorkspaceIcon } from "./ui";
import { WorkspaceAdd } from "./WorkspaceAdd";
import { Beside, Under } from "./Under";
import type { Word, Words } from "./words";

/** What "+" makes: a message or a call; a channel or someone's invitation; a
 * canvas, a list or a workflow. */
export function NewMenu({ t, sidebar, me }: { t: Words; sidebar: HuddlePlaces; me: string }) {
  const [open, setOpen] = useState(false);
  const [huddling, setHuddling] = useState(false);
  // A list is made where the workspace lets its members make them.
  const listsMade = useNameRules().listsMade;
  // A guest makes no workflow, invites nobody, and makes a private channel at
  // most; a frontline member makes no channel, huddle, canvas, list or
  // workflow (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const making = useChannelMaking();
  const make = async (method: string, kind: "canvas" | "list", args: Record<string, string> = {}) => {
    const answer = await acted(method, args);
    // A canvas or a list made here opens among the Files.
    if (answer.ok) broadcast({ type: `open_${kind}`, file: String(answer.canvas_id ?? answer.list_id), among: "files" });
  };
  const row = (word: Word, help: Word, icon: ReactNode, run: () => void) => (
    <button type="button" role="menuitem" className="m-make" onClick={() => (setOpen(false), run())}>
      {icon}
      <span>{t(word)}<small className="m-dim">{t(help)}</small></span>
    </button>
  );
  const makes = {
    message: row("makeMessage", "makeMessageHelp", <I.Compose size={18} />, () => broadcast({ type: "open_compose" })),
    huddle: !frontline && row("huddle", "makeHuddleHelp", <I.Headphones size={18} />, () => setHuddling(true)),
    channel: making && row("makeChannel", "makeChannelHelp", <I.Hash size={18} />, () => broadcast({ type: "new_channel" })),
    invite: !guest && (
      <button type="button" role="menuitem" onClick={() => (setOpen(false), broadcast({ type: "open_invite" }))}><I.PersonPlus size={18} /> <span>{t("makeInvite")}</span></button>
    ),
    canvas: !frontline && row("makeCanvas", "makeCanvasHelp", <I.Canvas size={18} />, () => void make("canvases.create", "canvas")),
    list: listsMade && !frontline && row("makeList", "makeListHelp", <I.ListTable size={18} />, () => void make("slackLists.create", "list", emptyList(t))),
    workflow: !guest && !frontline && row("makeWorkflow", "makeWorkflowHelp", <I.Workflow size={18} />, () => broadcast({ type: "open_tools", open: "" })),
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-rail-round" aria-label={t("makeNew")} title={t("makeNew")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Plus size={18} /></button>
      {open && (
        <Beside label={t("makeNew")} onClose={() => setOpen(false)}>
          <div className="m-menu-title">{t("makeNew")}</div>
          <InParts list={MAKES} shown={makes} between={<MenuLineBetween />} />
        </Beside>
      )}
      {huddling && <HuddleStartPicker t={t} sidebar={sidebar} me={me} onClose={() => setHuddling(false)} />}
    </span>
  );
}

/** The places opened lately, the latest first. */
export function RecentMenu({ t }: { t: Words }) {
  const place = useContext(KitPlaceContext);
  const [open, setOpen] = useState(false);
  const words = (one: Recent): [string, ReactNode] => {
    if (one.kind === "page") return [t(({ compose: "newMessage", outbox: "draftsSent", directory: "directories", threads: "threads", huddles: "huddles", unreads: "unreads", saved: "saved", sessions: "agentSessions" } as const)[one.page]), <I.Clock size={16} />];
    const channel = place?.channels.find((each) => each.id === one.id);
    return channel ? [channel.name, <MarkOf id={channel.id} size={16} />] : [place?.names[one.id] ?? "", <I.Person size={16} />];
  };
  const rows = open ? readRecent().map((one) => [one, ...words(one)] as const).filter(([, name]) => name) : [];
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("history")} title={t("history")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.History size={18} /></button>
      {open && (
        <Under label={t("history")} onClose={() => setOpen(false)}>
          <div className="m-menu-group">{t("recentPlaces")}</div>
          {rows.map(([one, name, icon], at) => (
            <button key={at} type="button" role="menuitem" onClick={() => (setOpen(false), broadcast({ type: "open_recent", place: one }))}>{icon} <span>{name}</span></button>
          ))}
          {rows.length === 0 && <p className="m-menu-note">{t("recentNone")}</p>}
        </Under>
      )}
    </span>
  );
}

/** The workspace's mark, the switcher: the workspace one is in — the organization, the server,
 * while one is in more than one of its workspaces — and at its foot "+ 워크스페이스 추가", the ways
 * to another (WorkspaceAdd.tsx), opened from here or by the preferences' "내 워크스페이스 찾기". */
export function WorkspaceMark({ t, workspace }: { t: Words; workspace: string }) {
  const [open, setOpen] = useState(false);
  const [adding, setAdding] = useState(false);
  useLive((event) => {
    if (event.type === "open_workspace_add") setAdding(true);
    else if (event.type === "open_workspace_mark") (setOpen(true), setKeyed(true));
  });
  // Opened by its key, its first row takes the focus.
  const [keyed, setKeyed] = useState(false);
  const holder = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open || !keyed) return;
    setKeyed(false);
    focusFirstItem(holder.current?.querySelector('[role="menu"]'));
  }, [open, keyed]);
  return (
    <span className="m-menu-holder m-workspace-holder" ref={holder}>
      <button type="button" className="m-workspace-icon" aria-label={t("switchWorkspace", { workspace })} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><WorkspaceIcon workspace={workspace} /></button>
      {open && (
        <Under role="menu" label={t("switchWorkspace", { workspace })} onClose={() => setOpen(false)}>
          <button type="button" role="menuitemradio" aria-checked="true" className="m-switch-current" onClick={() => setOpen(false)}>
            <strong>{workspace}</strong>
            <small>{window.location.host}</small>
          </button>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" className="m-switch-add" onClick={() => (setOpen(false), setAdding(true))}>
            <span className="m-switch-plus" aria-hidden="true"><I.Plus size={20} /></span>
            <span>{t("addWorkspace")}</span>
          </button>
        </Under>
      )}
      {adding && <WorkspaceAdd t={t} org={workspace} onClose={() => setAdding(false)} />}
    </span>
  );
}
