// The bot's line where people were added to a direct message with its history,
// in each reader's own language: in the conversation the messages left, who
// moved some of them to the one with whom (pressed, it opens); in the one they
// came to, that they came from a previous one. What the server tells of it is
// in the line's metadata (dm_add_people.go).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { broadcast } from "./liveBus";
import { namesTogether } from "./namesSaid";
import type { Words } from "./words";

export type Moved = { out: boolean; user: string; conversation: string; people: string[] };

/** What a message's metadata tells of history moved, if it is such a line. */
export function movedOf(metadata: unknown): Moved | undefined {
  const about = metadata as { event_type?: string; event_payload?: { user?: string; conversation?: string; people?: unknown } } | undefined;
  const kind = about?.event_type;
  if (kind !== "conversation_history_moved" && kind !== "conversation_history_moved_in") return undefined;
  const payload = about?.event_payload ?? {};
  const people = Array.isArray(payload.people) ? payload.people.filter((one): one is string => typeof one === "string") : [];
  return { out: kind === "conversation_history_moved", user: payload.user ?? "", conversation: payload.conversation ?? "", people };
}

export function MovedLine(props: { t: Words; language: string; moved: Moved; names: Record<string, string>; me: string }) {
  const { t, moved, names } = props;
  const who = (
    <button type="button" className="m-link-button m-plain-weight" onClick={() => broadcast({ type: "open_profile", user: moved.user })}>
      {names[moved.user] ?? moved.user}
    </button>
  );
  const others = moved.people.filter((id) => id !== props.me).map((id) => names[id] ?? id);
  const where = (
    <button type="button" className="m-link-button m-plain-weight" onClick={() => broadcast({ type: "open_message", channel: moved.conversation })}>
      {namesTogether(others)}
    </button>
  );
  return <span>{sentencePlaces({ user: who, to: where }, ({ user, to }) => (moved.out ? t("historyMovedOut", { user, to }) : t("historyMovedIn", { user })))}</span>;
}
