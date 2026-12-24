// The sidebar sections' windows, opened from a section's menu or the
// star's: making one (then putting conversations in it — or, from the
// star's menu, moving that conversation there), renaming one, choosing its
// conversations (those taken out go back to their built-in section), and
// deleting it.
import type { ReactNode } from "react";

import { callMethod } from "./api";
import type { MovePlaces } from "./HeaderMenus";
import { deletedWords, fillWords, movedWords, sectionWordsOf } from "./SectionNotice";
import { SectionConversationsDialog, SectionDeleteDialog, SectionNameDialog, type Pickable } from "./Sections";
import type { Section, Sections } from "./useSections";
import type { Words } from "./words";

/** Whether a conversation ID is a direct or group direct message's. */
export function isDirect(id: string): boolean {
  return id.startsWith("D") || id.startsWith("G");
}

export function SectionDialogs(props: { t: Words; sections: Sections; pickables: Pickable[] }) {
  const { t, sections: sx } = props;
  const dialog = sx.dialog;
  if (!dialog) return null;
  const close = () => sx.setDialog(null);
  const builtInFor = (id: string) => {
    const type = isDirect(id) ? "direct_messages" : "channels";
    return sx.sections.find((one) => one.type === type)?.id ?? type;
  };
  const moved = (ids: string[], section: Section, first?: string) => movedWords(t, props.pickables, ids, section, first ?? ids[0]);
  // A person on the sidebar with no direct message yet is chosen by their ID: theirs is opened to go there.
  const conversationOf = async (id: string) => {
    if (!id.startsWith("U")) return id;
    const answer = await callMethod("conversations.open", { users: id });
    return answer.ok ? (answer.channel?.id ?? "") : "";
  };
  if (dialog.kind === "new") {
    return (
      <SectionNameDialog
        t={t}
        suggested={dialog}
        onClose={close}
        onDone={(name, emoji, sort) => {
          // Refused (said): the window is back with what was typed.
          const made = sx.create(name, emoji, sort, () => sx.setDialog({ kind: "new", moving: dialog.moving, name, emoji, sort }));
          // Made to move a conversation there: step two with it chosen already.
          sx.setDialog({ kind: "pick", section: made, step: true, chosen: dialog.moving ? [dialog.moving].flat() : undefined });
        }}
      />
    );
  }
  if (dialog.kind === "rename") {
    return (
      <SectionNameDialog
        t={t}
        renaming={dialog.section}
        onClose={close}
        onDone={(name, emoji) => {
          close();
          void sx.update(dialog.section, { name, emoji });
        }}
      />
    );
  }
  if (dialog.kind === "pick") {
    const section = dialog.section;
    return (
      <SectionConversationsDialog
        t={t}
        section={section}
        items={props.pickables}
        sections={sx.sections}
        step={dialog.step}
        chosen={dialog.chosen}
        onClose={close}
        onDone={async (chosen) => {
          close();
          const first = chosen.find((id) => !section.ids.includes(id));
          const ids = (await Promise.all(chosen.map(conversationOf))).filter(Boolean);
          const added = ids.filter((id) => !section.ids.includes(id));
          if (added.length > 0) await sx.move(section.id, added, isDirect, moved(added, section, first));
          const back = new Map<string, string[]>();
          for (const id of section.ids.filter((one) => !ids.includes(one))) back.set(builtInFor(id), [...(back.get(builtInFor(id)) ?? []), id]);
          for (const [to, list] of back) await sx.move(to, list, isDirect);
        }}
      />
    );
  }
  return (
    <SectionDeleteDialog
      t={t}
      section={dialog.section}
      onClose={close}
      onYes={() => {
        close();
        void sx.remove(dialog.section, deletedWords(t, dialog.section));
      }}
    />
  );
}

/** The header's "Move to…" places for a conversation (its ID, its name as
 * the notice says it: conversationInWords). */
export function movePlaces(t: Words, sx: Sections, id: string, label: ReactNode): MovePlaces {
  const own = sx.sections.filter((one) => one.type === "standard");
  return {
    places: own.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: one.ids.includes(id) })),
    onMove: (section) => {
      const target = own.find((one) => one.id === section);
      if (target) {
        void sx.move(target.id, [id], isDirect, fillWords(t, "sectionMovedOne", { name: label, section: sectionWordsOf(target) }));
        return;
      }
      const type = isDirect(id) ? "direct_messages" : "channels";
      const from = own.find((one) => one.ids.includes(id));
      void sx.move(sx.sections.find((one) => one.type === type)?.id ?? type, [id], isDirect,
        from && fillWords(t, "sectionRemovedOne", { name: label, section: sectionWordsOf(from) }));
    },
    onNewSection: () => sx.setDialog({ kind: "new", moving: id }),
  };
}
