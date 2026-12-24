// The messenger's line of a bridged channel, in each reader's own language:
// that it was joined to the other side, that it stopped and why, that it goes on
// again, that messages from there came late, or that it was left. What the
// server tells of it is in the line's metadata (bridge_state.go).
import { sentences, type Word, type Words } from "./words";

/** The line's kind among a conversation's own. */
export const BRIDGE = "slack_bridge";

export type BridgeSaid = { state: string; channel: string; why: string; count: number; unread: boolean; user: string };

/** What a message's metadata tells of a bridged channel, if it is such a line. */
export function bridgeOf(metadata: unknown): BridgeSaid | undefined {
  const about = metadata as { event_type?: string; event_payload?: Partial<BridgeSaid> } | undefined;
  if (about?.event_type !== BRIDGE) return undefined;
  const { state = "", channel = "", why = "", count = 0, unread = false, user = "" } = about.event_payload ?? {};
  return { state, channel, why, count, unread, user };
}

const WHYS: Record<string, Word> = {
  not_in_channel: "bridgeWhyOut",
  channel_not_found: "bridgeWhyOut",
  is_archived: "bridgeWhyArchived",
  turned_away: "bridgeWhyTurned",
};

/** The line's words; `who` names whoever joined or left it. */
export function bridgeWords(t: Words, said: BridgeSaid, who: string): string {
  const { channel, count } = said;
  switch (said.state) {
    case "joined":
      return t("bridgeJoined", { who, channel });
    case "stopped":
      return sentences(t, [t("bridgeStopped", { channel }), t(WHYS[said.why] ?? "bridgeWhyApp"), t("bridgeWaits")]);
    case "back":
      return sentences(t, [t("bridgeBack", { channel }), said.unread ? t("bridgeMissedUnread") : count > 0 ? t("bridgeMissedCame", { count }) : ""].filter(Boolean));
    case "filled":
      return t("bridgeFilled", { channel, count });
    default:
      return t("bridgeLeft", { who, channel });
  }
}
