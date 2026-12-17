import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AccessRequest } from "@/accessRequestWire.generated";
import { useCopyNotice } from "@/lib/copyNotice";
import { useProductToast } from "@/lib/productToast";
import { serverUrl } from "@/lib/serverOrigin";
import { listAllWorkspaceInvitations } from "@/lib/workspaceMemberDirectoryTransport";
import type { Session } from "@/types";
import { invitationNotice } from "./workspaceMemberAdds";

// When an invitation's toast reads again what became of its mail, which the server tries after answering:
// within the while a share's words follow their mail too (TopBarShareInviteDraft).
const MAIL_FOLLOW_MS = [2_000, 5_000, 9_000, 15_000];

/**
 * What an invitation's toast reads again a while after it shows: `failed` says whether the mail the server
 * then tried failed — with the link to hand on, where one invitation's is — or null once there is nothing to
 * follow (taken up, cancelled, not to be read); a failure says `failedNotice` in the toast's place, as the
 * invitation's row says it (2026-12-09: "보냈습니다" over a row saying it wasn't sent).
 */
export type InvitationMailFollow = {
  failed: () => Promise<{ signupToken?: string } | false | null>;
  failedNotice: string;
};

/**
 * The toast an invitation leaves, wherever it was made: who was invited and,
 * where no mail carries the link, its "링크 복사", kept till it is closed — gone
 * after five seconds, it was to be found again in the list (a home server
 * sends no mail, the link its one way); else the way to who was added or is
 * waiting, where there is one.
 */
export function useInvitationToast() {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { t: tSidebar } = useTranslation("sidebar");
  const { dismissMessage, notify } = useProductToast();
  const copyNotice = useCopyNotice();
  return useCallback((notice: string, signupToken?: string, onOpenPeople?: () => void, follow?: InvitationMailFollow) => {
    if (!notice) return;
    const show = (words: string, token?: string) => notify(words, "default", token
      ? { label: t("inviteLinkCopy"), onClick: () => void copyNotice(serverUrl(`/#invitation=${encodeURIComponent(token)}`), t("inviteLinkCopied")),
        autoDismissMs: null, dismissible: true }
      : onOpenPeople ? { label: tSidebar("people"), onClick: onOpenPeople } : undefined);
    show(notice, signupToken);
    if (!follow) return;
    void (async () => {
      const started = Date.now();
      for (const at of MAIL_FOLLOW_MS) {
        await new Promise((resolve) => window.setTimeout(resolve, Math.max(0, started + at - Date.now())));
        const failed = await follow.failed().catch(() => null);
        if (failed === null) return;
        if (!failed) continue;
        dismissMessage(notice);
        show(follow.failedNotice, failed.signupToken);
        return;
      }
    })();
  }, [copyNotice, dismissMessage, notify, t, tSidebar]);
}

/**
 * The follow of invitations made by address, by the workspace's waiting invitations as its people list reads them:
 * `mailed`, the addresses whose mail went to be sent, lower-case; one alone hands on its own link once it failed.
 */
export function invitationsMailFollow(session: Session, workspaceId: string, mailed: readonly string[], failedNotice: string): InvitationMailFollow | undefined {
  if (!mailed.length || !failedNotice) return undefined;
  return {
    failedNotice,
    failed: async () => {
      const invitations = await listAllWorkspaceInvitations(session, workspaceId);
      const waiting = invitations.filter((invitation) => mailed.includes(invitation.email.toLowerCase()));
      if (!waiting.length) return null;
      const failed = waiting.find((invitation) => invitation.mailFailed);
      if (!failed) return false;
      return mailed.length === 1 && failed.signupToken ? { signupToken: failed.signupToken } : {};
    },
  };
}

/**
 * A member's request to add an address, approved, says what adding the address directly says (invitationNotice) —
 * and, as the invitation's row does, that its mail failed when the server's try, after the approval's answer,
 * couldn't send it: the request is read again a while.
 */
export function useApprovedRequestToast(session: Session) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useInvitationToast();
  return useCallback(async (decided: AccessRequest | null) => {
    if (!decided || decided.kind !== "member" || decided.status !== "approved" || !decided.invited) return;
    const email = decided.principalLabel || decided.principalId || "";
    const said = await invitationNotice(t, {
      email, inviteEmail: Boolean(decided.inviteEmail), signupToken: decided.signupToken, mailFailed: decided.mailFailed,
      mailWaitsUntil: decided.mailWaitsUntil,
    });
    toast(said.notice, said.signupToken, undefined, !decided.inviteEmail || decided.mailFailed || decided.mailWaitsUntil ? undefined : {
      failedNotice: t("memberInvitedMailFailed", { email }),
      failed: async () => {
        const list = await api.readAccessRequests(session, decided.workspaceId, [decided.id]);
        const now = list.requests.find((request) => request.id === decided.id);
        // Taken up or cancelled meanwhile, or no longer to be read: what was said stands.
        if (!now?.invited) return null;
        return now.mailFailed ? { signupToken: now.signupToken ?? decided.signupToken } : false;
      },
    });
  }, [session, t, toast]);
}
