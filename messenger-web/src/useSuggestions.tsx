// The box's suggestions, as Slack's: "/" at its start lists the workspace's
// workflows and the commands; ":" and two letters of a name list
// emoji (a whole ":name:" typed becomes its emoji), "@" lists the
// workspace's people, its user groups — not to a guest, whom Slack lets
// mention none (guest.ts) — and @here, @channel in a channel,
// "#" the channels one is in (a name two go by with its workspace's after it)
// under the caret;
// ↑↓ move, Enter or Tab pick, Esc closes. The names picked are kept for the
// rich text the box sends (picked: the words shown → the token sent).
import { useRef, useState, type KeyboardEvent, type RefObject } from "react";

import { insertEmoji, selectBefore } from "./editing";
import { emojiNamed, findEmoji, matchedName, noteUsed } from "./emoji";
import type { Conversation, Person } from "./Frame";
import type { SlashBox } from "./slash";
import { channelPicks } from "./sidebar";
import { SuggestList, type Suggestion } from "./SuggestList";
import { useGuest } from "./guest";
import { enabledGroups } from "./usergroups";
import type { Words } from "./words";
import { begunBy } from "./peopleNames";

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
  const guest = useGuest();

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
    // ":" and two letters of a name list emoji, as Slack's box.
    const colon = /(?:^|\s):([a-z0-9_+'-]{2,30})$/.exec(before);
    if (colon) {
      query.current = colon[1];
      setSuggestions(findEmoji(colon[1], 8).map((emoji) => ({ name: `:${matchedName(emoji, colon[1])}:`, token: emoji.name, emoji })));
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
      setSuggestions(channelPicks().filter((one) => one.name.toLowerCase().includes(wanted)).slice(0, 8).map((channel) => ({ name: channel.name, token: `<#${channel.id}>`, channel })));
      setChosen(0);
      return;
    }
    const match = /(?:^|\s)@([^\s@]{0,30})$/.exec(before);
    if (!match) {
      setSuggestions([]);
      return;
    }
    query.current = match[1];
    const wanted = match[1].toLowerCase();
    const found: Suggestion[] = o.people
      .filter((person) => begunBy(person, wanted))
      .slice(0, 8)
      .map((person) => ({ name: person.name, token: `<@${person.id}>`, person }));
    for (const group of guest ? [] : enabledGroups()) {
      const called = group.handle.startsWith(wanted) || group.name.toLowerCase().split(/\s+/).some((word) => word.startsWith(wanted));
      if (called && found.length < 8) found.push({ name: group.handle, token: `<!subteam^${group.id}>`, group });
    }
    if (o.current?.kind === "channel") {
      for (const word of ["here", "channel"]) {
        if (word.startsWith(wanted)) found.push({ name: word, token: `<!${word}>` });
      }
    }
    setSuggestions(found);
    setChosen(0);
  }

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
      noteUsed(suggestion.emoji.name);
      setSuggestions([]);
      o.changed();
      return;
    }
    // A channel is "#name" in the box, a person or a group "@name".
    const named = suggestion.channel ? `#${suggestion.name}` : suggestion.name;
    if (selectBefore(box, query.current.length + 1)) document.execCommand("insertText", false, `${suggestion.channel ? "" : "@"}${named} `);
    setPicked((now) => ({ ...now, [named]: suggestion.token }));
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

  const list = suggestions.length > 0 ? <SuggestList t={o.t} suggestions={suggestions} chosen={chosen} onPick={pick} /> : null;
  return { picked, setPicked, look, keyDown, clear: () => setSuggestions([]), list };
}
