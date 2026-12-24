// The reader's direct and group direct messages as rows, the newest first: each
// with its picture, name, when its newest message came and that message's
// words. The DMs tab lists them, and the preview over its rail tab
// (RailPeek.tsx).
import { useContext, useEffect } from "react";

import { callMethod } from "./api";
import type { ClientDM } from "./clientWire.generated";
import type { ConversationObject } from "./conversationsWire.generated";
import { conversationLine } from "./conversationLine";
import type { DmsWho } from "./DmsHead";
import type { Conversation, Group, Person } from "./Frame";
import { HiddenFace, useCovered, useNamed } from "./hidePeople";
import { Faces, plainLines, useNamesInLines, withEmoji } from "./mrkdwn";
import { clockShape } from "./myPrefs";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { useRead } from "./useRead";
import type { Words } from "./words";
import { heldWords } from "./messageHeld";
import { noted } from "./namesSaid";

// A row as client.dms answers it — the conversation, and its newest message
// on one line —, or the reader's own, drawn before it holds anything.
export type Raw = Omit<ClientDM, "channel"> & { channel: Pick<ConversationObject, "id"> & Partial<ConversationObject> };
export type DmItem = { raw: Raw; group?: Group; person?: Person; name: string; unread: number };

/** Whose they are: what the tab and the preview are given of the workspace. */
export type DmsOf = { t: Words; language: string; me: Person | null; names: Record<string, string>; groups: Group[]; people: Person[] };

/** The words a DM's newest message shows: its text with the names it
 * mentions, one's own said to be, a group's name line in the screen's
 * language (the list says these in it, unlike the line itself); one of a person the reader hid,
 * covered as it is in the conversation, and of one without words what it holds. */
export function preview(o: DmsOf, latest: Raw["latest"], self: boolean, covered: (user?: string) => boolean, held?: Raw["held"]): string {
  const { t } = o;
  if (!latest) return self ? t("selfDmPreview") : "";
  if (covered(latest.user)) return t("hiddenPersonMessage");
  if (latest.subtype === "mpim_name") {
    return latest.name ? t("groupNamedPreview", { name: latest.name }) : t("groupUnnamedPreview", { name: latest.old_name ?? "" });
  }
  if (latest.subtype === "huddle_thread") return conversationLine(t, { subtype: latest.subtype, text: latest.text, room: latest.room as { has_ended?: boolean } | undefined }) ?? "";
  // A newcomer's arrival says it in the screen's words, as the line does.
  if (latest.subtype === "joiner_notification_for_inviter") return t("joinedByInvite", { name: "" });
  const words = withEmoji(plainLines(latest.text ?? "", o.names)) || heldWords(t, held);
  return latest.user && latest.user === o.me?.id && words ? t("ownPreview", { words }) : words;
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

/** The rows, read while they are shown (on): those unread alone, of some
 * people, or of a name looked for. */
export function useDms(o: DmsOf & { on: boolean }, unreadOnly = false, find = "", who: DmsWho = "all") {
  const { t } = o;
  const { users } = useContext(PeopleContext);
  useNamesInLines();
  // Whether a direct message is with people of the reader's organization alone.
  const inside = (raw: Raw) => (raw.channel.is_mpim ? raw.channel.members ?? [] : [raw.channel.user ?? ""]).every((id) => !users[id]?.is_external);
  const read = useRead<Raw>(o.on ? "dms" : "", async (cursor) => {
    const answer = await callMethod("client.dms", { limit: "100", cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: answer.ims, next: answer.response_metadata.next_cursor };
  });
  const rows = read.items;
  // Read when shown, and again as their newest messages change.
  const newest = [...o.groups.map((one) => `${one.id}:${one.latest ?? 0}:${one.name ?? ""}`), ...o.people.map((one) => `${one.conversation ?? ""}:${one.latest ?? 0}`)].join(",");
  useEffect(() => {
    if (o.on && read.known) read.reload();
  }, [newest]);
  const wanted = find.trim().toLowerCase();
  // One the reader hid is listed unnamed, their face covered (hidePeople.tsx),
  // and so are they among a group's names.
  const named = useNamed(t, o.language, o.me?.id);
  const items: DmItem[] = rows
    .map((raw) => {
      const group = raw.channel.is_mpim ? o.groups.find((one) => one.id === raw.channel.id) : undefined;
      const person = raw.channel.user ? o.people.find((one) => one.id === raw.channel.user) : undefined;
      const name = group ? group.name || named.group(group.people) : person ? person.me ? noted(named.name(person), t("you")) : named.name(person) : (raw.channel.user && o.names[raw.channel.user]) || "";
      const unread = group?.unread ?? person?.unread ?? 0;
      return { raw, group, person, name, unread };
    })
    .filter((item) => (item.group || item.person) && (!unreadOnly || item.unread > 0) && (!wanted || item.name.toLowerCase().includes(wanted)))
    .filter((item) => who === "all" || inside(item.raw) === (who === "internal"));
  // The reader's own, listed before it holds anything.
  const self = o.people.find((one) => one.me);
  const selfName = self ? noted(self.name, t("you")) : "";
  if (self && read.known && !read.left && !rows.some((raw) => raw.channel.user === self.id) && !unreadOnly && who !== "external" && (!wanted || selfName.toLowerCase().includes(wanted))) {
    items.push({ raw: { channel: { id: self.id, user: self.id } }, person: self, name: selfName, unread: 0 });
  }
  return { items, read };
}

export function DmRow({ of, item, open, onOpen }: { of: DmsOf; item: DmItem; open?: boolean; onOpen: (conversation: Conversation) => void }) {
  const { raw, group, person, name, unread } = item;
  const covered = useCovered(of.me?.id);
  return (
    <button
      type="button"
      role="listitem"
      className={`m-dms-row${unread > 0 ? " m-unread" : ""}`}
      aria-current={open}
      data-leads
      onClick={() =>
        group
          ? onOpen({ kind: "group", id: group.id, people: group.people, name: group.name })
          : person && onOpen({ kind: "dm", id: raw.channel.id, person })
      }
    >
      {group ? <span className="m-group-avatar m-dms-avatar">{group.people.length}</span>
        : covered(person?.id) ? <HiddenFace size={36} /> : <Avatar name={person?.name ?? name} size={36} id={person?.id} />}
      <span className="m-dms-words">
        <span className="m-dms-top">
          <strong>{name}</strong>
          <span className="m-dms-when">{when(of.t, of.language, raw.latest?.ts)}</span>
        </span>
        <span className="m-dms-preview"><Faces text={preview(of, raw.latest, Boolean(person?.me), covered, raw.held)} /></span>
      </span>
    </button>
  );
}
