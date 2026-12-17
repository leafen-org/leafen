// The lines of "/" that are no command, as Slack's: what can be done from
// anywhere (searching, the dark mode, all your DMs or mentions, browsing
// people, channels, files and apps, a new message, your status) and in the
// open channel (leaving it, muting it, inviting someone, a huddle) — each
// found by the words of its English name, as Slack's are on every screen,
// or of its own. Some are commands Slack lists by what they do (/leave as
// "Leave this channel"); typed whole, those still run as commands.
import { broadcast } from "./liveBus";
import { setColorMode } from "./palette";
import { mutedHere } from "./useNotifyPrefs";
import type { Word, Words } from "./words";
import type { Conversation } from "./Frame";

export type SlashAction = { word: Word; keys: string; run: () => void };

/** The lines for the open conversation; run runs one of the box's commands. */
export function slashActions(t: Words, current: Conversation | null, run: (command: string) => void): SlashAction[] {
  const channel = current?.kind === "channel" ? current : null;
  const line = (word: Word, keys: string, go: () => void): SlashAction => ({ word, keys, run: go });
  const lines = [
    line("slashSearch", "search for anything anywhere find", () => broadcast({ type: "open_search", words: "" })),
    line("slashDarkMode", "toggle dark mode theme", () => setColorMode(document.documentElement.dataset.mode === "dark" ? "light" : "dark")),
    line("slashMentions", "view all your mentions reactions activity", () => broadcast({ type: "open_rail", tab: "activity" })),
    line("slashDms", "view all your dms direct messages", () => broadcast({ type: "open_rail", tab: "dms" })),
    line("slashBrowsePeople", "browse people and user groups", () => broadcast({ type: "open_directory", tab: "people" })),
    line("slashBrowseChannels", "browse channels", () => broadcast({ type: "open_directory", tab: "channels" })),
    line("slashBrowseFiles", "browse files", () => broadcast({ type: "open_rail", tab: "files" })),
    line("slashBrowseApps", "browse apps agents tools", () => broadcast({ type: "open_rail", tab: "tools" })),
    line("slashNewMessage", "send a new message dm direct msg", () => broadcast({ type: "open_compose" })),
    line("slashStatus", "update your status", () => broadcast({ type: "open_status" })),
    line("slashCreateChannel", "create a channel new", () => broadcast({ type: "new_channel" })),
    line("slashShortcuts", "view keyboard shortcuts keys", () => broadcast({ type: "open_shortcuts" })),
    line("slashAway", "set yourself as away", () => run("/away")),
    line("slashInviteWorkspace", "invite someone new to join this workspace people", () => broadcast({ type: "open_invite" })),
  ];
  if (current && !(current.kind === "dm" && (current.person.me || current.person.bot))) {
    lines.push(line("slashHuddle", "start or join huddle call", () => broadcast({ type: "open_huddle", channel: current.id })));
  }
  if (channel && channel.member !== false && !channel.archived) {
    lines.push(
      line("slashLeave", "leave this channel part", () => run("/leave")),
      line(mutedHere(channel.id) ? "slashUnmute" : "slashMute", "mute unmute this channel", () => run("/mute")),
      line("slashInviteHere", "invite someone to this channel add people", () => broadcast({ type: "open_add_people", channel: channel.id })),
    );
  }
  // The words of its name on this screen find it too.
  return lines.map((one) => ({ ...one, keys: `${one.keys} ${t(one.word)}`.toLowerCase() }));
}
