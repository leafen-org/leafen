// The lines of "/" that are no command: what can be done from anywhere
// (searching, the dark mode, all your DMs, mentions, drafts or saved items,
// browsing people, channels, files and apps, a new message, your status,
// pausing your notifications, a canvas, a workflow) and in the open channel
// (leaving it, muting it, inviting someone, its topic, description, name,
// notifications and apps, a huddle) — each found by the words of its English
// name on every screen, by a name it went by before, or by its own. Some are
// commands listed by what they do (/leave as "Leave this channel"); typed
// whole, those still run as commands. What the reader may not do is offered
// nowhere: a guest's and a frontline member's lines are as their screens'
// menus have them (guest.ts, useSlashMay).
import { act, acted } from "./act";
import { mayAddAndLeave, useChannelMaking, useFrontline, useGuest, type Guest } from "./guest";
import { useHuddles } from "./huddle/Huddles";
import { broadcast } from "./liveBus";
import { setColorMode } from "./palette";
import { pausedHere } from "./useDnd";
import { mutedHere } from "./useNotifyPrefs";
import type { Word, Words } from "./words";
import type { Conversation } from "./Frame";

export type SlashAction = { word: Word; keys: string; run: () => void };

/** What the reader may be offered, by the judgments their screens make:
 * whether they are a guest or a frontline member, what channels they make,
 * and where a huddle may be had (a frontline member joins one going on and
 * begins none). */
export type SlashMay = { guest: Guest; frontline: boolean; making: "any" | "private" | ""; huddle: (channel: string) => boolean };

/** The member's — everything offered —, where none is told. */
export const ANYONE: SlashMay = { guest: "", frontline: false, making: "any", huddle: () => true };

/** The reader's, read where the box is. */
export function useSlashMay(): SlashMay {
  const guest = useGuest(), frontline = useFrontline(), making = useChannelMaking();
  const { rooms, call } = useHuddles();
  return { guest, frontline, making, huddle: (channel) => !frontline || Boolean(rooms[channel]) || call?.channel === channel };
}

/** The lines for the open conversation; run runs one of the box's commands,
 * details opens a tab of its details; isPrivate says whether a channel is. */
export function slashActions(t: Words, current: Conversation | null, run: (command: string) => void, details: (tab: "apps") => void,
  may: SlashMay = ANYONE, isPrivate: (channel: string) => boolean = () => false): SlashAction[] {
  const channel = current?.kind === "channel" ? current : null;
  const line = (word: Word, keys: string, go: () => void): SlashAction => ({ word, keys, run: go });
  const { guest, frontline } = may;
  // Neither a guest nor a frontline member browses channels or builds a workflow; a frontline member makes no canvas.
  const member = !guest && !frontline;
  const only = (yes: boolean, ...some: SlashAction[]) => (yes ? some : []);
  const lines = [
    line("slashSearch", "search for anything anywhere find", () => broadcast({ type: "open_search", words: "" })),
    line("slashDarkMode", "toggle dark mode theme", () => setColorMode(document.documentElement.dataset.mode === "dark" ? "light" : "dark")),
    line("slashMentions", "view all your mentions reactions activity", () => broadcast({ type: "open_rail", tab: "activity" })),
    line("slashDms", "view all your dms direct messages", () => broadcast({ type: "open_rail", tab: "dms" })),
    line("slashBrowsePeople", "browse people and user groups", () => broadcast({ type: "open_directory", tab: "people" })),
    ...only(member, line("slashBrowseChannels", "browse channels", () => broadcast({ type: "open_directory", tab: "channels" }))),
    line("slashBrowseFiles", "browse files", () => broadcast({ type: "open_rail", tab: "files" })),
    line("slashBrowseApps", "browse apps agents tools", () => broadcast({ type: "open_rail", tab: "tools" })),
    line("slashDrafts", "view all your drafts", () => broadcast({ type: "open_recent", place: { kind: "page", page: "outbox" } })),
    line("slashSaved", "view all your saved items bookmarks", () => broadcast({ type: "open_saved" })),
    line("slashPreferences", "view your preferences settings", () => broadcast({ type: "open_preferences" })),
    line(pausedHere() ? "slashResume" : "slashPause", "pause resume all your notifications", () => (pausedHere() ? void act("dnd.endDnd") : broadcast({ type: "pause_notifications" }))),
    line("slashRemind", "set a reminder", () => run("/remind")),
    ...only(!frontline, line("slashCreateCanvas", "create a canvas new", () => void acted("canvases.create").then((made) => made.ok && broadcast({ type: "open_canvas", file: String(made.canvas_id) })))),
    ...only(member,
      line("slashCreateWorkflow", "create a workflow new", () => broadcast({ type: "open_tools", open: "" })),
      line("slashWorkflowBuilder", "open the workflow editor builder 빌더", () => broadcast({ type: "open_tools", open: "" })),
    ),
    line("slashNewMessage", "send a new message dm direct msg", () => broadcast({ type: "open_compose" })),
    line("slashStatus", "update your status", () => broadcast({ type: "open_status" })),
    ...only(may.making !== "", line("slashCreateChannel", "create a channel new", () => broadcast({ type: "new_channel" }))),
    line("slashShortcuts", "view keyboard shortcuts keys", () => broadcast({ type: "open_shortcuts" })),
    line("slashAway", "set yourself as away", () => run("/away")),
    ...only(!guest, line("slashInviteWorkspace", "invite someone new to join this workspace people", () => broadcast({ type: "open_invite" }))),
  ];
  if (current && !(current.kind === "dm" && (current.person.me || current.person.bot)) && may.huddle(current.id)) {
    lines.push(line("slashHuddle", "start or join a call huddle 허들", () => broadcast({ type: "open_huddle", channel: current.id })));
  }
  if (channel && channel.member !== false && !channel.archived) {
    // Who adds people and apps here and leaves, sets its topic and renames it, as its details offer it.
    const adds = mayAddAndLeave(guest, { is_private: isPrivate(channel.id) }, frontline);
    lines.push(
      ...only(adds, line("slashLeave", "leave this channel part", () => run("/leave"))),
      line(mutedHere(channel.id) ? "slashUnmute" : "slashMute", "mute unmute this channel", () => run("/mute")),
      ...only(!guest,
        line("slashTopic", "edit this channel's topic", () => broadcast({ type: "edit_about", what: "topic", channel: channel.id })),
        line("slashPurpose", "edit this channel's description purpose", () => broadcast({ type: "edit_about", what: "purpose", channel: channel.id })),
      ),
      ...only(member, line("slashRename", "rename this channel", () => broadcast({ type: "edit_about", what: "name", channel: channel.id }))),
      line("slashNotify", "change this channel's notifications", () => broadcast({ type: "open_notify" })),
      ...only(adds,
        line("slashAddApps", "add agents and apps to this channel", () => details("apps")),
        line("slashInviteHere", "invite someone to this channel add people", () => broadcast({ type: "open_add_people", channel: channel.id })),
      ),
    );
  }
  // The words of its name on this screen find it too.
  return lines.map((one) => ({ ...one, keys: `${one.keys} ${t(one.word)}`.toLowerCase() }));
}
