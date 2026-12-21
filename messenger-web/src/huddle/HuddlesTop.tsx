// The top of the Huddles view, as Slack's: the header's 새 허들 and its menu,
// a window to pick where a huddle begins — a channel, a group, or someone
// (their direct message opened first) —, and the cards suggesting one where
// the reader huddled most this past week, the faces of who with on each.
import { useState } from "react";

import { acted } from "../act";
import { Over } from "../Confirm";
import type { Channel, Conversation, Group, Person } from "../Frame";
import * as I from "../icons";
import { peopleNames } from "../sidebar";
import { Avatar } from "../ui";
import { Under } from "../Under";
import type { Words } from "../words";
import { useHuddles } from "./Huddles";

export type HuddleSuggestion = { channel: string; count: number; users: string[] };

/** The header's 새 허들 ▾: a huddle begun where the reader picks. */
export function HuddlesNew(props: { t: Words; onStart: () => void }) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-huddles-new" aria-expanded={open} onClick={() => setOpen(!open)}>
        <I.Plus size={16} />
        <span>{t("huddlesNew")}</span>
        <I.Caret size={16} />
      </button>
      {open && (
        <Under label={t("huddlesNew")} onClose={() => setOpen(false)}>
          <div className="m-quick-head">{t("huddlesNewStartHelp")}</div>
          <button type="button" role="menuitem" onClick={() => (setOpen(false), props.onStart())}>
            <I.Headphones size={16} />
            <span>{t("huddleStart")}</span>
          </button>
        </Under>
      )}
    </span>
  );
}

/** The conversations a huddle may begin in. */
export type HuddlePlaces = { channels: Channel[]; people: Person[]; groups: Group[] };

/** Where a huddle begins, found by name: a channel, a group, someone. */
export function HuddleStartPicker(props: { t: Words; sidebar: HuddlePlaces; me: string; onClose: () => void }) {
  const { t, sidebar } = props;
  const { open } = useHuddles();
  const [typed, setTyped] = useState("");
  const wanted = typed.trim().toLowerCase();
  const choices = [
    ...sidebar.channels.filter((one) => !one.archived).map((one) => ({ key: one.id, label: one.name, mark: one.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />, go: async () => one.id })),
    ...sidebar.people.filter((one) => one.id !== props.me && !one.bot).map((one) => ({
      key: one.id,
      label: one.name,
      mark: <Avatar name={one.name} size={20} id={one.id} />,
      go: async () => one.conversation ?? (await acted("conversations.open", { users: one.id }).then((answer) => (answer.ok && answer.channel?.id) || "")),
    })),
    ...sidebar.groups.map((one) => ({ key: one.id, label: one.name || peopleNames(one.people), mark: <I.People size={16} />, go: async () => one.id })),
  ].filter((one) => !wanted || one.label.toLowerCase().includes(wanted));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal" role="dialog" aria-label={t("huddleStart")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("huddleStart")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <div className="m-search-find">
          <I.Search size={16} />
          <input autoFocus value={typed} placeholder={t("huddlesFindPlace")} aria-label={t("huddlesFindPlace")} onChange={(event) => setTyped(event.target.value)} />
        </div>
        <div className="m-huddles-pick" role="listbox" aria-label={t("huddlesFindPlace")}>
          {choices.slice(0, 50).map((one) => (
            <button
              key={one.key}
              type="button"
              role="option"
              aria-selected={false}
              onClick={async () => {
                props.onClose();
                const place = await one.go();
                if (place) open(place);
              }}
            >
              <span className="m-quick-icon">{one.mark}</span>
              <span>{one.label}</span>
            </button>
          ))}
          {choices.length === 0 && <p className="m-empty">{t("searchNoOffer")}</p>}
        </div>
      </div>
    </Over>
  );
}

/** Cards suggesting a huddle where the reader huddled most this past week. */
export function HuddleSuggestions(props: { t: Words; me: string; names: Record<string, string>; suggestions: HuddleSuggestion[]; placeOf: (id: string) => Conversation | null }) {
  const { t, names } = props;
  const { open } = useHuddles();
  const cards = props.suggestions.flatMap((one) => {
    const place = props.placeOf(one.channel);
    return place ? [{ ...one, place }] : [];
  });
  if (cards.length === 0) return null;
  return (
    <div role="listitem" className="m-huddles-suggest m-huddles-inset">
      {cards.map(({ place, count, users }) => {
        const others = place.kind === "dm" ? [place.person.name] : place.kind === "group" ? place.people.filter((one) => one.id !== props.me).map((one) => one.name) : [];
        const title = place.kind === "channel" ? t("huddlesSuggestIn", { channel: `#${place.name}` }) : t("huddlesSuggestWith", { names: place.kind === "group" && place.name ? place.name : others.join(", ") });
        const line = place.kind === "dm"
          ? t(count === 1 ? "huddlesSuggestPeerOne" : "huddlesSuggestPeer", { name: place.person.name, count })
          : t(count === 1 ? "huddlesSuggestHereOne" : "huddlesSuggestHere", { count });
        return (
          <button key={place.id} type="button" onClick={() => open(place.id)}>
            <span className="m-huddles-suggest-faces">
              {users.map((id) => <Avatar key={id} name={names[id] ?? ""} size={40} id={id} />)}
            </span>
            <span>
              <strong>{title}</strong>
              <small>{line}</small>
            </span>
          </button>
        );
      })}
    </div>
  );
}
