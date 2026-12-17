import type { TFunction } from "i18next";
import { inviteMail, inviteMailTime } from "@/lib/inviteMail";
import { fetchRuntimeConfig, refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import type { WorkspaceMemberAdd } from "@/lib/workspacePeopleService";
import type { WorkspaceMemberAdded } from "./useWorkspacePeople";

/** What an add says, and — where its invitations' mail was sent — what it says instead once their rows read that the mail
 *  failed (`mailed`, the addresses): the server tries the mail at once, but its answer may come after the add's. */
export type MemberAddNotice = { text: string; mailFailedText?: string; mailed?: readonly string[] };

/** Adds each address in turn, one request each, with the role the dialog picked, and words what happened the
 *  same way wherever "멤버 추가하기" opens: the dialog keeps the ones not done. */
export async function addWorkspaceMembers(
  addMembers: (adds: readonly WorkspaceMemberAdd[], message?: string, restricted?: boolean) => Promise<{ outcomes: WorkspaceMemberAdded[]; failed: string }>,
  t: TFunction<"workspaceSettingsDialog">,
  emails: string[],
  message: string,
  // People picked by name, with no address (the dialog's "user:<id>" keys), added by their account.
  people: readonly { userId: string }[] = [],
  // The role picked: 제한된 멤버, else 멤버.
  restricted = false,
): Promise<{ added: string[]; invited: string[]; error: string; notice: string; follow?: MemberAddNotice; signupToken?: string }> {
  const { outcomes, failed } = await addMembers(
    [...emails.map((email) => ({ email })), ...people.map(({ userId }) => ({ userId }))], message || undefined, restricted);
  const added = [...emails, ...people.map(({ userId }) => `user:${userId}`)].slice(0, outcomes.length);
  const invited = emails.filter((_, index) => outcomes[index]?.invited);
  // The reason the server gave, when it gave one (2026-11-06: a deactivated person read "couldn't add").
  if (failed) return { added, invited, error: failed, notice: "" };
  // Invitations no mail carried, whose links are to be handed on, and those whose mail went.
  const unmailed = outcomes.some((outcome) => outcome.invited && (!outcome.inviteEmail || outcome.mailFailed));
  const mailed = emails.filter((_, index) => outcomes[index].invited && outcomes[index].inviteEmail && !outcomes[index].mailFailed)
    .map((email) => email.trim().toLowerCase());
  // Those past the limits on invitation mail are mailed in turn: when the last of them is.
  const mailsUntil = Math.max(0, ...outcomes.map((outcome) => outcome.mailWaitsUntil ?? 0));
  const lastOutcome = outcomes.at(-1);
  const last = lastOutcome ? { email: people.length ? "" : emails.at(-1) ?? "", ...lastOutcome } : null;
  const done = (notice: string, mailFailedText?: string) => ({ added, invited, error: "", notice,
    ...(notice ? { follow: { text: notice, ...(mailFailedText && mailed.length ? { mailFailedText, mailed } : {}) } } : {}) });
  if (!last) return done("");
  // An address no account has is invited.
  // Several invited where no mail carried their links say so, and where the links are: the list's
  // pending rows (a server without mail said only "2명을 … 초대했습니다").
  if (added.length > 1) {
    if (last.requested) return done(t("membersRequestedMany", { count: added.length }));
    return done(unmailed ? t("membersAddedManyHandLinks", { count: added.length })
      : mailsUntil ? t("membersAddedManyMailLater", { count: added.length, time: inviteMailTime(mailsUntil) }) : t("membersAddedMany", { count: added.length }),
      t("membersAddedManyHandLinks", { count: added.length }));
  }
  if (last.requested) return done(t("memberRequestSent", { email: last.email }));
  if (!last.invited) return done("");
  const said = await invitationNotice(t, last);
  return { ...done(said.notice, t("memberInvitedMailFailed", { email: last.email })), ...said };
}

/** What one invitation says, wherever it was made — added by address, or a member's request to add the address
 *  approved: who was invited, whether the mail went, and the link to hand on where none carries it. */
export async function invitationNotice(
  t: TFunction<"workspaceSettingsDialog">,
  invited: { email: string; inviteEmail: boolean; signupToken?: string; mailFailed?: boolean; mailWaitsUntil?: number },
): Promise<{ notice: string; signupToken?: string }> {
  // Whether the mail went, and with its link, as the share window says it (lib/inviteMail.ts): one a server that
  // sends mail (read again now) didn't send is one the limits held back; one that waits its turn says when it goes;
  // one it tried and couldn't send failed, as its pending row says (2026-12-09: the line above said "보냈습니다"
  // over a row saying it wasn't sent).
  const { config } = invited.inviteEmail ? await fetchRuntimeConfig() : await refreshRuntimeConfig();
  const mail = inviteMail(invited.inviteEmail || config.emailRecoveryAvailable,
    invited.inviteEmail ? (invited.mailFailed ? "failed" : invited.mailWaitsUntil ? "waiting" : "") : "limited");
  // One line: who was invited and, where no mail carries
  // the link, that it is to be handed on — the toast's own "링크 복사" copies
  // it (2026-11-15: five sentences spread across the window's width).
  const notice = t(mail === "sent" ? "memberInvitedMailed" : mail === "sentWithoutLink" ? "memberInvitedMailedNoLink"
    : mail === "waiting" ? "memberInvitedMailLater" : mail === "limited" ? "memberInvitedMailLimited"
      : mail === "failed" ? "memberInvitedMailFailed" : "memberInvited",
  { email: invited.email, time: inviteMailTime(invited.mailWaitsUntil ?? Date.now()) });
  return mail === "sent" || !invited.signupToken ? { notice } : { notice, signupToken: invited.signupToken };
}
