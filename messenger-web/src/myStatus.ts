// The reader's own status written as Slack writes it: drawn at once
// wherever it shows — the windows close at the press —, the server told
// after; refused, the status they had is drawn again and the refusal said.
import { act } from "./act";
import { broadcast } from "./liveBus";
import type { User } from "./usePeople";

export type StatusFields = { status_text: string; status_emoji: string; status_expiration: number; status_text_canonical?: string };

/** Sets it; whether the server took it. */
export function writeStatus(user: User | undefined, fields: StatusFields, more: Record<string, string> = {}): Promise<boolean> {
  const drawn: Record<string, string | number> = { status_text_canonical: "", ...fields };
  const had = (user?.profile ?? {}) as Record<string, string | number | undefined>;
  const before = Object.fromEntries(Object.keys(drawn).map((key) => [key, had[key] ?? (key === "status_expiration" ? 0 : "")]));
  if (user) broadcast({ type: "profile_drawn", id: user.id, profile: drawn });
  return act("users.profile.set", { profile: JSON.stringify(fields), ...more }, user ? () => broadcast({ type: "profile_drawn", id: user.id, profile: before }) : undefined);
}

/** Takes it off. */
export function clearStatus(user: User | undefined) {
  return writeStatus(user, { status_text: "", status_emoji: "", status_expiration: 0 });
}
