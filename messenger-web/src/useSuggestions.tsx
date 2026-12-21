// The box's suggestions, as Slack's: "/" at its start lists the workspace's
// workflows and the commands; ":" and two letters of a name list
// emoji (a whole ":name:" typed becomes its emoji), "@" lists the
// workspace's people, its user groups — not to a guest, whom Slack lets
// mention none, and to a frontline member those they are in (guest.ts) —
// and @here, @channel in a channel, said off where the reader may not call
// them (a pick then puts their words alone, as Slack's box),
// "#" the channels one is in (a name two go by with its workspace's after it)
// under the caret;
// ↑↓ move, Enter or Tab pick, Esc closes. The names picked are kept for the
// rich text the box sends (picked: the words shown → the token sent).
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useRef, useState, type KeyboardEvent, type RefObject } from "react";

import { callMethod, list } from "./api";
import { insertEmoji, selectBefore } from "./editing";
import { emojiNamed, findEmoji, matchedName, noteUsed, skinTone, tonedChar, tonedName } from "./emoji";
import { useSignedInID } from "./kept";
import type { Conversation, Person } from "./Frame";
import type { SlashBox } from "./slash";
import { archivedPicks, channelPicks } from "./sidebar";
import { SuggestList, type Suggestion } from "./SuggestList";
import { useChannelRules } from "./channelRules";
import { useFrontline, useGuest } from "./guest";
import { enabledGroups } from "./usergroups";
import type { Words } from "./words";
import { callsOn, personCalled } from "./peopleNames";

// The people called on, the best called first, and of those the ones in the channel.
const inOrder = (people: (readonly [0 | 1 | null, number, Person])[]): Person[] =>
  people.filter(([called]) => called !== null).sort((a, b) => a[0]! - b[0]! || a[1] - b[1]).map(([, , person]) => person);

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
  const [chosen, setChosen] = useState(0);
  const query = useRef("");
  // What stands before the caret while somebody is being called on ("" while nobody is), and who the channel has.
  const calling = useRef("");
  const inside = useRef<{ channel: string; ids: Set<string> } | null>(null);
  const guest = useGuest();
  const frontline = useFrontline();
  const me = useSignedInID();
  const { mayCall } = useChannelRules(o.current?.kind === "channel" ? o.current.id : undefined);

  /** Looks at the words before the caret after the box changed. */
  function look(before: string) {
    const box = o.editor.current;
    if (!box) return;
    // A whole ":name:" typed becomes its emoji as its closing colon is, as
    // Slack's box turns it.
    const whole = /(?:^|\s):([a-z0-9_+'-]{1,30}):$/.exec(before);
    const named = whole ? emojiNamed(whole[1]) : undefined;
    if (whole && named && selectBefore(box, whole[1].length + 2)) {
      insertEmoji(named.char, named.name, named.picture);
      noteUsed(named.name);
      setSuggestions([]);
      o.changed();
      return;
    }
    // ":" and two letters of a name list emoji, as Slack's box: each in the
    // reader's skin tone, which a pick puts in (a whole ":name:" typed stays
    // without, as Slack's does); its name shown, and noted as used, bare.
    const colon = /(?:^|\s):([a-z0-9_+'-]{2,30})$/.exec(before);
    if (colon) {
      query.current = colon[1];
      const { tone } = skinTone();
      setSuggestions(findEmoji(colon[1], 8).map((emoji) => ({
        name: `:${matchedName(emoji, colon[1])}:`, token: emoji.name, emoji: { ...emoji, char: tonedChar(emoji, tone), name: tonedName(emoji, tone) },
      })));
      setChosen(0);
      return;
    }
    const command = o.slash && /^\u200b?\/([^\s/]{0,30})$/.exec(before);
    if (command) {
      query.current = command[1]!;
      setSuggestions(
        o.slash!.list(command[1]!, o.language ?? "en").map((slash) => {
          const { workflow, shortcut, name, action } = slash;
          if (shortcut) return { name, token: `${shortcut.app_id} ${shortcut.callback_id}`, slash };
          if (action) return { name, token: `do ${name}`, slash };
          return { name: workflow ? name : `/${name}`, token: workflow ?? `/${name}`, slash };
        }),
      );
      setChosen(0);
      return;
    }
    const hash = /(?:^|\s)#([^\s#]{0,80})$/.exec(before);
    if (hash) {
      query.current = hash[1]!;
      const wanted = hash[1]!.toLowerCase();
      const called = [...channelPicks(), ...archivedPicks()].filter((one) => one.name.toLowerCase().includes(wanted));
      setSuggestions(called.slice(0, 8).map((channel) => ({ name: channel.name, token: `<#${channel.id}>`, channel })));
      setChosen(0);
      return;
    }
    // "@" and a name, its words too; one picked already, with what is written after it, isn't called on again.
    const match = /(?:^|\s)@((?:[^\s@][^@\n]{0,60})?)$/.exec(before);
    if (!match || Object.keys(picked).some((name) => match[1]!.startsWith(`${name} `))) {
      calling.current = "";
      setSuggestions([]);
      return;
    }
    if (calling.current === "" && o.current?.kind === "channel") void readInside(o.current.id);
    calling.current = before;
    query.current = match[1]!;
    const wanted = match[1]!.toLowerCase();
    const found: Suggestion[] = inOrder(o.people.map((person) => [personCalled(person, wanted), outside(person) ? 1 : 0, person] as const))
      .slice(0, 8)
      .map((person) => ({ name: person.name, token: `<@${person.id}>`, person, outside: outside(person) }));
    for (const group of guest ? [] : enabledGroups().filter((one) => !frontline || one.users?.includes(me))) {
      if (callsOn([group.handle, group.name], wanted) !== null && found.length < 8) found.push({ name: group.handle, token: `<!subteam^${group.id}>`, group });
    }
    if (o.current?.kind === "channel") {
      for (const word of ["here", "channel"] as const) {
        if (callsOn([word], wanted) !== null) found.push({ name: word, token: `<!${word}>`, call: { word, off: mayCall[word] === false } });
      }
    }
    setSuggestions(found);
    setChosen(0);
  }

  // Who is in the channel written to, read as a mention begins there: the list says who isn't, and has them last.
  async function readInside(channel: string) {
    const ids = list<string>(await callMethod("conversations.members", { channel }), "members");
    if (!ids) return;
    inside.current = { channel, ids: new Set(ids) };
    if (calling.current) look(calling.current);
  }
  const outside = (person: Person) => o.current?.kind === "channel" && inside.current?.channel === o.current.id && !inside.current.ids.has(person.id);

  function pick(suggestion: Suggestion) {
    const box = o.editor.current;
    if (!box) return;
    // A workflow or a shortcut picked starts; a command takes the place of what was typed,
    // for what it takes to be written after it.
    if (suggestion.slash) {
      const { workflow, shortcut, name, action } = suggestion.slash;
      if (selectBefore(box, query.current.length + 1)) {
        if (workflow || shortcut || action) document.execCommand("delete");
        // As Slack's, a command picked is followed by a space, whatever it takes after it.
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
    setSuggestions([]);
    o.changed();
  }

  /** Takes a key while the list is open; true when it did. */
  function keyDown(event: KeyboardEvent<HTMLDivElement>): boolean {
    if (suggestions.length === 0) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      setChosen((now) => (now + step + suggestions.length) % suggestions.length);
      return true;
    }
    if (event.key === "Enter" || event.key === "Tab") {
      // A command written whole is run, not picked again.
      const slash = suggestions[chosen]?.slash;
      if (event.key === "Enter" && slash && !slash.workflow && !slash.shortcut && slash.name === query.current.toLowerCase()) {
        setSuggestions([]);
        return false;
      }
      event.preventDefault();
      pick(suggestions[chosen]);
      return true;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      setSuggestions([]);
      return true;
    }
    return false;
  }

  const shown = suggestions.length > 0 ? <SuggestList t={o.t} suggestions={suggestions} chosen={chosen} onPick={pick} /> : null;
  return { picked, setPicked, look, keyDown, clear: () => setSuggestions([]), list: shown };
}
