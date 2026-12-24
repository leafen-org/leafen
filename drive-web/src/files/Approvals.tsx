// The details pane's approvals: each request a card — who asked whom, how far
// it is and by when — that opens beside the file's preview
// (ApprovalOpened.tsx), and a new request made from it (ApprovalRequest.tsx).
// Where the pane is the approvals' alone, as the preview's, a card opens in it.
import { useCallback, useEffect, useState } from "react";
import { aheadArrow } from "@leafen/shared-web/readingSides";
import { api, ApiError, readAll, FOLDER, type Approval, type DriveFile } from "../api";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { openPreview } from "../preview/store";
import { Face } from "../share/parts";
import { toApprovals } from "../shell/DetailsButton";
import { useDrive } from "../state";
import type { Asked } from "./approvalBand";
import { ApprovalOpened, type Act, type Head } from "./ApprovalOpened";
import { ApprovalRequest } from "./ApprovalRequest";
import { Feedback, named, numbered, Reviewer, toneOf, writtenDue } from "./approvalParts";
import "../share/share.css";
import "./approvals.css";

export function ApprovalsTab({ file, head, first = "", ask = null, onOpened }: {
  file: DriveFile; head?: Head; /** The approval opened first, "" for their list. */ first?: string; /** The answer asked first of it. */ ask?: Asked | null;
  /** Hears which of them is open, null for their list. */ onOpened?: (approval: string | null) => void;
}) {
  const { openDialog, refresh, notify, tick, fail } = useDrive();
  const [approvals, setApprovals] = useState<Approval[] | null>(null);
  const [opened, setOpened] = useState<string | null>(first || null);
  // The answer asked for, till the person goes back from it to the list: an approval opened there asks none.
  const [asked, setAsked] = useState(ask);
  const load = useCallback(
    () => readAll((token) => api.approvals(file.id, token).then((answer) => ({ items: answer.items, next: answer.nextPageToken }))).then(setApprovals, () => setApprovals([])),
    [file.id],
  );
  useEffect(() => void load(), [load, tick]);
  useEffect(() => void (approvals && !head && toApprovals()), [approvals, head]);
  useEffect(() => (setOpened(first || null), setAsked(ask)), [file.id, first, ask]);
  const openedNow = approvals?.some((approval) => approval.approvalId === opened) ? opened : null;
  useEffect(() => onOpened?.(openedNow), [onOpened, openedNow]);
  if (file.mimeType === FOLDER) return <p className="muted pad">{t("approval.notFile")}</p>;
  if (approvals === null) return <p className="muted pad">{t("app.loading")}</p>;
  const writer = file.capabilities?.canModifyContentRestriction !== false;
  const asks = file.capabilities?.canStartApproval !== false;
  const running = approvals.some((approval) => approval.status === "IN_PROGRESS");
  const request = () => openDialog(<ApprovalRequest file={file} onSent={() => (void load(), refresh(), setOpened(null), notify(t("approval.sent")))} />);
  /**
   * Does it, then reads the approvals again; whether it was done, or the refusal of reviewers who can't comment on it, which the
   * window that asks how is shown for.
   */
  const act = async (approval: Approval, method: Act, message = "", more: object = {}): Promise<boolean | ApiError> => {
    try {
      await api.approvalAction(file.id, approval.approvalId, method, message, more);
    } catch (error) {
      if (error instanceof ApiError && error.reason === "reviewerNeedsAccess") return error;
      fail(error);
      return false;
    } finally {
      await load();
      refresh();
    }
    return true;
  };
  const shown = head && approvals.find((approval) => approval.approvalId === opened);
  if (shown) {
    return (
      <ApprovalOpened
        key={shown.approvalId} file={file} approval={shown} writer={writer} head={head} onBack={() => (setOpened(null), setAsked(null))} onNew={asks && !running ? request : undefined}
        asked={shown.approvalId === first ? asked : null}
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
        <button className="outline-button" disabled={!asks} onClick={request}>
          {t("approval.submit")}
        </button>
        {/* The way to send Leafen's makers a word, at the pane's foot. */}
        <Feedback />
      </div>
    );
  }
  return (
    <div className="approvals listing">
      {asks && (
        <button className="approval-new" disabled={running} onClick={request}>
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
              <span aria-hidden>{aheadArrow()}</span>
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
      <Feedback />
    </div>
  );
}
