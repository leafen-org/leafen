// Sharing the sidebar's sections and taking those others shared, wherever it is
// asked for — a section's menu, a card under a message, a link pressed —: the
// window sharing one, its link copied, and adding one to the reader's own. A
// card's button adds it at once; the window naming it stands first where the
// reader has a section of that name already, and always for a link, with its
// conversations to look over after it.
import { useState } from "react";

import type { Channel, Group, Person } from "./Frame";
import { acted } from "./act";
import type { LiveEvent } from "./live";
import { broadcast, useLive } from "./liveBus";
import { isDirect } from "./SectionDialogs";
import { fillWords, movedWords, sectionInWords } from "./SectionNotice";
import { SectionShareDialog, type ShareableChannel } from "./SectionShareDialog";
import { SectionConversationsDialog, SectionNameDialog, type Pickable } from "./Sections";
import { readShared, sharedSectionLink, type SharedSection } from "./sharedSections";
import type { Section, Sections, SectionSort } from "./useSections";
import type { Words } from "./words";

type Named = { name: string; emoji: string; sort: SectionSort };
type Window =
  | { kind: "share"; of: Record<string, string>; name: string; channels: ShareableChannel[] }
  | { kind: "name"; shared: SharedSection; named?: Named }
  | { kind: "review"; shared: SharedSection; named: Named };

export function SectionSharing(props: {
  t: Words;
  language: string;
  people: Person[];
  groups: Group[];
  channels: Channel[];
  names: Record<string, string>;
  sections: Sections;
  onCopy?: (text: string, said: string) => void;
}) {
  const { t, sections: sx } = props;
  const [open, setOpen] = useState<Window | null>(null);
  const ofShared = (shared: SharedSection): ShareableChannel[] => shared.channels.filter((one) => !one.is_archived).map((one) => ({ id: one.id, name: one.name, isPrivate: one.is_private }));
  const ofOwn = (section: Section): ShareableChannel[] =>
    section.ids.flatMap((id) => props.channels.filter((one) => one.id === id && !one.archived).map((one) => ({ id, name: one.name, isPrivate: Boolean(one.isPrivate) })));
  // The section an event asks about: the reader's own, or one shared.
  const asked = (event: LiveEvent) => {
    const own = event.section as Section | undefined, shared = event.shared as SharedSection | undefined;
    if (own) return { of: { channel_section_id: own.id } as Record<string, string>, name: own.name, channels: ofOwn(own) };
    return shared && { of: { shared_section_id: shared.shared_section_id } as Record<string, string>, name: shared.name, channels: ofShared(shared) };
  };
  const taken = (name: string) => sx.sections.some((one) => one.type === "standard" && one.name.trim() === name);
  const add = async (shared: SharedSection, as?: Named & { ids?: string[] }) => {
    const { shared_section_id: id } = shared;
    setOpen(null);
    const answer = await sx.addShared({
      shared_section_id: id, ...(as && { name: as.name, emoji: as.emoji, sort: as.sort }), ...(as?.ids && { channel_ids: as.ids.join(",") }),
    }, (ids) => {
      const section = { type: "standard" as const, name: as?.name ?? shared.name, emoji: as?.emoji ?? shared.emoji };
      const only = ids.length === 1 && shared.channels.find((one) => one.id === ids[0]);
      return only ? movedWords(t, [{ id: only.id, kind: "channel", name: only.name, isPrivate: only.is_private }], ids, section)
        : fillWords(t, "sectionMovedMany", { section: sectionInWords(section.name, section.emoji) }, ids.length);
    }, isDirect);
    await readShared(id);
    broadcast({ type: "shared_section_settled", id });
    if (answer?.channel_ids[0]) broadcast({ type: "open_message", channel: answer.channel_ids[0] });
  };
  useLive((event) => {
    if (event.type === "share_section") {
      const what = asked(event);
      if (what) setOpen({ kind: "share", ...what });
    } else if (event.type === "copy_section_link") {
      const what = asked(event);
      if (what) void acted("users.channelSections.shareLink", what.of).then((answer) => answer.ok && props.onCopy?.(sharedSectionLink(answer.shared_section_id), t("sectionLinkCopied")));
    } else if ((event.type === "open_shared_section" || event.type === "add_shared_section") && typeof event.id === "string") {
      const { id } = event, pressed = event.type === "add_shared_section";
      void readShared(id).then((shared) => {
        if (shared && pressed && !taken(shared.name)) return add(shared);
        broadcast({ type: "shared_section_settled", id });
        if (shared) setOpen({ kind: "name", shared });
        else broadcast({ type: "refused", words: t("sharedSectionGone") });
      });
    }
  });
  if (!open) return null;
  if (open.kind === "share") {
    return (
      <SectionShareDialog t={t} language={props.language} of={open.of} name={open.name} channels={open.channels} people={props.people} groups={props.groups} names={props.names}
        onClose={() => setOpen(null)}
        onShared={(messages) => {
          setOpen(null);
          if (messages.length === 1) return broadcast({ type: "open_message", channel: messages[0]!.channel, ts: messages[0]!.ts });
          broadcast({ type: "done", words: t("sectionSharedWith", { count: messages.length }) });
        }} />
    );
  }
  const { shared } = open;
  if (open.kind === "name") {
    return (
      <SectionNameDialog key="name" t={t} suggested={open.named ?? { name: shared.name, emoji: shared.emoji }}
        taking={{ title: t("sharedSectionTake", { name: shared.name }), taken, onAdd: (name, emoji, sort) => void add(shared, { name, emoji, sort }) }}
        onClose={() => setOpen(null)} onDone={(name, emoji, sort) => setOpen({ kind: "review", shared, named: { name, emoji, sort } })} />
    );
  }
  const items = shared.channels.filter((one) => !one.is_archived).map((one): Pickable => ({ id: one.id, kind: "channel", name: one.name, isPrivate: one.is_private }));
  return (
    <SectionConversationsDialog t={t} items={items} sections={sx.sections} step chosen={items.map((one) => one.id)}
      section={{ id: "", type: "standard", name: open.named.name, emoji: open.named.emoji, sort: open.named.sort, filter: "active", collapsed: false, ids: [] }}
      review={{ invited: shared.invited_count, closed: shared.closed_count, onBack: () => setOpen({ kind: "name", shared, named: open.named }) }}
      onClose={() => setOpen(null)} onDone={(ids) => void add(shared, { ...open.named, ids })} />
  );
}
