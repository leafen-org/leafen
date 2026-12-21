// The lines of "/" that are no command, as Slack's: what can be done from
// anywhere (searching, the dark mode, all your DMs, mentions, drafts or
// saved items, browsing people, channels, files and apps, a new message, your
// status, pausing your notifications, a canvas, a workflow) and in the open
// channel (leaving it, muting it, inviting someone, its topic, description,
// name, notifications and apps, a huddle) — each
// found by the words of its English name, as Slack's are on every screen,
// or of its own. Some are commands Slack lists by what they do (/leave as
// "Leave this channel"); typed whole, those still run as commands.
import { act, acted } from "./act";
import { broadcast } from "./liveBus";
import { setColorMode } from "./palette";
import { pausedHere } from "./useDnd";
import { mutedHere } from "./useNotifyPrefs";
import type { Word, Words } from "./words";
import type { Conversation } from "./Frame";

export type SlashAction = { word: Word; keys: string; run: () => void };

/** The lines for the open conversation; run runs one of the box's commands, details opens a tab of its details. */
export function slashActions(t: Words, current: Conversation | null, run: (command: string) => void, details: (tab: "apps") => void): SlashAction[] {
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
    line("slashDrafts", "view all your drafts", () => broadcast({ type: "open_recent", place: { kind: "page", page: "outbox" } })),
    line("slashSaved", "view all your saved items bookmarks", () => broadcast({ type: "open_saved" })),
    line("slashPreferences", "view your preferences settings", () => broadcast({ type: "open_preferences" })),
    line(pausedHere() ? "slashResume" : "slashPause", "pause resume all your notifications", () => (pausedHere() ? void act("dnd.endDnd") : broadcast({ type: "pause_notifications" }))),
    line("slashRemind", "set a reminder", () => run("/remind")),
    line("slashCreateCanvas", "create a canvas new", () => void acted("canvases.create").then((made) => made.ok && broadcast({ type: "open_canvas", file: String(made.canvas_id) }))),
    line("slashCreateWorkflow", "create a workflow new", () => broadcast({ type: "open_tools", open: "" })),
    line("slashWorkflowBuilder", "open workflow builder", () => broadcast({ type: "open_tools", open: "" })),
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
      line("slashTopic", "edit this channel's topic", () => broadcast({ type: "edit_about", what: "topic", channel: channel.id })),
      line("slashPurpose", "edit this channel's description purpose", () => broadcast({ type: "edit_about", what: "purpose", channel: channel.id })),
      line("slashRename", "rename this channel", () => broadcast({ type: "edit_about", what: "name", channel: channel.id })),
      line("slashNotify", "change this channel's notifications", () => broadcast({ type: "open_notify" })),
      line("slashAddApps", "add agents and apps to this channel", () => details("apps")),
      line("slashInviteHere", "invite someone to this channel add people", () => broadcast({ type: "open_add_people", channel: channel.id })),
    );
  }
  // The words of its name on this screen find it too.
  return lines.map((one) => ({ ...one, keys: `${one.keys} ${t(one.word)}`.toLowerCase() }));
}
