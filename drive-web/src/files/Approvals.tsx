// The details pane's approvals, as the original's: each request a card —
// who asked whom, how far it is and by when — that opens beside the file's
// preview (ApprovalOpened.tsx), and a new request made from it
// (ApprovalRequest.tsx). Where the pane is the approvals' alone, as the
// preview's, a card opens in it.
import { useCallback, useEffect, useState } from "react";
import { api, readAll, FOLDER, type Approval, type DriveFile } from "../api";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { openPreview } from "../preview/store";
import { Face } from "../share/parts";
import { FEEDBACK_URL } from "../shell/guide";
import { useDrive } from "../state";
import { ApprovalOpened, type Act, type Head } from "./ApprovalOpened";
import { ApprovalRequest } from "./ApprovalRequest";
import { named, numbered, Reviewer, toneOf, writtenDue } from "./approvalParts";
import "../share/share.css";
import "./approvals.css";

export function ApprovalsTab({ file, head, first = "" }: { file: DriveFile; head?: Head; first?: string }) {
  const { openDialog, refresh, notify, tick, fail } = useDrive();
  const [approvals, setApprovals] = useState<Approval[] | null>(null);
  const [opened, setOpened] = useState<string | null>(first || null);
  const load = useCallback(
    () => readAll((token) => api.approvals(file.id, token).then((answer) => ({ items: answer.items, next: answer.nextPageToken }))).then(setApprovals, () => setApprovals([])),
    [file.id],
  );
  useEffect(() => void load(), [load, tick]);
  useEffect(() => setOpened(first || null), [file.id, first]);
  if (file.mimeType === FOLDER) return <p className="muted pad">{t("approval.notFile")}</p>;
  if (approvals === null) return <p className="muted pad">{t("app.loading")}</p>;
  const writer = file.capabilities?.canModifyContentRestriction !== false;
  const asks = file.capabilities?.canStartApproval !== false;
  const running = approvals.some((approval) => approval.status === "IN_PROGRESS");
  const ask = () => openDialog(<ApprovalRequest file={file} onSent={() => (void load(), refresh(), setOpened(null), notify(t("approval.sent")))} />);
  /** Does it, then reads the approvals again; whether it was done. */
  const act = async (approval: Approval, method: Act, message = "", more: object = {}) => {
    let done = true;
    try {
      await api.approvalAction(file.id, approval.approvalId, method, message, more);
    } catch (error) {
      fail(error);
      done = false;
    }
    await load();
    refresh();
    return done;
  };
  const shown = head && approvals.find((approval) => approval.approvalId === opened);
  if (shown) {
    return (
      <ApprovalOpened
        key={shown.approvalId} approval={shown} writer={writer} head={head} onBack={() => setOpened(null)} onNew={asks && !running ? ask : undefined}
        onAct={(method, message, more) => act(shown, method, message, more)}
      />
    );
  }
  if (!approvals.length) {
    return (
      <div className="approval-none">
        <div className="empty-art" aria-hidden />
        <h3>{t("approval.intro")}</h3>
        <p>{t("approval.introBody")}</p>
        <button className="outline-button" disabled={!asks} onClick={ask}>
          {t("approval.submit")}
        </button>
        {/* As the original's way to send its makers a word, at the pane's foot. */}
        <a className="approval-feedback" href={FEEDBACK_URL} target="_blank" rel="noreferrer">{t("help.feedback")}</a>
      </div>
    );
  }
  return (
    <div className="approvals">
      {asks && (
        <button className="approval-new" disabled={running} onClick={ask}>
          <Icon name="edit" size={20} /> {t("approval.new")}
        </button>
      )}
      {approvals.map((approval) => {
        const waits = approval.status === "IN_PROGRESS";
        return (
          <section key={approval.approvalId} className="approval-card">
            <h3 className={toneOf(approval.status)}>{t(`approval.status.${approval.status}` as MessageKey)}</h3>
            {waits ? approval.dueTime && <p>{t("approval.dueOn", { when: writtenDue(approval.dueTime) })}</p> : approval.completeTime && <p>{t("approval.onDay", { date: numbered(approval.completeTime) })}</p>}
            <div className="approval-faces">
              <Face name={named(approval.initiator)} />
              <span aria-hidden>→</span>
              {approval.reviewerResponses.map(({ reviewer, response }) => (
                <Reviewer key={reviewer.permissionId} person={reviewer} response={waits || response !== "NO_RESPONSE" ? response : null} />
              ))}
            </div>
            <button className="text-button" onClick={() => (head ? setOpened(approval.approvalId) : openPreview(file, undefined, approval.approvalId))}>
              {t("inbox.open")}
            </button>
          </section>
        );
      })}
    </div>
  );
}
