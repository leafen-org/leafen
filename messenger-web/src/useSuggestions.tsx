// The box's suggestions: "/" at its start lists the workspace's workflows and
// the commands — what the reader may do (slashActions.ts) —; ":" and two
// letters of a name list emoji (a whole ":name:" typed becomes its emoji), "@"
// lists the workspace's people, its user groups — not to a guest, who may
// mention none, and to a frontline member those they are in (guest.ts) — and
// @here, @channel in a channel, said off where the reader may not call them (a
// pick then puts their words alone), in the order of mentionOrder.ts, "#" the
// channels one is in (a name two go by with its workspace's after it); ↑↓ move,
// Enter or Tab pick, Esc closes. The names picked are kept for the rich text the box sends
// (picked: the words shown → the token sent).
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useRef, useState, type CSSProperties, type KeyboardEvent, type RefObject } from "react";

import { callMethod, list } from "./api";
import { FRESH, stepped } from "./chosenRow";
import { insertEmoji, selectBefore } from "./editing";
import { emojiCalled, noteUsed, skinTone, tonedChar, tonedName } from "./emoji";
import { EMOJI_LETTER } from "./emojiNames";
import { nearEmoji } from "./emojiNear";
import { useSignedInID } from "./kept";
import type { Conversation, Person } from "./Frame";
import { inMentionOrder, noteCalled, withCalls } from "./mentionOrder";
import type { SlashBox } from "./slash";
import { useSlashMay } from "./slashActions";
import { archivedPicks, channelPicks } from "./sidebar";
import { SuggestList, type Suggestion } from "./SuggestList";
import { suggestPlace } from "./suggestPlace";
import { useChannelRules } from "./channelRules";
import { useFrontline, useGuest } from "./guest";
import { enabledGroups } from "./usergroups";
import type { Words } from "./words";
import { callsOn, personCalled } from "./peopleNames";

// A ":name:" whole before the caret, and one begun with two letters or more.
const WHOLE_EMOJI = new RegExp(`(?:^|\\s):(${EMOJI_LETTER}{1,30}):$`, "u");
const EMOJI_BEGUN = new RegExp(`(?:^|\\s):(${EMOJI_LETTER}{2,30})$`, "u");

// The most lines a list has; the widths of the lists at "@" and ":", and at "#", as wide as the one at "@" grows for what its lines say.
const MOST_LINES = 25;
const WIDE = 420;
const CHANNELS_WIDE = 540;

export function useSuggestions(o: {
  t: Words;
  editor: RefObject<HTMLDivElement | null>;
  people: Person[];
  current?: Conversation;
  // The box changed by a pick: it holds something now, and keeps its draft.
  changed: () => void;
  // What "/" lists, and a workflow picked of it started; the screen's language it sorts by.
  slash?: SlashBox;
  language?: string;
}) {
  const [picked, setPicked] = useState<Record<string, string>>({});
  const [suggestions, setSuggestions] = useState<Suggestion[]>([]);
  const [chosen, setChosen] = useState(FRESH);
  const [place, setPlace] = useState<CSSProperties | undefined>();
  const query = useRef("");
  // What stands before the caret while somebody is being called on ("" while nobody is), and who the channel has.
  const calling = useRef("");
  const inside = useRef<{ channel: string; ids: Set<string> } | null>(null);
  const guest = useGuest();
  const frontline = useFrontline();
  // What "/" offers them, as their screens' menus do.
  const may = useSlashMay();
  const me = useSignedInID();
  const { mayCall } = useChannelRules(o.current?.kind === "channel" ? o.current.id : undefined);

  /** A list shown at the mark so many letters before the caret, its first line chosen. */
  function show(found: Suggestion[], typed: number, width = WIDE, most = width) {
    setSuggestions(found);
    setChosen(FRESH);
    if (found.length > 0) setPlace(suggestPlace(typed, found.length, width, most));
  }

  /** Looks at the words before the caret after the box changed. */
  function look(before: string) {
    const box = o.editor.current;
    if (!box) return;
    // A whole ":name:" typed becomes its emoji as its closing colon is.
    const whole = WHOLE_EMOJI.exec(before);
    const named = whole ? emojiCalled(whole[1]) : undefined;
    if (whole && named && selectBefore(box, whole[1].length + 2)) {
      insertEmoji(named.char, named.name, named.picture);
      noteUsed(named.name);
      setSuggestions([]);
      o.changed();
      return;
    }
    // ":" and two letters of a name list emoji: each in the reader's skin tone,
    // which a pick puts in (a whole ":name:" typed stays without); its name
    // shown, and noted as used, bare.
    const colon = EMOJI_BEGUN.exec(before);
    if (colon) {
      query.current = colon[1];
      const { tone } = skinTone();
      show(nearEmoji(colon[1], MOST_LINES).map(({ emoji, name, at }) => ({
        name, typed: at, token: emoji.name, emoji: { ...emoji, char: tonedChar(emoji, tone), name: tonedName(emoji, tone) },
      })), colon[1].length);
      return;
    }
    // "/" and the words of a line's name, which may be several.
    const command = o.slash && /^\u200b?\/((?:[^\s/][^\n/]{0,80})?)$/.exec(before);
    if (command) {
      query.current = command[1]!;
      setSuggestions(
        o.slash!.list(command[1]!, o.language ?? "en", may).map((slash) => {
          const { workflow, shortcut, name, action } = slash;
          if (shortcut) return { name, token: `${shortcut.app_id} ${shortcut.callback_id}`, slash };
          if (action) return { name, token: `do ${name}`, slash };
          return { name: workflow ? name : `/${name}`, token: workflow ?? `/${name}`, slash };
        }),
      );
      setChosen(FRESH);
      return;
    }
    const hash = /(?:^|\s)#([^\s#]{0,80})$/.exec(before);
    if (hash) {
      query.current = hash[1]!;
      const wanted = hash[1]!.toLowerCase();
      const called = [...channelPicks(), ...archivedPicks()].filter((one) => one.name.toLowerCase().includes(wanted));
      show(called.slice(0, MOST_LINES).map((channel) => ({ name: channel.name, token: `<#${channel.id}>`, channel })), hash[1]!.length, CHANNELS_WIDE);
      return;
    }
    // "@" and a name, its words too; one picked already, with what is written after it, isn't called on again.
    const match = /(?:^|\s)@((?:[^\s@][^@\n]{0,60})?)$/.exec(before);
    if (!match || Object.keys(picked).some((name) => match[1]!.startsWith(`${name} `))) {
      calling.current = "";
      setSuggestions([]);
      return;
    }
    if (calling.current === "" && o.current) void readInside(o.current.id);
    calling.current = before;
    query.current = match[1]!;
    const wanted = match[1]!.toLowerCase();
    const found = o.people.flatMap((person) => {
      const called = personCalled(person, wanted);
      return called === null ? [] : [{ person, called, outside: outside(person) }];
    });
    const people = inMentionOrder(found).map(({ person, outside }): Suggestion => ({ name: person.name, token: `<@${person.id}>`, person, outside }));
    const groups = (guest ? [] : enabledGroups().filter((one) => !frontline || one.users?.includes(me)))
      .filter((group) => callsOn([group.handle, group.name], wanted) !== null)
      .map((group): Suggestion => ({ name: group.handle, token: `<!subteam^${group.id}>`, group }));
    const calls = o.current?.kind !== "channel" ? [] : (["here", "channel"] as const)
      .filter((word) => callsOn([word], wanted) !== null)
      .map((word): Suggestion => ({ name: word, token: `<!${word}>`, call: { word, off: mayCall[word] === false } }));
    // What @here and @channel do is read whole where it fits.
    show(withCalls(people, calls, groups, wanted, MOST_LINES), match[1]!.length, WIDE, CHANNELS_WIDE);
  }

  // Who is in the channel written to, read as a mention begins there: the list says who isn't, and has them last.
  async function readInside(channel: string) {
    const ids = list<string>(await callMethod("conversations.members", { channel }), "members");
    if (!ids) return;
    inside.current = { channel, ids: new Set(ids) };
    if (calling.current) look(calling.current);
  }
  const outside = (person: Person) => Boolean(o.current) && inside.current?.channel === o.current!.id && !inside.current.ids.has(person.id);

  function pick(suggestion: Suggestion) {
    const box = o.editor.current;
    if (!box) return;
    // A workflow or a shortcut picked starts; a command takes the place of what was typed,
    // for what it takes to be written after it.
    if (suggestion.slash) {
      const { workflow, shortcut, name, action } = suggestion.slash;
      if (selectBefore(box, query.current.length + 1)) {
        if (workflow || shortcut || action) document.execCommand("delete");
        // A command picked is followed by a space, whatever it takes after it.
        else document.execCommand("insertText", false, `/${name} `);
      }
      setSuggestions([]);
      o.changed();
      if (workflow) o.slash?.start(workflow);
      if (shortcut) o.slash?.shortcut(shortcut);
      action?.();
      return;
    }
    // Only "@" (or ":") and what was typed after it give way, so the line
    // keeps its styles.
    if (suggestion.emoji) {
      if (selectBefore(box, query.current.length + 1)) insertEmoji(suggestion.emoji.char, suggestion.emoji.name, suggestion.emoji.picture);
      noteUsed(suggestion.token);
      setSuggestions([]);
      o.changed();
      return;
    }
    // A channel is "#name" in the box, a person or a group "@name"; a call
    // that is off there its words alone, calling no one.
    const named = suggestion.channel ? `#${suggestion.name}` : suggestion.name;
    if (selectBefore(box, query.current.length + 1)) document.execCommand("insertText", false, `${suggestion.channel ? "" : "@"}${named} `);
    keyboardAnew(box);
    if (!suggestion.call?.off) setPicked((now) => ({ ...now, [named]: suggestion.token }));
    if (suggestion.person) noteCalled(suggestion.person.id);
    setSuggestions([]);
    o.changed();
  }

  /** Takes a key while the list is open; true when it did. */
  function keyDown(event: KeyboardEvent<HTMLDivElement>): boolean {
    if (suggestions.length === 0) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      // "/" lights its first line whole at once: an arrow goes on from it.
      setChosen((now) => stepped(suggestions[0]?.slash ? { ...now, lit: true } : now, step, suggestions.length));
      return true;
    }
    if (event.key === "Enter" || event.key === "Tab") {
      // A command written whole is run, not picked again.
      const slash = suggestions[chosen.at]?.slash;
      if (event.key === "Enter" && slash && !slash.workflow && !slash.shortcut && slash.name === query.current.toLowerCase()) {
        setSuggestions([]);
        return false;
      }
      event.preventDefault();
      pick(suggestions[chosen.at]!);
      return true;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      setSuggestions([]);
      return true;
    }
    return false;
  }

  const shown = suggestions.length > 0 ? <SuggestList t={o.t} suggestions={suggestions} chosen={chosen} place={place} onChoose={(at) => setChosen({ at, lit: true })} onPick={pick} /> : null;
  return { picked, setPicked, look, keyDown, clear: () => setSuggestions([]), list: shown };
}
