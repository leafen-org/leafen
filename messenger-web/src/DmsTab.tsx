// The DMs tab, as Slack's: in the sidebar's place a list of the reader's
// direct and group direct messages, the newest first — each with its
// picture, name, when its newest message came and that message's words —
// with its head's menu (DmsHead.tsx — VIPs, whose to show), "읽지 않은 항목"
// (unread alone), "DM 찾기...", a new message and the "빠진 사람은
// 없나요?" card; the right side the picked conversation.
import { useContext, useEffect, useState } from "react";

import { callMethod } from "./api";
import { DmsHeadMenu, MissingCard, type DmsWho } from "./DmsHead";
import { useGuest } from "./guest";
import { PeopleContext } from "./usePeople";
import type { Conversation, Group, Person } from "./Frame";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { useRead } from "./useRead";
import { useHiddenPeople } from "./hidePeople";
import { peopleNames } from "./sidebar";
import { Avatar, IconButton } from "./ui";
import { unseenName } from "./UserMention";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

type Raw = {
  channel: { id: string; is_mpim?: boolean; user?: string; members?: string[]; name?: string };
  latest?: { ts?: string; text?: string; subtype?: string; name?: string; old_name?: string };
};

/** The words a DM's newest message shows in the list: its text with the
 * names it mentions, a group's name line in the screen's language (Slack's
 * list says these in it, unlike the line itself). */
function preview(t: Words, latest: Raw["latest"], names: Record<string, string>, self: boolean): string {
  if (!latest) return self ? t("selfDmPreview") : "";
  if (latest.subtype === "mpim_name") {
    return latest.name ? t("groupNamedPreview", { name: latest.name }) : t("groupUnnamedPreview", { name: latest.old_name ?? "" });
  }
  // A newcomer's arrival says it in the screen's words, as the line does.
  if (latest.subtype === "joiner_notification_for_inviter") return t("joinedByInvite", { name: "" });
  return (latest.text ?? "")
    .replace(/<@([A-Z0-9]+)>/g, (_, id: string) => `@${names[id] ?? unseenName()}`)
    .replace(/<([^|>]+)\|([^>]+)>/g, "$2")
    .replace(/<([^>]+)>/g, "$1");
}

/** When a DM's newest message came: its time today, "어제", else its day. */
function when(t: Words, language: string, ts?: string): string {
  if (!ts) return "";
  const at = new Date(Number(ts) * 1000);
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (at.toDateString() === today.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, at.getFullYear() === today.getFullYear() ? { month: "long", day: "numeric" } : { year: "numeric", month: "long", day: "numeric" }).format(at);
}

export function useDmsTab(o: {
  t: Words;
  language: string;
  me: Person | null;
  names: Record<string, string>;
  current: Conversation | null;
  groups: Group[];
  people: Person[];
  open: (conversation: Conversation) => void;
  onCompose: () => void;
}) {
  const { t } = o;
  const [on, setOn] = useState(false);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [find, setFind] = useState("");
  const [who, setWho] = useState<DmsWho>("all");
  const { users } = useContext(PeopleContext);
  const guest = useGuest();
  // Whether a direct message is with people of the reader's organization alone.
  const inside = (raw: Raw) => (raw.channel.is_mpim ? raw.channel.members ?? [] : [raw.channel.user ?? ""]).every((id) => !users[id]?.is_external);
  const read = useRead<Raw>(on ? "dms" : "", async (cursor) => {
    const answer = await callMethod("client.dms", { limit: "100", cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: (answer.ims as Raw[]) ?? [], next: (answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "" };
  });
  const rows = read.items;
  // Read when shown, and again as their newest messages change.
  const newest = [...o.groups.map((one) => `${one.id}:${one.latest ?? 0}:${one.name ?? ""}`), ...o.people.map((one) => `${one.conversation ?? ""}:${one.latest ?? 0}`)].join(",");
  useEffect(() => {
    if (on && read.known) read.reload();
  }, [newest]);
  const wanted = find.trim().toLowerCase();
  const hiddenPeople = useHiddenPeople();
  const items = rows
    .filter((raw) => !raw.channel.user || !hiddenPeople.includes(raw.channel.user))
    .map((raw) => {
      const group = raw.channel.is_mpim ? o.groups.find((one) => one.id === raw.channel.id) : undefined;
      const person = raw.channel.user ? o.people.find((one) => one.id === raw.channel.user) : undefined;
      const name = group ? group.name || peopleNames(group.people) : person ? person.name + (person.me ? ` (${t("you")})` : "") : (raw.channel.user && o.names[raw.channel.user]) || "";
      const unread = group?.unread ?? person?.unread ?? 0;
      return { raw, group, person, name, unread };
    })
    .filter((item) => (item.group || item.person) && (!unreadOnly || item.unread > 0) && (!wanted || item.name.toLowerCase().includes(wanted)))
    .filter((item) => who === "all" || inside(item.raw) === (who === "internal"));
  // The reader's own, as Slack's lists it before it holds anything.
  const self = o.people.find((one) => one.me);
  const selfName = self ? `${self.name} (${t("you")})` : "";
  if (self && read.known && !read.left && !rows.some((raw) => raw.channel.user === self.id) && !unreadOnly && who !== "external" && (!wanted || selfName.toLowerCase().includes(wanted))) {
    items.push({ raw: { channel: { id: self.id, user: self.id } }, group: undefined, person: self, name: selfName, unread: 0 });
  }
  const list = on ? (
    <div className="m-dms">
      <div className="m-dms-head">
        <DmsHeadMenu t={t} who={who} onWho={setWho} />
        <label className="m-switch">
          <span>{t("unreadOnly")}</span>
          <input type="checkbox" role="switch" checked={unreadOnly} onChange={(event) => setUnreadOnly(event.target.checked)} />
        </label>
        <IconButton label={t("newMessage")} onClick={o.onCompose}><I.Compose size={18} /></IconButton>
      </div>
      <label className="m-dms-find">
        <I.Search size={14} />
        <input value={find} placeholder={t("findDms")} onChange={(event) => setFind(event.target.value)} />
      </label>
      {!guest && <MissingCard t={t} />}
      <div className="m-dms-list" role="list">
        {items.map(({ raw, group, person, name, unread }) => (
          <button
            key={raw.channel.id}
            type="button"
            role="listitem"
            className={`m-dms-row${unread > 0 ? " m-unread" : ""}`}
            aria-current={o.current?.id === raw.channel.id}
            data-leads
            onClick={() =>
              group
                ? o.open({ kind: "group", id: group.id, people: group.people, name: group.name })
                : person && o.open({ kind: "dm", id: raw.channel.id, person })
            }
          >
            {group ? <span className="m-group-avatar m-dms-avatar">{group.people.length}</span> : <Avatar name={person?.name ?? name} size={36} id={person?.id} />}
            <span className="m-dms-words">
              <span className="m-dms-top">
                <strong>{name}</strong>
                <span className="m-dms-when">{when(t, o.language, raw.latest?.ts)}</span>
              </span>
              <span className="m-dms-preview">{preview(t, raw.latest, o.names, Boolean(person?.me))}</span>
            </span>
          </button>
        ))}
        <ReadEnd t={t} read={read} />
      </div>
    </div>
  ) : undefined;
  return { on, show: () => setOn(true), hide: () => setOn(false), list };
}
