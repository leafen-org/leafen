import { WorkspaceIconGlyph, workspaceIconLetter } from "@/components/page/PageIcon";
import { useEffect, useState } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { WorkspaceInvite } from "@/accessRequestWire.generated";
import { useProductPages } from "@/components/product/productPagesContext";
import { resetDocumentChrome } from "@/lib/documentChrome";
import { requestOpenWorkspace } from "@/lib/openWorkspace";
import { PAGES_PATH, pushRoute } from "@/lib/router";
import { invitationEndedText, personalInvitation, readSignupInvitation } from "@/lib/signupInvitation";
import styles from "./JoinWorkspacePage.module.css";
import { KeptIconGlyph } from "@/components/teamspace/KeptIconGlyph";
import { errorField } from "@/lib/errorField";
import { nameInitial } from "@/lib/nameInitial";
import { userFailureText, writeUncertainMark } from "@/lib/settingsErrors";

type JoinState =
  | { kind: "loading" }
  // Why, where the server says (invitation_ended.go): turned off, not found, its workspace deleted, member adds stopped.
  | { kind: "invalid"; why?: string }
  | { kind: "failed" }
  | { kind: "ready"; invite: WorkspaceInvite };

const INVITE_LINK_INVALID = "LEAFEN_WORKSPACE_INVITE_LINK_INVALID";

// A link that invites to nothing says why where the server says.
function refused(reason: unknown, t: TFunction): JoinState {
  if (errorField(reason, "code") !== INVITE_LINK_INVALID) return { kind: "failed" };
  return { kind: "invalid", why: invitationEndedText(reason, t) };
}

/**
 * Where a workspace's invite link opens (/join#key): the workspace it
 * invites to, which joining makes the person a member of at once, or, for
 * one taken out of it since the link was made, asks an owner (asks); a
 * member goes on into it. A teamspace's link opens
 * here too: a member of its workspace joins the teamspace at once, or, taken
 * out of a private one since the link was made, asks its owners (asks); anyone
 * else asks to join the workspace first. An invite link turned off or
 * replaced invites to nothing, and says why where the server says; one that
 * came without its key says it opens only whole.
 */
export default function JoinWorkspacePage() {
  const { t } = useTranslation("joinWorkspace");
  const session = useProductPages()?.session;
  const [token] = useState(readSignupInvitation);
  const [state, setState] = useState<JoinState>({ kind: "loading" });
  const [busy, setBusy] = useState(false);
  const [joined, setJoined] = useState(false);
  // Why joining, or asking to, failed: said under the invite, which stays to
  // press again, in the words every screen says a refused change with
  // (lib/settingsErrors.ts) — a server restored since this device's copies
  // says to reload from it, not to try again in a moment, which never helps
  // (2026-12-02: the invite went, and only "couldn't check the invite" stayed).
  const [failure, setFailure] = useState("");
  // The screen has no name of its own: the window and its tab say "Leafen".
  useEffect(() => { resetDocumentChrome(); }, []);
  useEffect(() => {
    if (!session) return;
    // An email's or a name's invitation under /join, as the sign-in screen
    // takes it there, opens as its own link does for a signed-in browser:
    // taken where it's the account's, said where it's someone else's
    // (SignedInLinkNotice.tsx; 2026-11-12: it read as a turned-off link).
    if (personalInvitation(token)) {
      window.location.replace(`/#invitation=${encodeURIComponent(token)}`);
      return;
    }
    // No key: the link came without its part after "#" (lib/signupInvitation.ts), not turned off.
    if (!token) {
      setState({ kind: "invalid", why: t("authGate:inviteLinkCut") });
      return;
    }
    const controller = new AbortController();
    api.readWorkspaceInvite(session, token, controller.signal).then(
      (invite) => setState({ kind: "ready", invite }),
      (reason: { code?: string }) => {
        if (controller.signal.aborted) return;
        setState(refused(reason, t));
      },
    );
    return () => controller.abort();
  }, [session, t, token]);
  // While an owner decides, the request is read again every few seconds and
  // when the page shows again, so approving or turning it down shows here as
  // a reload would show it.
  const waiting = state.kind === "ready" && Boolean(state.invite.pending)
    && !(state.invite.teamspaceId && state.invite.member ? state.invite.teamspaceMember : state.invite.member);
  useEffect(() => {
    if (!session || !token || !waiting) return;
    const controller = new AbortController();
    const reread = () => {
      if (document.visibilityState === "hidden") return;
      api.readWorkspaceInvite(session, token, controller.signal).then(
        (invite) => { if (!controller.signal.aborted) setState({ kind: "ready", invite }); },
        () => undefined,
      );
    };
    const timer = window.setInterval(reread, 4000);
    document.addEventListener("visibilitychange", reread);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", reread);
    };
  }, [session, token, waiting]);
  // "열기" opens the workspace invited to, not the one the page was opened in.
  function openInvited(workspaceId: string) {
    pushRoute(PAGES_PATH);
    requestOpenWorkspace({ workspaceId });
  }
  // A member of the workspace a link invites to, a new account the link
  // made one included, goes on into it.
  const memberOf = state.kind === "ready" && !state.invite.teamspaceId && state.invite.member ? state.invite.workspaceId : "";
  useEffect(() => {
    if (memberOf) openInvited(memberOf);
    // Once, when the invite reads as joined.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [memberOf]);
  async function join(failed: "joinFailed" | "requestFailed") {
    if (!session || busy) return;
    setBusy(true);
    setFailure("");
    try {
      const invite = await api.joinWorkspaceInvite(session, token);
      setJoined(Boolean(invite.teamspaceMember));
      setState({ kind: "ready", invite });
    } catch (reason) {
      // A link turned off or replaced meanwhile invites to nothing any more.
      if (errorField(reason, "code") === INVITE_LINK_INVALID) setState(refused(reason, t));
      else setFailure(userFailureText(reason, t(failed)));
    } finally {
      setBusy(false);
    }
  }
  const invite = state.kind === "ready" ? state.invite : null;
  const teamspace = invite?.teamspaceId ? invite : null;
  return (
    <main className={styles.page} data-join-workspace={state.kind}>
      <div className={styles.card}>
        {state.kind === "loading" ? <p className={styles.text}>{t("loading")}</p> : null}
        {state.kind === "invalid" ? <>
          <h1 className={styles.title}>{t("invalidTitle")}</h1>
          <p className={styles.text}>{state.why || t("invalidBody")}</p>
        </> : null}
        {state.kind === "failed" ? <p className={styles.text} role="alert" data-error>{t("failed")}</p> : null}
        {teamspace && !teamspace.member ? <>
          {/* Someone outside the workspace asks an owner first: no teamspace named, a way back and the request side by side. */}
          <h1 className={`${styles.title} ${styles.notMemberTitle}`}>{t("notMemberTitle")}</h1>
          <p className={styles.text} role={teamspace.pending ? "status" : undefined}>{t(teamspace.pending ? "pending" : "notMemberBody")}</p>
          <div className={styles.actions}>
            <button type="button" className={styles.secondary} onClick={() => pushRoute(PAGES_PATH)}>{t("backToContent")}</button>
            {teamspace.pending ? null
              : <button type="button" className={styles.primary} disabled={busy} data-join-teamspace="request" onClick={() => void join("requestFailed")}>{t("request")}</button>}
          </div>
        </> : teamspace ? <>
          <div className={styles.icon} aria-hidden="true"><KeptIconGlyph icon={teamspace.teamspaceIcon} fallback={nameInitial(teamspace.teamspaceName, { asWritten: true })} /></div>
          <h1 className={styles.title}>{t("teamspaceTitle", { name: teamspace.teamspaceName })}</h1>
          {teamspace.member && teamspace.teamspaceMember ? <>
            <p className={styles.text} data-join-teamspace="member" role={joined ? "status" : undefined}>
              {t(joined ? "teamspaceJoined" : "teamspaceAlreadyMember")}
            </p>
            <button type="button" className={styles.primary} onClick={() => openInvited(teamspace.workspaceId)}>{t("openTeamspace")}</button>
          </> : teamspace.pending ? (
            <p className={styles.text} role="status" data-join-teamspace="pending">{t("teamspacePending")}</p>
          ) : <>
            <p className={styles.text}>{t(teamspace.asks ? "teamspaceAsksBody" : "teamspaceBody")}</p>
            <button type="button" className={styles.primary} disabled={busy} data-join-teamspace={teamspace.asks ? "request" : "join"}
              onClick={() => void join(teamspace.asks ? "requestFailed" : "joinFailed")}>{t(teamspace.asks ? "request" : "teamspaceJoin")}</button>
          </>}
        </> : invite ? <>
          <div className={styles.icon} aria-hidden="true"><WorkspaceIconGlyph icon={invite.icon} size={40} fallback={workspaceIconLetter(invite.name)} /></div>
          <h1 className={styles.title}>{t("title", { name: invite.name || t("untitledWorkspace") })}</h1>
          {invite.member ? <>
            <p className={styles.text}>{t("alreadyMember")}</p>
            <button type="button" className={styles.primary} onClick={() => openInvited(invite.workspaceId)}>{t("open")}</button>
          </> : invite.pending ? (
            <p className={styles.text} role="status">{t("pending")}</p>
          ) : <>
            <p className={styles.text}>{t(invite.asks ? "asksBody" : "body")}</p>
            <button type="button" className={styles.primary} disabled={busy} data-join-workspace-by={invite.asks ? "request" : "join"}
              onClick={() => void join(invite.asks ? "requestFailed" : "joinFailed")}>{t(invite.asks ? "request" : "join")}</button>
          </>}
        </> : null}
        {invite && failure ? <p className={styles.text} role="alert" data-error data-join-failure {...writeUncertainMark(failure)}>{failure}</p> : null}
        {/* Leafen's own: what a server's administrators do — its accounts, sign-in and backups. */}
        {invite && !invite.member ? (
          <p className={styles.note} data-server-admin-sees>{t("serverAdminSeesAll")}</p>
        ) : null}
      </div>
    </main>
  );
}
