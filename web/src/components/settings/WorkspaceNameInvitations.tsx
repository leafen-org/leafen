import { type FormEvent, type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { serverUrl } from "@/lib/serverOrigin";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { errorField } from "@/lib/errorField";
import type { Session } from "@/types";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import dialogCss from "./WorkspaceAddMembersDialog.module.css";
import phoneCss from "./WorkspaceNameInvitationsPhone.module.css";
import { useCopyNotice } from "@/lib/copyNotice";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import { unitsLeft } from "@/lib/serverClock";
import { useReadWhileReady } from "@/lib/useReadWhileReady";
import { ownWords } from "@/lib/textDirection";
import { copyParts } from "../../../../shared-web/src/copyParts";

type NameInvitation = { id: string; name: string; token: string; expiresAt: number; createdAt: number; restricted?: boolean };

const invitationsPath = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/name-invitations`;
const DAY = 24 * 60 * 60 * 1000;
const linkOf = (token: string) => serverUrl(`/#invitation=${encodeURIComponent(token)}`);

/**
 * Inviting by name, for the workspace's owner (internal/app/workspace_name_invitations.go):
 * one link for one person, used once, for seven days, with no email; opening
 * it asks only a name, filled with this one. The role it brings is the one the
 * window has chosen (WorkspaceAddMembersRole), shown over the name where there
 * is more than one; the waiting ones are listed with their role there and
 * their days left, to copy again or cancel.
 */
export function WorkspaceNameInvitations({ session, workspaceId, memberNames = [], phone = false, restricted = false, role = null }: {
  session: Session;
  workspaceId: string;
  /** The invitation brings a restricted member. */
  restricted?: boolean;
  /** The window's role choice, where it has more than one role to give; each waiting one then says its role. */
  role?: ReactNode;
  /** The names of the people here, to say when the one typed is already one of them. */
  memberNames?: readonly string[];
  /** On a touch screen's "멤버 추가" screen: its rows and side room (WorkspaceNameInvitationsPhone.module.css). */
  phone?: boolean;
}) {
  const css = phone ? phoneCss : dialogCss;
  const { t } = useTranslation("workspaceSettingsDialog");
  const [invitations, setInvitations] = useState<NameInvitation[]>([]);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const notice = useCopyNotice();
  // Someone here by the same name is told apart by when they joined (the @
  // menu's "가입" time); the inviter learns of it here, not when choosing
  // between the two later.
  const typedName = name.trim().normalize("NFC").toLocaleLowerCase();
  const sameName = Boolean(typedName) && memberNames.some((member) => member.trim().normalize("NFC").toLocaleLowerCase() === typedName);

  const load = useCallback(() => request<{ invitations: NameInvitation[] }>(invitationsPath(workspaceId), {}, session)
    .then((value) => setInvitations(value.invitations), (failure) => setError(settingsErrorMessage(failure, t("nameInviteFailed")))),
  [session, t, workspaceId]);
  // Someone joining with a link changes who is here, and the workspace's
  // change check says so: the list is read again, with the members'
  // (2026-10-27: a used link stayed "7일 남음").
  const accessRevision = useAccessRevision();
  useEffect(() => { void load(); }, [accessRevision, load]);
  // One another owner cancelled is said by nothing else: its link isn't left here to copy.
  const changes = useRef(0);
  useReadWhileReady(invitations.length > 0, async (signal) => {
    const before = changes.current;
    const now = await request<{ invitations: NameInvitation[] }>(invitationsPath(workspaceId), { signal }, session).catch(() => null);
    if (now && !signal.aborted && before === changes.current) setInvitations(now.invitations);
  });

  function copy(invitation: NameInvitation, writing?: Promise<boolean>) {
    // The row's button keeps its words while a toast says the link was copied.
    return notice(linkOf(invitation.token), t("inviteLinkCopied"), undefined, writing);
  }

  async function invite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name.trim()) return;
    changes.current += 1;
    setBusy(true);
    setError("");
    const making = request<NameInvitation>(invitationsPath(workspaceId), {
      method: "POST", body: JSON.stringify({ name: name.trim(), restricted }),
    }, session);
    // Safari lets a click copy only what it starts copying during the click,
    // so the link still being made goes to the clipboard as a promise, the
    // one way every screen puts a part still being made there (copyParts.ts).
    const writing = copyParts({ "text/plain": making.then((made) => linkOf(made.token)) });
    try {
      const made = await making;
      setName("");
      setInvitations((current) => [...current, made]);
      await copy(made, writing);
    } catch (failure) {
      // Those by name fill a list of their own, the one below, not the people's waiting invitations.
      setError(errorField(failure, "code") === workspaceMembershipErrorCodes.memberInvitationsFull ? t("nameInviteFull")
        : settingsErrorMessage(failure, t("nameInviteFailed")));
    } finally {
      changes.current += 1;
      setBusy(false);
    }
  }

  async function cancel(invitation: NameInvitation) {
    changes.current += 1;
    setBusy(true);
    try {
      await request<void>(`${invitationsPath(workspaceId)}/${encodeURIComponent(invitation.id)}`, { method: "DELETE" }, session);
      setInvitations((current) => current.filter((item) => item.id !== invitation.id));
    } catch (failure) {
      // One used or cancelled elsewhere meanwhile waits no more: the list as the server has it says so.
      const status = errorField(failure, "status");
      if (status === 404 || status === 409) await load();
      else setError(settingsErrorMessage(failure, t("nameInviteFailed")));
    } finally {
      changes.current += 1;
      setBusy(false);
    }
  }

  const waiting = invitations.filter((invitation) => invitation.expiresAt > Date.now());
  return (
    <div className={css.nameInvite} role="region" aria-label={t("nameInviteTitle")} data-name-invitations>
      <p className={css.hint}>{t("nameInviteDescription")}</p>
      {role}
      <form className={css.nameInviteForm} onSubmit={(event) => void invite(event)}>
        <div className={css.field}>
          <input value={name} placeholder={t("nameInvitePlaceholder")} aria-label={t("nameInvitePlaceholder")} autoComplete="off"
            onChange={(event) => { setName(event.target.value); setError(""); }} />
        </div>
        {sameName ? <p className={css.nameInviteSameName} role="status" data-name-invite-same-name>{t("nameInviteSameName")}</p> : null}
        <button type="submit" className={css.send} disabled={busy || !name.trim()}>{t("nameInviteCreate")}</button>
      </form>
      {error ? <p className={css.error} role="alert">{error}</p> : null}
      {waiting.length ? <div className={css.nameInviteList}>
        {waiting.map((invitation) => {
          // What is left on the server's clock, to the nearest day: a seven-day link reads 7, never 8 (lib/serverClock.ts).
          const days = Math.max(1, unitsLeft(invitation.expiresAt, DAY));
          return (
            <div key={invitation.id} className={css.nameInviteRow} data-name-invitation={invitation.id}>
              <PersonAvatar userId={invitation.id} name={invitation.name} size={24} />
              <span className={css.nameInviteWho}>
                <span {...ownWords()}>{invitation.name}</span>
                <span>{role ? `${t(invitation.restricted ? "memberRoleRestricted" : "memberRoleMember")} · ` : ""}{t("nameInviteDaysLeft", { count: days })}</span>
              </span>
              <button type="button" disabled={busy} onClick={() => void copy(invitation)}>{t("nameInviteCopy")}</button>
              <button type="button" disabled={busy} onClick={() => void cancel(invitation)}>{t("nameInviteCancel")}</button>
            </div>
          );
        })}
      </div> : null}
      <LocalAddressHint session={session} className={css.nameInviteNote} />
    </div>
  );
}
