// The box's commands ("/"): each with what it takes and what it does, and the
// workflows of the workspace before them. A command the messenger doesn't know
// is said to be none, its words staying in the box.
import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { readEvery } from "./every";
import type { Conversation } from "./Frame";
import { keep, keptJSON } from "./kept";
import { askLeave } from "./LeaveAsk";
import { runCommand, type Offers } from "./kit/useOffers";
import { broadcast } from "./liveBus";
import { nameOrder } from "./nameOrder";
import { remind, sayAlone } from "./remind";
import { KEPT } from "./askShare";
import { ANYONE, type SlashAction, type SlashMay } from "./slashActions";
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

// The messenger's own commands "/" lists by their names (the rest it lists by
// what they do, slashActions.ts), and the other names that find them.
const LISTED = ["archive", "collapse", "expand", "me", "open", "remind", "remove", "shrug", "who"];
// Those of them neither a guest nor a frontline member is offered: they
// archive no channel and take nobody out of one (guest.ts).
const MEMBERS_ONLY = ["archive", "remove"];
const ALSO: Record<string, string[]> = { open: ["join"], remove: ["kick"] };

type Where = {
  t: Words;
  current: Conversation | null;
  channels: { id: string; name: string; isPrivate?: boolean }[];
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
  { name: "leave", about: "cmdLeave", run: async (_, at) => (!(await askLeave(here(at))) ? null : ((await asked("conversations.leave", { channel: here(at) })) ?? (at.left(), null))) },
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
      broadcast({ type: "cli_sign_in", ticket, org: String(answer.org_name ?? "") });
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

// Those used, by when (the newest last): the most used and the most lately
// stand first at the top of the list — a line used often this morning above one
// used once a minute ago, and among those used as often the newest first. Each
// keeps its last uses; the list, the lines used latest.
const USED = "slash-used";
const USES_KEPT = 10;
const USED_KEPT = 25;
type Uses = Record<string, number[]>;
function readUses(): Uses {
  const kept = keptJSON<Uses | string[]>(USED, {});
  // Kept once as the last three, the newest first.
  return Array.isArray(kept) ? Object.fromEntries(kept.map((key, at) => [key, [Date.now() - (at + 1) * 1000]])) : kept;
}
const HOUR = 3600000;
const AGES: [number, number][] = [[4 * HOUR, 100], [24 * HOUR, 80], [72 * HOUR, 60], [168 * HOUR, 40], [720 * HOUR, 20], [2160 * HOUR, 10]];
const worth = (when: number, now: number) => AGES.find(([age]) => now - when < age)?.[1] ?? 0;
/** Notes a line as used now. */
export function noteSlash(key: string) {
  const uses = readUses();
  uses[key] = [...(uses[key] ?? []), Date.now()].slice(-USES_KEPT);
  const kept = Object.entries(uses).sort((a, b) => Math.max(...b[1]) - Math.max(...a[1])).slice(0, USED_KEPT);
  keep(USED, JSON.stringify(Object.fromEntries(kept)));
}
/** The keys used, the most used and the most lately first. */
function usedOrder(now = Date.now()): string[] {
  const scored = Object.entries(readUses()).map(([key, when]) => ({ key, score: when.reduce((sum, one) => sum + worth(one, now), 0), last: Math.max(...when) }));
  return scored.filter((one) => one.score > 0).sort((a, b) => b.score - a.score || b.last - a.last).map((one) => one.key);
}
const keyOf = (one: Slash) => one.key ?? one.workflow ?? (one.shortcut ? `${one.shortcut.app_id} ${one.shortcut.callback_id}` : `/${one.name}`);

const HANGUL = /[\u3131-\u318e\uac00-\ud7a3]/;

/** What "/" and some letters list: those used lately, then the workflows and the apps' shortcuts,
 * the messenger's commands listed by name, the apps' commands, then what can be done that is no
 * command — 25 lines at most, none the reader may not do (may). Letters find a line by a word that
 * begins with them, of its name or of what it does (Korean's anywhere in them); one whose name
 * begins with them comes first, a command written whole before any. Several words find a line whose
 * name has each of them; after a command's own name they are what it takes, and nothing is listed. */
export function slashes(t: Words, workflows: Slash[], offers: Offers, typed: string, actions: SlashAction[], language: string, may: SlashMay = ANYONE): Slash[] {
  const wanted = typed.toLowerCase().replace(/\s+/g, " ").trimEnd();
  const parts = wanted.split(" ");
  const [first] = parts;
  if (/\s/.test(typed) && (COMMANDS.some((one) => one.name === first) || offers.commands.some((one) => one.command === `/${first}`))) return [];
  const found = (words: string) => {
    const said = words.toLowerCase();
    return !wanted || (HANGUL.test(wanted) ? said.includes(wanted) : said.split(/[^\p{L}\p{N}#@]+/u).some((word) => word.startsWith(wanted)));
  };
  const order = nameOrder(language);
  const appNamed = (id: string) => offers.apps.find((one) => one.id === id)?.name ?? "";
  const imageOf = (id: string) => offers.apps.find((one) => one.id === id)?.image || undefined;
  const keys = new Map(actions.map((one) => [one.word as string, one.keys]));
  const listed = (one: Command) => LISTED.includes(one.name) && (!MEMBERS_ONLY.includes(one.name) || (!may.guest && !may.frontline));
  const lines: Slash[] = [
    ...workflows,
    ...offers.shortcuts.filter((one) => one.type === "global").map((one) => ({ name: one.name, about: one.description ?? "", app: appNamed(one.app_id), image: imageOf(one.app_id), shortcut: one })),
    ...COMMANDS.filter(listed).map((one) => ({ name: one.name, about: t(one.about), takes: one.takes && t(one.takes) })).sort((a, b) => a.name.localeCompare(b.name)),
    ...offers.commands.map((one) => ({ name: one.command.slice(1), about: one.description ?? "", takes: one.usage_hint, app: appNamed(one.app_id), image: imageOf(one.app_id) })),
    ...actions.map((one) => ({ name: t(one.word), about: "", action: () => (noteSlash(one.word), one.run()), key: one.word })).sort((a, b) => order(a.name, b.name)),
  ];
  const used = usedOrder();
  const command = (one: Slash) => !one.workflow && !one.shortcut && !one.action;
  const rank = (one: Slash) => {
    if (command(one) && one.name === wanted) return -1;
    const at = used.indexOf(keyOf(one));
    return at >= 0 ? at : one.name.toLowerCase().startsWith(wanted) && wanted ? used.length : used.length + 1;
  };
  // Each of several words begins one of the name's, in their order.
  const named = (name: string) => {
    let from = 0;
    const own = name.toLowerCase().split(/[^\p{L}\p{N}#@]+/u);
    return parts.every((part) => {
      const at = own.findIndex((word, place) => place >= from && (HANGUL.test(part) ? word.includes(part) : word.startsWith(part)));
      from = at + 1;
      return at >= 0;
    });
  };
  const all = (one: Slash) => [one.name, one.about, one.app ?? "", command(one) ? (ALSO[one.name] ?? []).join(" ") : "", keys.get(one.key ?? "") ?? ""].join(" ");
  return lines.filter((one) => (parts.length > 1 ? !command(one) && named(one.name) : found(all(one))))
    .map((one, at) => ({ one, at, rank: rank(one) })).sort((a, b) => a.rank - b.rank || a.at - b.at).map(({ one }) => one).slice(0, 25);
}

/** A text that is a command, run: why it couldn't be (null when it was);
 * undefined for words to send as they are. Every text that begins with "/" and a word is a command,
 * named by that word whatever its letters (an app's may hold digits); a space before the "/", or
 * after it, sends the words as they are. */
export function runSlash(text: string, at: Where): Promise<string | null> | undefined {
  const found = /^\/(\S+)(?:\s+([\s\S]*))?$/.exec(text.replace(/^​+/, "").trimEnd());
  if (!found) return undefined;
  const command = COMMANDS.find((one) => one.name === found[1]!.toLowerCase());
  if (command && LISTED.includes(command.name)) noteSlash(`/${command.name}`);
  if (command) return Promise.resolve(command.run(found[2] ?? "", at));
  const theirs = at.offers.commands.find((one) => one.command === `/${found[1]!.toLowerCase()}`);
  if (theirs) {
    noteSlash(theirs.command);
    return runCommand(theirs.command, found[2] ?? "", here(at)).then((why) => {
      if (why !== "app_not_listening" && why !== "app_did_not_answer") return why;
      // The app is off or silent: said to the one who typed it alone, the words kept in the box to send again.
      sayAlone(here(at), at.t("slashAppSilent", { command: theirs.command }));
      return KEPT;
    });
  }
  // A word to the one who typed it alone, in the conversation, the words kept in the box.
  sayAlone(at.current?.id ?? "", at.t("notACommand", { command: `/${found[1]}` }));
  return Promise.resolve(KEPT);
}
export type SlashWhere = Where;

/** What the box knows of commands: what "/" and some letters list, a
 * workflow of them started, and a text that is a command run. */
export type SlashBox = {
  list: (typed: string, language: string, may?: SlashMay) => Slash[];
  start: (workflow: string) => void;
  shortcut: (shortcut: { app_id: string; callback_id: string }) => void;
  run: (text: string) => Promise<string | null> | undefined;
  // The same for another conversation, with its own way out, star and details.
  in?: (current: Where["current"], own?: Partial<Pick<Where, "left" | "star" | "details">>) => SlashBox;
};
