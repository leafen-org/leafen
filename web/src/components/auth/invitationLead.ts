import type { SignupInvitation } from "@/authWire.generated";
import { workspaceNameAfter } from "@/lib/welcomePage";

/**
 * asksToJoin: a teamspace's link, which lets someone new ask to join rather than join.
 * pageId: the page a guest invite link opens on once its person is in (useSignupInvitation.ts).
 * service, serviceName: the service whose own invitation it is, by its name and in the server's words;
 * workspaceName is then what it invites to there, where the service says, and place its place, which opens next.
 */
export type InvitationDetails = {
  inviterName: string; workspaceName: string; pageTitle: string; message: string; asksToJoin?: boolean; pageId?: string;
  service?: string; serviceName?: string; place?: string;
};

/** What the sign-in page shows of an invitation the server read. */
export function invitationDetailsOf({ inviterName, workspaceName, pageTitle, message, asksToJoin, pageId, service, serviceName, place }: SignupInvitation): InvitationDetails {
  return { inviterName, workspaceName, pageTitle, message, asksToJoin, pageId, service, serviceName, place };
}

/**
 * Who invited and to what, as far as it knows: the lead's first sentence under
 * the short heading, so a long place's name wraps in the lead, not in the
 * middle of the heading's words.
 */
export function invitationLead(details: InvitationDetails, t: (key: string, options?: Record<string, string>) => string) {
  const page = details.pageTitle.trim();
  const service = details.service
    ? t(`common:appPeople.passwords.serviceNames.${details.service}`, { defaultValue: details.serviceName ?? details.service }) : "";
  // The drive's is to a file or folder shared with its person, which no one joins.
  if (details.service === "drive" && details.inviterName && details.workspaceName) {
    return t("authGate:invitationLeadSharedBy", { inviter: details.inviterName, place: details.workspaceName, service });
  }
  const place = page || details.workspaceName || service;
  // A workspace still named as it was made, after who invited, says them once; a page always says who, whatever its title holds.
  const saysWho = !page && place === workspaceNameAfter(details.inviterName);
  if (details.inviterName && place && !saysWho) return t(page ? "authGate:invitationLeadPageBy" : "authGate:invitationLeadBy", { inviter: details.inviterName, place });
  return place ? t("authGate:invitationLeadTo", { place }) : "";
}
