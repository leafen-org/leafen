// The box's commands ("/"), as Slack's own: each with what it takes and what
// it does, and the workflows of the workspace before them. A command the
// messenger doesn't know is said to be none, its words staying in the box.
import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { readEvery } from "./every";
import type { Conversation } from "./Frame";
import { keep, keptJSON } from "./kept";
import { runCommand, type Offers } from "./kit/useOffers";
import { broadcast } from "./liveBus";
import { nameOrder } from "./nameOrder";
import { remind, sayAlone } from "./remind";
import { KEPT } from "./askShare";
import type { SlashAction } from "./slashActions";
import type { Word, Words } from "./words";

export type Slash = {
  // The command's name without its "/"; a workflow's is its own name, and a
  // line that is no command (action) its words.
  name: string;
  about: string;
  takes?: string;
  workflow?: string;
  image?: string;
  // A command or a shortcut of an app's, and the app's name.
  app?: string;
  shortcut?: { app_id: string; callback_id: string };
  // A line that does something at once when picked (slashActions.ts).
  action?: () => void;
  // What it is kept as among those used lately.
  key?: string;
};

// The messenger's own commands "/" lists by their names, as Slack's does
// (the rest it lists by what they do, slashActions.ts), and the other names
// that find them.
const LISTED = ["archive", "collapse", "expand", "me", "open", "remind", "remove", "shrug", "who"];
const ALSO: Record<string, string[]> = { open: ["join"], remove: ["kick"] };

type Where = {
  t: Words;
  current: Conversation | null;
  channels: { id: string; name: string }[];
  open: (id: string) => void;
  openPerson: (id: string) => Promise<string | null>;
  left: () => void;
  reload: () => void;
  details: (tab: "members" | "apps") => void;
  search: (text: string) => void;
  shortcuts: () => void;
  away: (away: boolean) => void;
  // Mutes the conversation or unmutes it: whether it is muted now, once that went.
  mute: (channel: string) => Promise<boolean | undefined>;
  star: () => void;
  say: (text: string) => void;
  offers: Offers;
};
type Command = { name: string; about: Word; takes?: Word; run: (rest: string, at: Where) => Promise<string | null> | string | null };

const asked = async (method: string, args: Record<string, string>): Promise<string | null> => {
  const answer = await callMethod(method, args);
  return answer.ok ? null : answer.error;
};
const peopleIn = (rest: string) => [...rest.matchAll(/<@([A-Z0-9]+)>/g)].map((one) => one[1]!);
const here = (at: Where) => at.current?.id ?? "";
const channelNamed = (rest: string, at: Where) => at.channels.find((one) => one.name === rest.trim().replace(/^#/, "").toLowerCase());
const write = (at: Where, text: string, channel = here(at)) => asked("chat.postMessage", { channel, text });

export const COMMANDS: Command[] = [
  { name: "active", about: "cmdActive", run: (_, at) => (at.away(false), null) },
  { name: "archive", about: "cmdArchive", run: async (_, at) => (await asked("conversations.archive", { channel: here(at) })) ?? (at.reload(), null) },
  { name: "away", about: "cmdAway", run: (_, at) => (at.away(true), null) },
  { name: "collapse", about: "cmdCollapse", run: (_, at) => (broadcast({ type: "fold_files", channel: here(at), open: false }), null) },
  { name: "expand", about: "cmdExpand", run: (_, at) => (broadcast({ type: "fold_files", channel: here(at), open: true }), null) },
  {
    name: "dm", about: "cmdDm", takes: "cmdDmTakes",
    run: async (rest, at) => {
      const [person] = peopleIn(rest);
      if (!person) return "user_not_found";
      const channel = await at.openPerson(person);
      const text = rest.replace(/<@[A-Z0-9]+>/, "").trim();
      return !channel ? "user_not_found" : text ? write(at, text, channel) : null;
    },
  },
  {
    name: "dnd", about: "cmdDnd", takes: "cmdDndTakes",
    run: (rest) => {
      const found = /^(\d+)\s*(h|시간|m|분)?/.exec(rest.trim());
      const minutes = found ? Number(found[1]) * (/^(h|시간)$/.test(found[2] ?? "") ? 60 : 1) : 60;
      return rest.trim() === "off" ? asked("dnd.endSnooze", {}) : asked("dnd.setSnooze", { num_minutes: String(minutes) });
    },
  },
  {
    name: "invite", about: "cmdInvite", takes: "cmdInviteTakes",
    run: (rest, at) => (peopleIn(rest).length ? asked("conversations.invite", { channel: here(at), users: peopleIn(rest).join(",") }) : "user_not_found"),
  },
  {
    name: "join", about: "cmdJoin", takes: "cmdJoinTakes",
    run: async (rest, at) => {
      const name = rest.trim().replace(/^#/, "").toLowerCase();
      const known = channelNamed(rest, at);
      const answer = known ? null : await readEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel", exclude_archived: "true" });
      const id = known?.id ?? (answer?.ok ? answer.items.find((one) => one.name === name)?.id : undefined);
      if (!id) return "channel_not_found";
      const why = known ? null : await asked("conversations.join", { channel: id });
      return why ?? (at.reload(), at.open(id), null);
    },
  },
  { name: "leave", about: "cmdLeave", run: async (_, at) => (await asked("conversations.leave", { channel: here(at) })) ?? (at.left(), null) },
  { name: "me", about: "cmdMe", takes: "cmdMeTakes", run: (rest, at) => (rest.trim() ? asked("chat.meMessage", { channel: here(at), text: rest.trim() }) : "no_text") },
  {
    name: "mute", about: "cmdMute",
    run: async (_, at) => {
      const on = await at.mute(here(at));
      if (on !== undefined) at.say(at.t(on ? "channelMutedToast" : "channelUnmutedToast"));
      return null;
    },
  },
  { name: "open", about: "cmdOpen", takes: "cmdJoinTakes", run: (rest, at) => COMMANDS.find((one) => one.name === "join")!.run(rest, at) },
  {
    name: "remove", about: "cmdRemove", takes: "cmdRemoveTakes",
    run: async (rest, at) => {
      const people = peopleIn(rest);
      if (!people.length) return "user_not_found";
      for (const user of people) {
        const why = await asked("conversations.kick", { channel: here(at), user });
        if (why) return why;
      }
      return null;
    },
  },
  { name: "remind", about: "cmdRemind", takes: "cmdRemindTakes", run: (rest, at) => remind(rest, at) },
  { name: "rename", about: "cmdRename", takes: "cmdRenameTakes", run: (rest, at) => asked("conversations.rename", { channel: here(at), name: rest.trim() }) },
  { name: "search", about: "cmdSearch", takes: "cmdSearchTakes", run: (rest, at) => (at.search(rest.trim()), null) },
  { name: "shortcuts", about: "cmdShortcuts", run: (_, at) => (at.shortcuts(), null) },
  { name: "shrug", about: "cmdShrug", takes: "cmdShrugTakes", run: (rest, at) => write(at, `${rest.trim()} ¯\\_(ツ)_/¯`.trim()) },
  {
    // The Slack CLI's login: the window that lets it in (apps/CliSignIn.tsx).
    name: "slackauthticket", about: "cmdSlackAuthTicket",
    run: async (rest) => {
      const ticket = rest.trim();
      const answer = await callMethod("apps.hosted.authTicket.ask", { ticket });
      if (!answer.ok) return answer.error;
      broadcast({ type: "cli_sign_in", ticket });
      return null;
    },
  },
  { name: "star", about: "cmdStar", run: (_, at) => (at.star(), null) },
  {
    name: "status", about: "cmdStatus", takes: "cmdStatusTakes",
    run: (rest) => {
      const [, emoji = "", text = ""] = /^\s*(:[^:\s]+:)?\s*([\s\S]*)$/.exec(rest) ?? [];
      const clear = rest.trim() === "clear" || !rest.trim();
      return asked("users.profile.set", { profile: JSON.stringify(clear ? { status_text: "", status_emoji: "", status_expiration: 0 } : { status_text: text.trim(), status_emoji: emoji || ":speech_balloon:", status_expiration: 0 }) });
    },
  },
  { name: "topic", about: "cmdTopic", takes: "cmdTopicTakes", run: (rest, at) => asked("conversations.setTopic", { channel: here(at), topic: rest.trim() }) },
  { name: "who", about: "cmdWho", run: (_, at) => (at.details("members"), null) },
];

// Those used lately, the newest first: they stand at the top of the list.
const USED = "slash-used";
const USED_KEPT = 3;
/** Notes a line as used now. */
export const noteSlash = (key: string) => keep(USED, JSON.stringify([key, ...keptJSON<string[]>(USED, []).filter((one) => one !== key)].slice(0, USED_KEPT)));
const keyOf = (one: Slash) => one.key ?? one.workflow ?? (one.shortcut ? `${one.shortcut.app_id} ${one.shortcut.callback_id}` : `/${one.name}`);

const HANGUL = /[\u3131-\u318e\uac00-\ud7a3]/;

/** What "/" and some letters list, as Slack's: those used lately, then the
 * workflows and the apps' shortcuts, the messenger's commands Slack lists by
 * name, the apps' commands, then what can be done that is no command — 25
 * lines at most. Letters find a line by a word that begins with them, of its
 * name or of what it does (Korean's anywhere in them); one whose name begins
 * with them comes first, a command written whole before any. */
export function slashes(t: Words, workflows: Slash[], offers: Offers, typed: string, actions: SlashAction[], language: string): Slash[] {
  const wanted = typed.toLowerCase();
  const found = (words: string) => {
    const said = words.toLowerCase();
    return !wanted || (HANGUL.test(wanted) ? said.includes(wanted) : said.split(/[^\p{L}\p{N}#@]+/u).some((word) => word.startsWith(wanted)));
  };
  const order = nameOrder(language);
  const appNamed = (id: string) => offers.apps.find((one) => one.id === id)?.name ?? "";
  const keys = new Map(actions.map((one) => [one.word as string, one.keys]));
  const lines: Slash[] = [
    ...workflows,
    ...offers.shortcuts.filter((one) => one.type === "global").map((one) => ({ name: one.name, about: appNamed(one.app_id), app: appNamed(one.app_id), shortcut: one })),
    ...COMMANDS.filter((one) => LISTED.includes(one.name)).map((one) => ({ name: one.name, about: t(one.about), takes: one.takes && t(one.takes) })).sort((a, b) => a.name.localeCompare(b.name)),
    ...offers.commands.map((one) => ({ name: one.command.slice(1), about: one.description ?? "", takes: one.usage_hint, app: appNamed(one.app_id) })),
    ...actions.map((one) => ({ name: t(one.word), about: "", action: () => (noteSlash(one.word), one.run()), key: one.word })).sort((a, b) => order(a.name, b.name)),
  ];
  const used = keptJSON<string[]>(USED, []);
  const command = (one: Slash) => !one.workflow && !one.shortcut && !one.action;
  const rank = (one: Slash) => {
    if (command(one) && one.name === wanted) return -1;
    const at = used.indexOf(keyOf(one));
    return at >= 0 ? at : one.name.toLowerCase().startsWith(wanted) && wanted ? used.length : used.length + 1;
  };
  return lines.filter((one) => found([one.name, one.about, command(one) ? (ALSO[one.name] ?? []).join(" ") : "", keys.get(one.key ?? "") ?? ""].join(" ")))
    .map((one, at) => ({ one, at, rank: rank(one) })).sort((a, b) => a.rank - b.rank || a.at - b.at).map(({ one }) => one).slice(0, 25);
}

/** A text that is a command, run: why it couldn't be (null when it was);
 * undefined for words to send as they are. As Slack's, every text that
 * begins with "/" and a word is a command, named by that word whatever its
 * letters (an app's may hold digits); a space before the "/", or after it,
 * sends the words as they are. */
export function runSlash(text: string, at: Where): Promise<string | null> | undefined {
  const found = /^\/(\S+)(?:\s+([\s\S]*))?$/.exec(text.replace(/^​+/, "").trimEnd());
  if (!found) return undefined;
  const command = COMMANDS.find((one) => one.name === found[1]!.toLowerCase());
  if (command && LISTED.includes(command.name)) noteSlash(`/${command.name}`);
  if (command) return Promise.resolve(command.run(found[2] ?? "", at));
  const theirs = at.offers.commands.find((one) => one.command === `/${found[1]!.toLowerCase()}`);
  if (theirs) return (noteSlash(theirs.command), runCommand(theirs.command, found[2] ?? "", here(at)));
  // As Slack's: a word to the one who typed it alone, in the conversation, the words kept in the box.
  sayAlone(at.current?.id ?? "", at.t("notACommand", { command: `/${found[1]}` }));
  return Promise.resolve(KEPT);
}
export type SlashWhere = Where;

/** What the box knows of commands: what "/" and some letters list, a
 * workflow of them started, and a text that is a command run. */
export type SlashBox = {
  list: (typed: string, language: string) => Slash[];
  start: (workflow: string) => void;
  shortcut: (shortcut: { app_id: string; callback_id: string }) => void;
  run: (text: string) => Promise<string | null> | undefined;
  // The same for another conversation, with its own way out, star and details.
  in?: (current: Where["current"], own?: Partial<Pick<Where, "left" | "star" | "details">>) => SlashBox;
};
