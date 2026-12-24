// The list at the "@", "#" or ":" one types (suggestPlace.ts): people, the
// channel's two calls and groups, channels, or emoji with the letters typed
// marked. Its first line is what Enter picks, lit softly until an arrow or the
// pointer lights one. As one types "/", each line on two, over the box: its
// name (and what it takes), then where it comes from — the messenger's own, or
// an app — and what it does.
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";

import type { Chosen } from "./chosenRow";
import type { Emoji } from "./emoji";
import type { Person } from "./Frame";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { PresenceMark } from "./Presence";
import type { Slash } from "./slash";
import { startOf } from "./suggestPlace";
import { AppFace, Avatar } from "./ui";
import type { Usergroup } from "./usergroups";
import type { Channel } from "./Frame";
import type { Words } from "./words";
import { otherName } from "./peopleNames";
import { noted } from "./namesSaid";

export type Suggestion = { name: string; token: string; person?: Person; emoji?: Emoji;
  // The letters of an emoji's name that were typed, by where they stand in it.
  typed?: number[];
  group?: Usergroup; slash?: Slash; channel?: Channel;
  // Not in the channel written to.
  outside?: boolean;
  // @here or @channel, and whether it is off where one writes.
  call?: { word: "here" | "channel"; off: boolean } };

function markOf({ name, emoji, person, group, slash, channel, call }: Suggestion) {
  if (channel?.archived) return <I.Archive size={16} />;
  if (channel) return channel.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} />;
  if (slash?.image) return <img className="m-avatar" src={slash.image} alt="" width={20} height={20} />;
  if (slash?.workflow) return <I.Workflow size={18} />;
  if (slash?.app) return <AppFace size={20} />;
  if (slash) return <img className="m-suggest-own" src={serviceIconUrl("messenger", 20)} srcSet={serviceIconSrcSet("messenger", 20)} alt="" width={20} height={20} />;
  if (emoji) return <span className="m-suggest-emoji"><EmojiFace name={emoji.name} /></span>;
  if (person) return <Avatar name={name} size={20} id={person.id} />;
  if (call) return <I.Megaphone size={16} />;
  return group ? <I.People size={18} /> : <I.At size={18} />;
}

/** An emoji's name between its colons, the letters typed marked. */
function emojiSaid(name: string, typed: number[]): ReactNode {
  return <span className="m-suggest-code">:{[...name].map((letter, at) => (typed.includes(at) ? <mark key={at}>{letter}</mark> : letter))}:</span>;
}

// A "/" line's second line: where it comes from, and what it does.
function slashFrom(t: Words, slash: Slash) {
  const app = Boolean(slash.workflow || slash.app || slash.shortcut);
  const about = slash.about !== slash.name ? slash.about : "";
  return (
    <span className="m-suggest-dim">
      <b>{t(app ? "slashFromApp" : "slashFromOwn")}</b>
      {[slash.app, about].map((one) => (one ? ` · ${one}` : ""))}
    </span>
  );
}

/** What a line says after its mark. */
function lineOf(t: Words, { name, emoji, typed, person, group, channel, call, outside }: Suggestion): ReactNode {
  if (emoji) return emojiSaid(name, typed ?? []);
  if (channel?.archived) return <span className="m-suggest-dim">{t("archivedName", { channel: name })}</span>;
  if (channel) return <><strong>{name}</strong>{channel.placeName && <span className="m-suggest-dim">{channel.placeName}</span>}</>;
  if (group) return <><strong>{group.name}</strong><span>{noted("", t("memberCount", { count: group.users?.length ?? 0 }))}</span></>;
  if (call) {
    return <><strong>@{name}</strong><span className="m-suggest-about">{t(call.word === "here" ? "callHereAbout" : "callChannelAbout")}</span>
      {call.off && <span className="m-suggest-dim m-suggest-outside">{t("callOffHere")}</span>}</>;
  }
  if (!person) return <strong>{name}</strong>;
  return (
    <>
      <strong>{person.me ? noted(name, t("you")) : name}</strong>
      {person.bot && <span className="m-bot-word">{t("appWord")}</span>}
      <PresenceMark t={t} id={person.id} size={16} />
      {otherName(person) && <span className="m-suggest-about">{otherName(person)}</span>}
      {outside && <span className="m-suggest-dim m-suggest-outside">{t("notInChannel")}</span>}
    </>
  );
}

export function SuggestList(props: {
  t: Words; suggestions: Suggestion[]; chosen: Chosen; place?: CSSProperties;
  onChoose: (at: number) => void; onPick: (suggestion: Suggestion) => void;
}) {
  const { t, chosen } = props;
  const slash = props.suggestions.some((one) => one.slash);
  // One as wide as its lines ends within the window once they are drawn.
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const start = props.place?.insetInlineStart;
    if (box.current && typeof start === "number") box.current.style.insetInlineStart = `${startOf(start, box.current.offsetWidth)}px`;
  }, [props.place, props.suggestions]);
  return (
    <div className={slash ? "m-suggest m-suggest-slash" : "m-suggest"} role="listbox" ref={box} style={slash ? undefined : props.place}>
      {props.suggestions.map((suggestion, index) => {
        const here = index === chosen.at, lit = here && chosen.lit && !slash;
        const className = `m-suggest-row${lit ? " m-suggest-lit" : ""}${suggestion.call?.off ? " m-suggest-off" : ""}`;
        return (
          <button key={suggestion.token} type="button" role="option" aria-selected={here} aria-disabled={suggestion.call?.off || undefined} className={className}
            ref={here ? (row) => row?.scrollIntoView({ block: "nearest" }) : undefined}
            onMouseMove={() => (here && chosen.lit) || slash || props.onChoose(index)}
            onMouseDown={(event) => (event.preventDefault(), props.onPick(suggestion))}>
            {markOf(suggestion)}
            {suggestion.slash ? (
              <span className="m-suggest-lines">
                <strong>{suggestion.name}{suggestion.slash.takes && <span> {suggestion.slash.takes}</span>}</strong>
                {slashFrom(t, suggestion.slash)}
              </span>
            ) : lineOf(t, suggestion)}
            {here && !lit && <span className="m-suggest-enter">Enter</span>}
          </button>
        );
      })}
    </div>
  );
}
