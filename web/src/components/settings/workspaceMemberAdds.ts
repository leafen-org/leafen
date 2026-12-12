import type { TFunction } from "i18next";
import { inviteMail } from "@/lib/inviteMail";
import { fetchRuntimeConfig, refreshRuntimeConfig } from "@/lib/runtimeConfigService";

type MemberAddOutcome = { invited: boolean; inviteEmail: boolean; requested: boolean; signupToken?: string; mailFailed?: boolean };

/** What an add says, and — where its invitations' mail was sent — what it says instead once their rows read that the mail
 *  failed (`mailed`, the addresses): the server tries the mail at once, but its answer may come after the add's. */
export type MemberAddNotice = { text: string; mailFailedText?: string; mailed?: readonly string[] };

/** Adds each address in turn, one request each, with the role the dialog picked, and words what happened the
 *  same way wherever "멤버 추가하기" opens: the dialog keeps the ones not done. */
export async function addWorkspaceMembers(
  addMember: (email: string, message?: string, restricted?: boolean) => Promise<MemberAddOutcome | { failed: string } | null>,
  t: TFunction<"workspaceSettingsDialog">,
  emails: string[],
  message: string,
  // People picked by name, with no address (the dialog's "user:<id>" keys), added by their account.
  people: readonly { userId: string }[] = [],
  addMemberById?: (userId: string, restricted?: boolean) => Promise<MemberAddOutcome | { failed: string } | null>,
  // The role picked: 제한된 멤버, else 멤버.
  restricted = false,
): Promise<{ added: string[]; error: string; notice: string; follow?: MemberAddNotice; signupToken?: string }> {
  const added: string[] = [];
  let last: (MemberAddOutcome & { email: string }) | null = null;
  // Invitations no mail carried, whose links are to be handed on, and those whose mail went.
  let unmailed = 0;
  const mailed: string[] = [];
  for (const email of emails) {
    const outcome = await addMember(email, message || undefined, restricted);
    // The reason the server gave, when it gave one (2026-11-06: a deactivated person read "couldn't add").
    if (!outcome || "failed" in outcome) return { added, error: (outcome && outcome.failed) || t("memberAddFailed"), notice: "" };
    added.push(email);
    last = { email, ...outcome };
    if (outcome.invited && (!outcome.inviteEmail || outcome.mailFailed)) unmailed += 1;
    else if (outcome.invited) mailed.push(email.trim().toLowerCase());
  }
  for (const { userId } of people) {
    const outcome = addMemberById ? await addMemberById(userId, restricted) : null;
    if (!outcome || "failed" in outcome) return { added, error: (outcome && outcome.failed) || t("memberAddFailed"), notice: "" };
    added.push(`user:${userId}`);
    last = { email: "", ...outcome };
  }
  const done = (notice: string, mailFailedText?: string) => ({ added, error: "", notice,
    ...(notice ? { follow: { text: notice, ...(mailFailedText && mailed.length ? { mailFailedText, mailed } : {}) } } : {}) });
  if (!last) return done("");
  // An address no account has is invited.
  // Several invited where no mail carried their links say so, and where the links are: the list's
  // pending rows (a server without mail said only "2명을 … 초대했습니다").
  if (added.length > 1) {
    if (last.requested) return done(t("membersRequestedMany", { count: added.length }));
    return done(t(unmailed ? "membersAddedManyHandLinks" : "membersAddedMany", { count: added.length }),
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
  invited: { email: string; inviteEmail: boolean; signupToken?: string; mailFailed?: boolean },
): Promise<{ notice: string; signupToken?: string }> {
  // Whether the mail went, and with its link, as the share window says it (lib/inviteMail.ts): one a server that
  // sends mail (read again now) didn't send is one the limits held back; one it tried and couldn't send failed,
  // as its pending row says (2026-12-09: the line above said "보냈습니다" over a row saying it wasn't sent).
  const { config } = invited.inviteEmail ? await fetchRuntimeConfig() : await refreshRuntimeConfig();
  const mail = inviteMail(invited.inviteEmail || config.emailRecoveryAvailable,
    invited.inviteEmail ? (invited.mailFailed ? "failed" : "") : "limited");
  // One line: who was invited and, where no mail carries
  // the link, that it is to be handed on — the toast's own "링크 복사" copies
  // it (2026-11-15: five sentences spread across the window's width).
  const notice = t(mail === "sent" ? "memberInvitedMailed" : mail === "sentWithoutLink" ? "memberInvitedMailedNoLink"
    : mail === "limited" ? "memberInvitedMailLimited" : mail === "failed" ? "memberInvitedMailFailed" : "memberInvited",
  { email: invited.email });
  return mail === "sent" || !invited.signupToken ? { notice } : { notice, signupToken: invited.signupToken };
}
