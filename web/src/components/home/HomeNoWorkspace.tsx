import { useState } from "react";
import { useTranslation } from "react-i18next";
import { JoinableWorkspaceList, workspaceJoinRefusal } from "@/components/JoinableWorkspaceList";
import { requestWorkspaceCreate, requestWorkspaceJoin } from "@/lib/openWorkspace";
import { readWorkspaceOffer, type WorkspaceOffer } from "@/lib/workspaceAllowedEmailDomains";
import type { Session } from "@/types";
import styles from "./HomeView.module.css";

/**
 * Home with no workspace to show. Someone a workspace takes by their email's domain is told so (2026-11-06: this said
 * there was none): the only one stands here by its name and is joined by one press, several are in the window that joins
 * one. One who may make a workspace — the server's owner after a reset, or anyone the server lets — is led to making one;
 * one who may neither make nor join waits for someone to share, and is told whom to ask.
 */
export function HomeNoWorkspace({ session, why, offer: offered, onJoin }: {
  session: Session;
  /** None is left to this person, or none could be read. */
  why: "none" | "unread";
  offer: WorkspaceOffer | null;
  onJoin: (workspaceId: string) => Promise<void>;
}) {
  const { t } = useTranslation(["homeView", "workspaceCreateDialog", "sidebar"]);
  const [joining, setJoining] = useState<string | null>(null);
  const [refused, setRefused] = useState("");
  // Read again after a join was refused; another offer coming takes its place.
  const [again, setAgain] = useState<{ after: WorkspaceOffer | null; offer: WorkspaceOffer } | null>(null);
  const offer = again?.after === offered ? again.offer : offered;
  const restricted = offer?.creationRestricted === true;
  async function join(workspaceId: string) {
    setJoining(workspaceId);
    setRefused("");
    try {
      await onJoin(workspaceId);
    } catch (error) {
      const refusal = await workspaceJoinRefusal(error, workspaceId, () => readWorkspaceOffer(session));
      if (refusal.offer) setAgain({ after: offered, offer: refusal.offer });
      setRefused(refusal.said);
    } finally {
      setJoining(null);
    }
  }
  const said = refused ? <p className={styles.refused} role="alert">{refused}</p> : null;
  if (why === "none" && offer?.workspaces.length) {
    const only = offer.workspaces.length === 1;
    return (
      <div className={styles.noWorkspace} data-no-workspace={why}>
        <h2>{t("homeView:noWorkspaceJoinableTitle")}</h2>
        <p>{t(restricted ? "homeView:noWorkspaceJoinableBodyRestricted" : "homeView:noWorkspaceJoinableBody")}</p>
        {only ? <JoinableWorkspaceList leads workspaces={offer.workspaces} joining={joining} disabled={joining !== null} onJoin={(id) => void join(id)} /> : null}
        {said}
        {only && restricted ? null : <button type="button" className={only ? styles.startSecond : styles.start} disabled={joining !== null}
          onClick={only ? requestWorkspaceCreate : requestWorkspaceJoin}>
          {t(only ? "sidebar:newWorkspace" : restricted ? "homeView:noWorkspaceJoin" : "sidebar:profiles.createOrJoinWorkspace")}</button>}
      </div>
    );
  }
  return (
    <div className={styles.noWorkspace} data-no-workspace={why}>
      <h2>{t(why === "unread" ? "homeView:noWorkspaceUnreadTitle" : restricted ? "homeView:noWorkspaceTitle" : "homeView:noWorkspaceCreateTitle")}</h2>
      <p>{t(why === "unread" ? "homeView:noWorkspaceUnreadBody" : restricted ? "homeView:noWorkspaceBodyRestricted" : "homeView:noWorkspaceBody")}</p>
      {said}
      {why === "unread" ? null : restricted ? <p>{t("workspaceCreateDialog:restricted")}</p>
        : <button type="button" className={styles.start} onClick={requestWorkspaceCreate}>{t("sidebar:newWorkspace")}</button>}
    </div>
  );
}
