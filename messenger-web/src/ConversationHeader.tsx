// A conversation's header: its star, name and topic, who is in it, the huddle,
// its notifications, search and menu, and its tabs under them. An agent's code
// channel has a header of its own (CodeHeader.tsx).
import { useContext, useState, type MouseEvent } from "react";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { AT, ChannelMark, channelText, useChannelLocked } from "./channelMark";
import { ConversationTabs } from "./ConversationTabs";
import type { Conversation, FrameProps, Person } from "./Frame";
import { conversationName } from "./Frame";
import { useFrontline, useGuest } from "./guest";
import { HidePerson } from "./hidePeople";
import { HuddleHead } from "./huddle/HuddleBits";
import { ChannelMenu, StarButton, type MovePlaces } from "./HeaderMenus";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { inOrder } from "./MenuParts";
import { HEADER } from "./menuOrder";
import { SlackText } from "./mrkdwn";
import { PhoneBack } from "./PhoneBack";
import { NotifyMenu, notifyChosen } from "./NotifyMenu";
import { Face, StatusEmoji } from "./Presence";
import { namesTogether } from "./namesSaid";
import { peopleNames } from "./sidebar";
import { openInSplit, useSplitOffered } from "./splitView";
import { IconButton } from "./ui";
import { PeopleContext } from "./usePeople";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

/** The header's members button: how many, and who (two others and the reader) — "View all 3
 * members. Includes Tester B, leafen3, and you." */
export function membersLabel(
  t: Words, current: Conversation, memberIDs: string[], me: Person | null, names: Record<string, string>,
  // Its apps, counted apart.
  apps: string[] = [],
): string {
  const ids = current.kind === "group" ? [...current.people.map((one) => one.id), ...(me ? [me.id] : [])] : memberIDs.filter((id) => !apps.includes(id));
  const count = current.kind === "channel" ? current.members - apps.length : current.kind === "group" ? current.people.length + 1 : 0;
  const others = ids.filter((id) => id !== me?.id).slice(0, 2).map((id) => names[id] ?? id);
  const some = [...others, ...(me && ids.includes(me.id) ? [t("youWord")] : [])];
  if (some.length === 0) return t("members", { count });
  return t("membersIncluding", { count, names: namesTogether(some) });
}

/** What the search begins with for one conversation: in:#channel, in:@who. */
const searchIn = (current: Conversation) => (current.kind === "channel" ? `in:#${current.name} ` : current.kind === "dm" ? `in:<@${current.person.id}> ` : "");

export function ConversationHeader(props: {
  t: Words;
  language: string;
  current: Conversation;
  view: FrameProps["view"];
  pins: number;
  onView?: FrameProps["onView"];
  onDetails?: FrameProps["onDetails"];
  onClose?: () => void;
  // The members button's words (how many, and who), and how many of its
  // members are apps ("⁂ N" beside it).
  membersLabel: string;
  apps?: number;
  starred: boolean;
  onStar?: FrameProps["onStar"];
  onCopy?: FrameProps["onCopy"];
  onLeave?: FrameProps["onLeave"];
  onNameGroup?: () => void;
  // Its name's own menu (a right-click), the same as its sidebar row's.
  onTitleMenu?: (event: MouseEvent<HTMLElement>) => void;
  temporary?: boolean;
  move?: MovePlaces;
  notify?: FrameProps["notify"];
  names: Record<string, string>;
  // Whether the reader may post there, as its rules say: one who may not begins no call either.
  mayPost?: boolean;
  // And whether its workflows are the reader's to change.
  mayFlow?: boolean;
  // Shared with another organization; asked before a canvas is made there.
  shared?: boolean;
  // In the split view: no bell or search beside its ⋮, which has them, and
  // no line opening it there again.
  narrow?: boolean;
}) {
  const { t, current, view, pins, onView } = props;
  const name = conversationName(current);
  // A private channel's name has a lock before it, archived too.
  const locked = useChannelLocked(current.kind === "channel" ? current.id : "");
  const [hiding, setHiding] = useState(false);
  const vips = useVips().ids;
  const offered = useSplitOffered();
  const outside = current.kind === "channel" && current.member === false;
  // An archived channel: its notices, search and menu, no members or huddle, its messages alone.
  const archived = current.kind === "channel" && Boolean(current.archived);
  const guest = useGuest();
  // A frontline member adds no workflow or template and leaves no channel (guest.ts).
  const frontline = useFrontline();
  // With a bot there is no huddle, and an app has tabs of its own.
  const bot = current.kind === "dm" && Boolean(current.person.bot);
  // With one whose account is deactivated it is only read, as an archived one.
  const { users } = useContext(PeopleContext);
  const left = current.kind === "dm" && Boolean(users[current.person.id]?.deleted);
  return (
    <>
      <div className="m-header" role="toolbar" aria-label={t("toolsHead")} data-view-head="">
        <PhoneBack t={t} />
        {!outside && !props.temporary && props.onStar && <StarButton t={t} starred={props.starred} onStar={props.onStar} move={props.move} dm={current.kind !== "channel"} />}
        <button
          type="button"
          className="m-title"
          onContextMenu={props.onTitleMenu}
          aria-label={current.kind === "channel" ? channelText(t("channelDetails", { channel: AT }), name, locked) : t(current.kind === "dm" ? "dmDetailsOf" : "groupDetailsOf", { name })}
          title={current.kind === "channel" ? t("getChannelDetails") : undefined}
          onClick={current.kind === "group" ? () => props.onDetails?.("members") : !bot && !current.id.startsWith("U") ? () => props.onDetails?.("about") : undefined}
        >
          {current.kind === "channel" ? (
            props.shared ? <I.External size={18} /> : <ChannelMark locked={locked} size={18} />
          ) : current.kind === "dm" ? (
            <Face t={t} name={name} size={24} id={current.person.id} />
          ) : (
            current.name && <span className="m-group-avatar">{current.people.length}</span>
          )}
          <span className="m-title-name">{name}</span>
          {current.kind === "dm" && <StatusEmoji t={t} language={props.language} id={current.person.id} />}
          {current.kind === "dm" && vips.includes(current.person.id) && <span className="m-header-vip" aria-label="VIP"><I.Vip size={18} filled /></span>}
        </button>
        {current.kind === "group" && props.onNameGroup && (
          <button type="button" className="m-icon-button m-group-pencil" aria-label={t("groupNameTitle")} onClick={props.onNameGroup}>
            <I.Edit size={16} />
          </button>
        )}
        {current.kind === "group" && current.name && <span className="m-header-topic">{peopleNames(current.people)}</span>}
        {current.kind === "channel" && current.topic && <span className="m-header-topic" dir="auto"><SlackText text={current.topic.trim().split("\n")[0]!} names={props.names} me="" /></span>}
        <div className="m-header-end">
          {inOrder(HEADER, {
            huddle: !archived && !bot && !current.id.startsWith("U") && !(current.kind === "dm" && current.person.me) 
              && <HuddleHead t={t} channel={current.id} begins={outside ? !frontline : props.mayPost !== false} onCopy={props.onCopy} />,
            search: !props.narrow && <IconButton label={t("searchInChannel")} onClick={() => broadcast({ type: "open_search", words: searchIn(current) })}><I.Search size={18} /></IconButton>,
            notify: props.notify && !outside && !props.narrow && (
              <NotifyMenu t={t} of={current} pref={props.notify.prefs[current.id]} global={props.notify.global} onSet={(how, value, until) => props.notify?.set(current.id, how, value, until)} />
            ),
            members: current.kind !== "dm" && !archived && (
              <button
                type="button"
                className="m-members"
                aria-label={props.membersLabel}
                onClick={() => props.onDetails?.("members")}
              >
                <I.Person size={16} />
                {current.kind === "channel" ? current.members - (props.apps ?? 0) : current.people.length + 1}
              </button>
            ),
            apps: current.kind === "channel" && !archived && (props.apps ?? 0) > 0 && (
              <button type="button" className="m-members" aria-label={t("appsInChannel", { count: props.apps ?? 0 })} title={t("appsInChannel", { count: props.apps ?? 0 })}
                onClick={() => props.onDetails?.("apps")}>
                <I.Apps size={16} />
                {props.apps}
              </button>
            ),
            more: props.onStar ? (
              <ChannelMenu
                t={t}
                starred={props.starred}
                onStar={props.onStar}
                onDetails={() => props.onDetails?.("about")}
                onSettings={current.kind === "channel" ? () => props.onDetails?.("settings") : undefined}
                onTemplate={current.kind === "channel" && !archived && !outside && !guest && !frontline && !props.narrow && props.mayPost !== false ? () => broadcast({ type: "open_channel_templates", channel: current.id }) : undefined}
                onWorkflow={current.kind === "channel" && !outside && !guest && !frontline && !props.narrow && props.mayFlow !== false ? () => broadcast({ type: "open_workflow_add", channel: current.id }) : undefined}
                onCopyName={() => props.onCopy?.(name, t("nameCopied"))}
                onCopyLink={() => props.onCopy?.(`${linkOrigin()}/messenger/archives/${current.id}`, t("linkCopied"))}
                onLeave={current.kind === "channel" && !outside && !frontline ? props.onLeave : undefined}
                archived={archived}
                outside={outside}
                dm={current.kind !== "channel"}
                onProfile={current.kind === "dm" ? () => broadcast({ type: "open_profile", user: current.person.id }) : undefined}
                vip={current.kind === "dm" && !current.person.me && !left
                  ? { on: vips.includes(current.person.id), set: (on) => void setVip(current.person.id, on) } : undefined}
                onHide={current.kind === "dm" && !bot && !left && !current.person.me ? () => setHiding(true) : undefined}
                move={props.move}
                notify={props.narrow && props.notify && current.kind !== "dm"
                  ? { of: current, chosen: notifyChosen(props.notify.prefs[current.id], props.notify.global), onSet: (how, value, until) => props.notify?.set(current.id, how, value, until) } : undefined}
                onSearch={() => broadcast({ type: "open_search", words: searchIn(current) })}
                narrow={props.narrow}
                onSplit={props.narrow || !offered ? undefined : () => openInSplit({ kind: "place", place: current })}
              />
            ) : (
              <IconButton label={t("channelActions")} onClick={() => props.onDetails?.("about")}><I.Kebab size={18} /></IconButton>
            ),
          })}
          {props.onClose && <span data-close=""><IconButton label={t("close")} onClick={props.onClose}><I.Close size={18} /></IconButton></span>}
          {hiding && current.kind === "dm" && <HidePerson t={t} id={current.person.id} name={name} onClose={() => setHiding(false)} />}
        </div>
      </div>
      {!bot && (
        <ConversationTabs key={current.id} t={t} channel={current.id} where={conversationName(current)} names={props.names} archived={archived || left} member={!outside}
          ruled={current.kind === "channel"} view={view} pins={pins} onView={onView} onEditTabs={props.onDetails && (() => props.onDetails?.("tabs"))}
          splits={!props.narrow && offered} />
      )}
    </>
  );
}
