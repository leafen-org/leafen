import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import { koreanActorSubject } from "@/lib/koreanParticles";
import { ReadFailed } from "../ReadFailed";
import type { useTeamspaceJoinAnswers } from "./useTeamspaceJoinAnswers";
import styles from "../UpdatesPanelFeed.module.css";

/**
 * A request to join a teamspace under its line in an owner's inbox: "승인"
 * and "거부" while it waits, then who answered it and when, in the words an
 * access request's row says it (InboxAccessRequest). Its line still opens
 * the teamspace's settings, where it can be answered too.
 */
export function InboxTeamspaceJoin({ requestId, joins, readerId, unread, onMarkRead }: {
  requestId: string;
  joins: ReturnType<typeof useTeamspaceJoinAnswers>;
  readerId?: string;
  unread: boolean;
  onMarkRead: () => void;
}) {
  const { t } = useTranslation("updatesPanel");
  const request = joins.records[requestId];
  if (!request) {
    return joins.loadFailed ? (
      <div className={styles.requestState}><ReadFailed message={t("rows.requestsLoadFailed")} onRetry={joins.retry} /></div>
    ) : null;
  }
  if (request.status !== "pending") {
    const self = Boolean(request.decidedBy) && request.decidedBy === readerId;
    return (
      <div className={styles.requestDecision} role="status" data-teamspace-join-outcome={request.status}>
        {t(request.status === "approved" ? "rows.requestApprovedBy" : "rows.requestDeclinedBy", {
          name: self ? t("rows.requestDecidedBySelf") : request.decidedByName || t("inbox.someone"),
          subject: koreanActorSubject(self ? "reader" : request.decidedByName ? "person" : "unnamed"),
          time: request.decidedAt ? displayDateTime(request.decidedAt) : "", context: self ? "self" : undefined,
        })}
      </div>
    );
  }
  const answer = async (approve: boolean) => {
    if (await joins.answer(requestId, approve) && unread) onMarkRead();
  };
  const busy = Boolean(joins.busy);
  return (
    <div className={styles.requestBlock} data-teamspace-join={requestId}>
      <div className={styles.accessActions} aria-busy={joins.busy === requestId || undefined}>
        <button type="button" className={styles.accessAction} data-tone="outlined" disabled={busy} data-teamspace-join-approve
          onClick={() => void answer(true)}>{t("rows.approve")}</button>
        <button type="button" className={styles.accessAction} data-tone="outlined" disabled={busy} data-teamspace-join-deny
          onClick={() => void answer(false)}>{t("rows.decline")}</button>
        {requestId in joins.failed ? <span className={styles.requestActionNote} role="alert" data-error>{joins.failed[requestId]}</span> : null}
      </div>
    </div>
  );
}
