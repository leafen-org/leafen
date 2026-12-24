// Someone invited by address is a person of the workspace before they come.
// As they come, what was theirs is the one's who came, and the invited one
// is no more; an invitation taken back takes them out. The live line says
// who is gone and who came in their place, and each screen puts the one for
// the other where they stand — in its people, its conversations and the
// messages it shows —, reading nothing: people come one after another while
// a whole workspace has it open.
import type { WorkspaceChangedEvent } from "./invitesWire.generated";
import type { LiveEvent } from "./live";
import type { UserObject } from "./usersWire.generated";

/** The invited who are there no more, and who came in their place (none:
 * their invitations were taken back). */
export type InviteesGone = { ids: string[]; came?: UserObject };

/** What an event says of the invited; null for any other, and where it
 * doesn't say who (a guest isn't told of someone they don't see any more) —
 * the workspace is read again then. */
export function inviteesGone(event: LiveEvent): InviteesGone | null {
  if (event.type !== "workspace_changed" || !Array.isArray(event.invitees) || event.invitees.length === 0) return null;
  return { ids: event.invitees.map(String), came: (event as WorkspaceChangedEvent).user };
}

/** What is shown or kept — a message, a list of them, a conversation —
 * naming who came in place of the invited; the very same where none of them
 * is named in it. */
export function withWhoCame<T>(kept: T, gone: InviteesGone): T {
  const came = gone.came?.id;
  if (!came || !kept) return kept;
  if (Array.isArray(kept)) {
    const next = kept.map((one) => withWhoCame(one, gone));
    return next.some((one, at) => one !== kept[at]) ? (next as T) : kept;
  }
  const words = JSON.stringify(kept);
  const now = gone.ids.reduce((all, id) => all.replaceAll(id, came), words);
  return now === words ? kept : (JSON.parse(now) as T);
}
