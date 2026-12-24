// The head of an agent's code channel: its box, which moves it to a section of
// the sidebar, its name — a pencil after it while the pointer is there, to
// rename it — and, at the end, the message it was made from, who and which
// apps are in it, how the reader hears of it, and its ⋮, where the call and
// the search of it are. Its tabs stand under it once its agent sets some.
import { useState, type MouseEvent } from "react";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { AT, ChannelMark, channelText, useChannelLocked } from "./channelMark";
import type { CodeChannelInfo } from "./CodeChannel";
import { CodeRename } from "./CodeRename";
import { ConversationTabs } from "./ConversationTabs";
import type { Conversation, FrameProps } from "./Frame";
import { useFrontline, useGuest } from "./guest";
import { ChannelMenu, MoveButton, type MovePlaces } from "./HeaderMenus";
import { CallNow } from "./huddle/HuddleBits";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { NotifyMenu, notifyChosen } from "./NotifyMenu";
import { PhoneBack } from "./PhoneBack";
import { openInSplit, useSplitOffered } from "./splitView";
import { IconButton } from "./ui";
import type { Words } from "./words";

export function CodeHeader(props: {
  t: Words;
  current: Conversation & { kind: "channel" };
  view: FrameProps["view"];
  pins: number;
  onView?: FrameProps["onView"];
  onDetails?: FrameProps["onDetails"];
  onClose?: () => void;
  membersLabel: string;
  apps: number;
  starred: boolean;
  onStar?: FrameProps["onStar"];
  onCopy?: FrameProps["onCopy"];
  onLeave?: FrameProps["onLeave"];
  onTitleMenu?: (event: MouseEvent<HTMLElement>) => void;
  move?: MovePlaces;
  notify?: FrameProps["notify"];
  names: Record<string, string>;
  info: CodeChannelInfo | null;
  mayPost?: boolean;
  narrow?: boolean;
}) {
  const { t, current } = props;
  const { id, name } = current;
  const locked = useChannelLocked(id);
  const offered = useSplitOffered();
  const guest = useGuest(), frontline = useFrontline();
  const [renaming, setRenaming] = useState(false);
  const outside = current.member === false, archived = Boolean(current.archived);
  const box = <I.Code size={20} />;
  const count = current.members - props.apps;
  const origin = props.info?.origin_link;
  return (
    <>
      <div className="m-header m-code-head" role="toolbar" aria-label={t("toolsHead")} data-view-head="">
        <PhoneBack t={t} />
        {!outside && !archived && props.onStar
          ? <MoveButton t={t} className="m-code-box" starred={props.starred} onStar={props.onStar} move={props.move}>{box}</MoveButton>
          : <span className="m-code-box" aria-hidden="true">{box}</span>}
        <span className="m-code-title">
          <button type="button" className="m-title" onContextMenu={props.onTitleMenu} title={name} aria-label={channelText(t("channelDetails", { channel: AT }), name, locked)}
            onClick={() => props.onDetails?.("about")}>
            <ChannelMark locked={locked} size={18} />
            <span className="m-title-name">{name}</span>
          </button>
          {!outside && !archived && (
            <button type="button" className="m-icon-button m-code-pencil" aria-label={t("codeRename")} title={t("codeRename")} onClick={() => setRenaming(true)}><I.Edit size={16} /></button>
          )}
        </span>
        <div className="m-header-end">
          {!outside && !archived && <CallNow t={t} channel={id} onCopy={props.onCopy} />}
          {origin && (
            <IconButton label={t("codeOriginGo")} onClick={() => broadcast({ type: "open_message", channel: origin.channel_id, ts: origin.ts })}><I.ToChannel size={18} /></IconButton>
          )}
          {!archived && (
            <button type="button" className="m-members" aria-label={props.membersLabel} onClick={() => props.onDetails?.("members")}><I.Person size={16} />{count}</button>
          )}
          {!archived && props.apps > 0 && (
            <button type="button" className="m-members" aria-label={t("appsInChannel", { count: props.apps })} title={t("appsInChannel", { count: props.apps })} onClick={() => props.onDetails?.("apps")}>
              <I.Apps size={16} />{props.apps}
            </button>
          )}
          {props.notify && !outside && !props.narrow && (
            <NotifyMenu t={t} of={current} pref={props.notify.prefs[id]} global={props.notify.global} onSet={(how, value, until) => props.notify?.set(id, how, value, until)} />
          )}
          {props.onStar && (!outside || archived) ? (
            <ChannelMenu
              t={t}
              starred={props.starred}
              onStar={props.onStar}
              onDetails={() => props.onDetails?.("about")}
              onSettings={() => props.onDetails?.("settings")}
              onTemplate={!archived && !guest && !frontline && !props.narrow && props.mayPost !== false ? () => broadcast({ type: "open_channel_templates", channel: id }) : undefined}
              onWorkflow={!guest && !frontline && !props.narrow ? () => broadcast({ type: "open_workflow_add", channel: id }) : undefined}
              onCopyName={() => props.onCopy?.(name, t("nameCopied"))}
              onCopyLink={() => props.onCopy?.(`${linkOrigin()}/messenger/archives/${id}`, t("linkCopied"))}
              onCall={!archived && !frontline && props.mayPost !== false
                ? { begin: () => broadcast({ type: "open_huddle", channel: id }), copy: () => props.onCopy?.(`${linkOrigin()}/messenger/huddle/${id}`, t("linkCopied")) } : undefined}
              onLeave={!outside && !frontline ? props.onLeave : undefined}
              archived={archived}
              move={props.move}
              notify={props.narrow && props.notify
                ? { of: current, chosen: notifyChosen(props.notify.prefs[id], props.notify.global), onSet: (how, value, until) => props.notify?.set(id, how, value, until) } : undefined}
              onSearch={() => broadcast({ type: "open_search", words: `in:#${name} ` })}
              narrow
              onSplit={props.narrow || !offered ? undefined : () => openInSplit({ kind: "place", place: current })}
            />
          ) : (
            <IconButton label={t("channelActions")} onClick={() => props.onDetails?.("about")}><I.Kebab size={18} /></IconButton>
          )}
          {props.onClose && <span data-close=""><IconButton label={t("close")} onClick={props.onClose}><I.Close size={18} /></IconButton></span>}
        </div>
      </div>
      <ConversationTabs key={id} t={t} channel={id} where={name} names={props.names} archived={archived} member={!outside} ruled view={props.view} pins={props.pins}
        onView={props.onView} coded onEditTabs={props.onDetails && (() => props.onDetails?.("tabs"))} splits={!props.narrow && offered} />
      {renaming && <CodeRename t={t} channel={{ id, name, isPrivate: locked }} onClose={() => setRenaming(false)} />}
    </>
  );
}
