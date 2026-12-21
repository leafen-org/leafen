// The reader's sidebar sections (users.channelSections.*), as Slack's: their
// own sections and the built-in ones, read again when the server says they
// changed; making, renaming, moving conversations into, sorting, filtering,
// folding and deleting them — a move and a delete said in Slack's notice
// with its undo.
import { useCallback, useEffect, useRef, useState } from "react";

import { act, acted } from "./act";
import { callMethod } from "./api";

export type SectionSort = "alphabetical" | "recent" | "priority";
export type SectionFilter = "active" | "unread" | "mentions" | "all";
export type Section = {
  id: string;
  type: "standard" | "channels" | "direct_messages" | "stars" | "recent_apps";
  name: string;
  emoji: string;
  sort: SectionSort;
  filter: SectionFilter;
  collapsed: boolean;
  // Its conversations' IDs, in their order.
  ids: string[];
};
// What the notice says: a bold first line (title) when it has one.
export type SectionNotice = { text: string; title?: string; undo?: () => void };
export type SectionChange = Partial<{ name: string; emoji: string; sort: SectionSort; filter: SectionFilter; collapsed: boolean }>;
// The window open over the sidebar: making a section (from the star's menu,
// with the conversation it moves), renaming one, its conversations,
// deleting it.
export type SectionDialog =
  | { kind: "new"; moving?: string | string[]; name?: string; emoji?: string; sort?: SectionSort }
  | { kind: "rename"; section: Section }
  | { kind: "pick"; section: Section; step: boolean; chosen?: string[] }
  | { kind: "delete"; section: Section };

type RawSection = {
  channel_section_id: string;
  type: Section["type"];
  name?: string;
  emoji?: string;
  sort?: SectionSort;
  filter?: SectionFilter;
  is_collapsed?: boolean;
  channel_ids_page?: { channel_ids?: string[] };
};

export function useSections() {
  const [sections, setSections] = useState<Section[]>([]);
  const [notice, setNotice] = useState<SectionNotice | null>(null);
  const [dialog, setDialog] = useState<SectionDialog | null>(null);
  const timer = useRef(0);
  const load = useCallback(async () => {
    const answer = await callMethod("users.channelSections.list", {});
    // quiet: the sections there were stay, read again as the live line catches up.
    if (!answer.ok) return;
    setSections(
      ((answer.channel_sections as RawSection[]) ?? []).map((raw) => ({
        id: raw.channel_section_id,
        type: raw.type,
        name: raw.name ?? "",
        emoji: raw.emoji ?? "",
        sort: raw.sort ?? "alphabetical",
        filter: raw.filter ?? "active",
        collapsed: Boolean(raw.is_collapsed),
        ids: raw.channel_ids_page?.channel_ids ?? [],
      })),
    );
  }, []);
  useEffect(() => {
    void load();
  }, [load]);
  const say = (next: SectionNotice | null) => {
    setNotice(next);
    window.clearTimeout(timer.current);
    if (next) timer.current = window.setTimeout(() => setNotice(null), 8000);
  };
  // Where a conversation is now: the reader's own or starred section, else
  // its built-in one.
  const sectionOf = (id: string, direct: boolean): string =>
    sections.find((one) => (one.type === "standard" || one.type === "stars") && one.ids.includes(id))?.id ??
    sections.find((one) => one.type === (direct ? "direct_messages" : "channels"))?.id ??
    (direct ? "direct_messages" : "channels");
  // The server's ID of each section drawn before it had one, "" where it was refused.
  const made = useRef(new Map<string, Promise<string>>());
  const moveRaw = async (drawn: string, ids: string[]): Promise<{ ok: boolean }> => {
    const section = (await made.current.get(drawn)) ?? drawn;
    if (!section) return { ok: false };
    return acted("users.channelSections.channels.bulkUpdate", { insert: JSON.stringify([{ channel_section_id: section, channel_ids: ids }]) });
  };

  return {
    sections,
    dialog,
    setDialog,
    notice,
    say,
    load,
    // Makes a section, there at once; refused (said), it goes again and `refused` is told.
    create(name: string, emoji: string, sort: SectionSort, refused: () => void): Section {
      const section: Section = { id: `drawn-${crypto.randomUUID()}`, type: "standard", name, emoji, sort, filter: "active", collapsed: false, ids: [] };
      setSections((now) => [section, ...now]);
      const asked = acted("users.channelSections.create", { name, emoji, sort }).then((answer) => (answer.ok ? String(answer.channel_section_id) : ""));
      made.current.set(section.id, asked);
      void asked.then(async (id) => {
        if (id) return load();
        setSections((now) => now.filter((one) => one.id !== section.id));
        refused();
      });
      return section;
    },
    // Moves conversations into a section, saying so with an undo that puts
    // each back where it was. said is the notice's words.
    async move(section: string, ids: string[], direct: (id: string) => boolean, said?: string) {
      const before = new Map(ids.map((id) => [id, sectionOf(id, direct(id))]));
      // There at once; refused, each section holds what it held.
      const held = new Map(sections.map((one) => [one.id, one.ids]));
      setSections((now) =>
        now.map((one) => {
          const left = one.ids.filter((id) => !ids.includes(id));
          return { ...one, ids: one.id === section ? [...left, ...ids] : left };
        }),
      );
      const answer = await moveRaw(section, ids);
      if (!answer.ok) setSections((now) => now.map((one) => ({ ...one, ids: held.get(one.id) ?? one.ids })));
      await load();
      if (!answer.ok || !said) return;
      say({
        text: said,
        undo: async () => {
          say(null);
          const back = new Map<string, string[]>();
          for (const [id, from] of before) back.set(from, [...(back.get(from) ?? []), id]);
          for (const [from, list] of back) await moveRaw(from, list);
          await load();
        },
      });
    },
    async update(section: Section, change: SectionChange) {
      setSections((now) => now.map((one) => (one.id === section.id ? { ...one, ...change } : one)));
      const { collapsed, ...rest } = change;
      const args: Record<string, string> = { channel_section_id: section.id, ...rest };
      if (collapsed !== undefined) args.is_collapsed = String(collapsed);
      const went = await act("users.channelSections.update", args);
      if (!went || section.id === section.type || change.name !== undefined) await load();
    },
    // Deletes the reader's own section, saying so with an undo that makes it
    // again with its conversations.
    async remove(section: Section, said: string) {
      // Gone at once, its conversations back in their own; refused, as it was.
      const held = sections;
      setSections((now) => now.filter((one) => one.id !== section.id));
      const answer = await acted("users.channelSections.delete", { channel_section_id: section.id }, () => setSections(held));
      await load();
      if (!answer.ok) return;
      say({
        text: said,
        undo: async () => {
          say(null);
          const made = await acted("users.channelSections.create", { name: section.name, emoji: section.emoji, sort: section.sort });
          if (made.ok && section.ids.length > 0) await moveRaw(String(made.channel_section_id), section.ids);
          await load();
        },
      });
    },
  };
}

export type Sections = ReturnType<typeof useSections>;
