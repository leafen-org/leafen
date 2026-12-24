// What the "Create new app" window offers to begin from: an agent (to help a
// desk, or to start from), an app that answers a command and what is said in
// channels, a manifest as it is, or the features picked one by one. Each begins
// with what the messenger itself runs: the scopes and events below are those
// its apps are given and told of.
import type { Manifest } from "../model";
import { eitherOf } from "../../namesSaid";
import type { Word, Words } from "../../words";

export type Begin = "agent" | "starter" | "manifest" | "scratch";
export type AgentKind = "help" | "basic";

/** What a template's review says of how it works: what starts it, what it
 * does, what the person sees. */
type HowItWorks = [Word, Word, Word];

const HOW: Record<"agent" | "starter" | "manifest", HowItWorks> = {
  agent: ["appHowAgentStarts", "appHowAgentDoes", "appHowAgentShows"],
  starter: ["appHowStarterStarts", "appHowStarterDoes", "appHowStarterShows"],
  manifest: ["appHowCustomStarts", "appHowCustomDoes", "appHowCustomShows"],
};

/** How an app works: a template's in its own words, one of a manifest as the
 * manifest has it — what it hears of, what its scopes read, and what its bot
 * may answer with —, in general words for what it says nothing of. */
export function howOf(t: Words, begin: "agent" | "starter" | "manifest", manifest: Manifest | null): [string, string, string] {
  const [starts, does, shows] = HOW[begin].map((word) => t(word)) as [string, string, string];
  if (begin !== "manifest" || !manifest) return [starts, does, shows];
  const { bot, user, events, workspace } = pickedOf(manifest);
  const heard = new Set([...events, ...workspace]), scopes = new Set([...bot, ...user]);
  const features = manifest.features ?? {};
  const said = (words: [boolean, Word][], otherwise: string) => {
    const those = words.flatMap(([is, word]) => (is ? [t(word)] : []));
    if (those.length === 0) return otherwise;
    const list = eitherOf(those);
    return t("appHowList", { list: list.charAt(0).toLocaleUpperCase() + list.slice(1) });
  };
  const channels = scopes.has("channels:history") || scopes.has("groups:history"), dms = scopes.has("im:history") || scopes.has("mpim:history");
  return [
    said([
      [Boolean(features.slash_commands?.length), "appHowOfCommands"], [Boolean(features.shortcuts?.length), "appHowOfShortcuts"], [heard.has("app_mention"), "appHowOfMentions"],
      [heard.has("message.channels") || heard.has("message.groups"), "appHowOfChannelMessages"], [heard.has("message.im") || heard.has("message.mpim"), "appHowOfDms"],
    ], starts),
    channels && dms ? t("appHowReadsBoth") : channels ? t("appHowStarterDoes") : dms ? t("appHowReadsDms") : does,
    said([[bot.includes("chat:write"), "appHowOfMessage"], [bot.includes("reactions:write"), "appHowOfReaction"], [Boolean(manifest.settings?.interactivity?.is_enabled), "appHowOfParts"]], shows),
  ];
}

/** The scopes and events an app begins with: its bot's, a person's, the
 * events its bot hears and those it hears for the people it acts for
 * ("Workspace events"). */
export type Picked = { bot: string[]; user: string[]; events: string[]; workspace: string[] };

const AGENT_BOT = ["app_mentions:read", "assistant:write", "channels:history", "chat:write", "groups:history", "im:history", "im:read", "im:write",
  "reactions:write", "reactions:read", "users:read"];
const AGENT_USER = ["channels:history", "channels:read", "groups:history", "groups:read", "im:history", "mpim:history", "users:read",
  "search:read.public", "search:read.private", "search:read.mpim", "search:read.im", "search:read.files", "search:read.users", "chat:write",
  "canvases:read", "canvases:write", "users:read.email"];
const AGENT_EVENTS = ["app_home_opened", "app_mention", "message.channels", "message.groups", "message.im"];

/** What each beginning picks. A help desk searches more of the workspace
 * than an agent one starts from (search:read). */
export function picked(begin: Begin, kind: AgentKind): Picked {
  switch (begin) {
    case "agent":
      return { bot: [...AGENT_BOT], user: kind === "basic" ? [...AGENT_USER.slice(0, 7), "search:read", ...AGENT_USER.slice(7)] : [...AGENT_USER], events: [...AGENT_EVENTS], workspace: [] };
    case "starter":
      return { bot: ["channels:history", "chat:write", "commands"], user: [], events: ["app_home_opened", "message.channels"], workspace: [] };
    default:
      return { bot: [], user: [], events: [], workspace: [] };
  }
}

/** The manifest a beginning makes, of its name and what was picked. */
export function manifestOf(begin: Begin, name: string, chosen: Picked): Manifest {
  const manifest: Manifest = {
    display_information: { name },
    features: { bot_user: { display_name: name, always_online: true } },
    oauth_config: { scopes: { bot: chosen.bot, ...(chosen.user.length ? { user: chosen.user } : {}) } },
    settings: { socket_mode_enabled: begin !== "scratch", ...(chosen.events.length + chosen.workspace.length
      ? { event_subscriptions: { ...(chosen.events.length ? { bot_events: chosen.events } : {}), ...(chosen.workspace.length ? { user_events: chosen.workspace } : {}) } } : {}) },
  };
  if (begin === "agent") {
    manifest.features = { ...manifest.features, app_home: { home_tab_enabled: false, messages_tab_enabled: true, messages_tab_read_only_enabled: false }, agent_view: { suggested_prompts: [] } };
  }
  if (begin === "starter") {
    manifest.features = {
      ...manifest.features,
      app_home: { home_tab_enabled: true, messages_tab_enabled: false, messages_tab_read_only_enabled: true },
      shortcuts: [{ name: "Run sample shortcut", type: "global", callback_id: "sample_shortcut_id", description: "Runs a sample shortcut" }],
      slash_commands: [{ command: "/sample-command", description: "Runs a sample command", should_escape: false }],
    };
    manifest.settings = { ...manifest.settings, interactivity: { is_enabled: true } };
  }
  if (!chosen.bot.length) {
    // An app with no bot scope has no bot: a bot without one is refused.
    const { bot_user: _bot, ...rest } = manifest.features ?? {};
    manifest.features = rest;
  }
  return manifest;
}

/** The manifest "Paste a manifest" begins with. */
export const FIRST_MANIFEST = `{
    "display_information": {
        "name": "Demo App"
    },
    "settings": {
        "org_deploy_enabled": false,
        "socket_mode_enabled": false,
        "token_rotation_enabled": false
    }
}
`;

/** The scopes and events a manifest picks, as its review counts them. */
export function pickedOf(manifest: Manifest): Picked {
  const heard = manifest.settings?.event_subscriptions;
  return { bot: manifest.oauth_config?.scopes?.bot ?? [], user: manifest.oauth_config?.scopes?.user ?? [], events: heard?.bot_events ?? [], workspace: heard?.user_events ?? [] };
}

/** What an app may be called: letters and digits, of any script people write
 * in, spaces, dashes and parentheses, 35 at most. Its bot begins with the
 * same name, which the server takes by the same letters (appdoc.Username). */
export const MOST_NAME = 35;
export const nameAllowed = (name: string) => /^[\p{L}\p{M}\p{Nd}\u200c\u200d ()-]*$/u.test(name);
