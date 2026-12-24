// The words of a line the messenger wrote of a conversation — its topic, its
// description or its name changed, it was archived or brought back, a call in
// it —, said in the reader's language wherever the line is shown: the
// conversation, a list of them, the results of a search. Its own text, in
// English, is for apps and wherever a message is read as words alone.
import { viewWords } from "./AgentViews";
import { bridgeOf, bridgeWords } from "./BridgeLine";
import { namesTogether } from "./namesSaid";
import { orgSaid } from "./orgHere";
import type { RawMessage } from "./raw";
import { unseenName } from "./UserMention";
import type { Words } from "./words";

type Line = Pick<RawMessage, "subtype" | "text" | "topic" | "purpose" | "name" | "old_name" | "org" | "agent_views" | "metadata"> & {
  room?: { has_ended?: boolean };
  team?: string;
  // Whether the conversation is a private channel.
  locked?: boolean;
  // What stands for the channel's name (channelMark.tsx's AT), where the screen draws it.
  named?: string;
};

// A channel put in more of its organization's workspaces, or in all of them: the server's English words
// (internal/messenger/admin_channels.go) hold which — a public one's, that anyone there finds it now.
const IN_TEAMS = /^has added #(\S+) to (.+), (?:another|other) (.+) workspaces?\.(?: (Any) member of .*)?$/u;
const IN_ORG = /^has made #(\S+) available to all of (.+?)\.(?: (Any) member of .*)?$/u;

/** The line's words: with who did it, as the conversation says it, or without, where the name stands
 * over them; undefined for any other message. */
export function conversationLine(t: Words, line: Line, who?: string): string | undefined {
  const after = (prefix: string) => (line.text ?? "").replace(prefix, "");
  switch (line.subtype) {
    case "channel_topic": {
      const said = line.topic ?? after("set the channel topic: ");
      return who === undefined ? t("searchLineTopic", { said }) : t("lineTopic", { who, said });
    }
    case "channel_purpose": {
      const said = line.purpose ?? after("set the channel description: ");
      return who === undefined ? t("searchLinePurpose", { said }) : t("linePurpose", { who, said });
    }
    case "channel_name": {
      if (line.name === undefined) return undefined;
      const names = { old: line.old_name ?? "", name: line.name };
      return who === undefined ? t("searchLineRenamed", names) : t("lineRenamed", { who, ...names });
    }
    case "channel_teams": {
      const teams = IN_TEAMS.exec(line.text ?? ""), org = teams ? null : IN_ORG.exec(line.text ?? "");
      if (teams) {
        const said = { channel: line.named ?? teams[1]!, workspaces: namesTogether(teams[2]!.split(", ")), org: orgSaid(teams[3]!, line) };
        return who === undefined ? t("searchLineInTeams", said) : t(teams[4] && !line.locked ? "lineInTeams" : "lineInTeamsClosed", { who, ...said });
      }
      if (!org) return undefined;
      const said = { channel: line.named ?? org[1]!, org: orgSaid(org[2]!, line) };
      return who === undefined ? t("searchLineInOrg", said) : t(org[3] && !line.locked ? "lineInOrg" : "lineInOrgClosed", { who, ...said });
    }
    case "bot_add":
      return line.name === undefined ? undefined : t("lineIntegration", { app: line.name });
    case "channel_archive":
      return t("searchLineArchived");
    case "channel_unarchive":
      return t("searchLineUnarchived");
    case "mpim_name": {
      const name = line.name || line.old_name;
      if (!name) return undefined;
      if (who === undefined) return t(line.name ? "searchLineGroupNamed" : "searchLineGroupUnnamed", { name });
      return t(line.name ? "lineGroupNamed" : "lineGroupUnnamed", { who, name });
    }
    case "agent_views_added":
      return t("viewsAdded", { views: (line.agent_views ?? []).map((one) => viewWords(t, one)).join(", ") });
    case "slack_bridge": {
      const said = bridgeOf(line.metadata);
      return said && bridgeWords(t, said, who || unseenName());
    }
    case "huddle_thread":
      return t(line.room && !line.room.has_ended ? "huddleHappening" : "huddleHappened");
    default:
      return undefined;
  }
}
