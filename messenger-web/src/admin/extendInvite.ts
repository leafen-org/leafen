// Giving an invitation that waits more time: its link is shown where the
// server sends no mail, and said to be done where the mail went.
import { broadcast } from "../liveBus";
import type { Words } from "../words";
import { callMethod, sayWhy } from "./adminCalls";

/** Whether it was given more time. */
export async function extendInvite(t: Words, say: (text: string) => void, id: string, email: string): Promise<boolean> {
  const answer = await callMethod("users.invites.extend", { invite_id: id });
  if (!answer.ok) return sayWhy(answer.error), false;
  if (answer.link) broadcast({ type: "invite_links", links: [{ email, ok: true, link: answer.link, mailed: answer.mailed === true }] });
  else say(t("adminExtended"));
  return true;
}
