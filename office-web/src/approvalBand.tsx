// The band over an editor's file that tells of its approvals, under the tools:
// one under way, with the person's answer where it waits for them, the version
// approved last, or one approved before (shared-web approvalStanding.ts, the
// drive's preview's rule). Its answers open the approvals beside the file at
// that approval, which asks before it is given (DrivePane.tsx); while one is
// open there the band says only how it stands, and with the approvals there at
// all it isn't put away. Put away, it stays so till the file is opened again.
import { useCallback, useRef, useState, type ReactNode } from "react";
import { approvalStanding, type ApprovalStanding, type ApprovalStood } from "@leafen/shared-web/approvalStanding";
import { CloseIcon, StampIcon } from "@leafen/shared-web/icons";
import { driveGet } from "./api";
import type { ApprovalAt } from "./DrivePane";
import type { FateFacts } from "./fileFate";
import { t } from "./i18n";
import "./approval-band.css";

type Approvals = ApprovalStood<{ me?: boolean }>[];
const FIELDS = "nextPageToken,items(approvalId,status,approvedRevisionId,reviewerResponses(response,reviewer(me)))";

/** Every approval of the file, the newest first. */
async function approvalsOf(fileId: string): Promise<Approvals> {
  const all: Approvals = [];
  for (let token = ""; ;) {
    const page = await driveGet<{ items?: Approvals; nextPageToken?: string }>(
      `/drive/v3/files/${encodeURIComponent(fileId)}/approvals?${new URLSearchParams({ pageSize: "100", fields: FIELDS, ...(token ? { pageToken: token } : {}) })}`);
    all.push(...(page.items ?? []));
    if (!page.nextPageToken || page.nextPageToken === token) return all;
    token = page.nextPageToken;
  }
}

/**
 * The band, and what goes with it: `heard` takes the file as the drive has it
 * at each change of it (fileFate.tsx); `pane` is what the approvals' pane is
 * given, open where `open`, which `onOpen` opens.
 */
export function useApprovalBand({ fileId, open, onOpen }: { fileId: string; open: boolean; onOpen: () => void }): {
  band: ReactNode; /** One is under way. */ running: boolean; heard: (file: FateFacts) => void; pane: { at: ApprovalAt | null; onApproval: (approval: string | null) => void };
} {
  const [stands, setStands] = useState<ApprovalStanding | null>(null);
  const [away, setAway] = useState(false);
  const [at, setAt] = useState<ApprovalAt | null>(null);
  const [beside, setBeside] = useState<string | null>(null);
  const read = useRef<{ file: FateFacts; approvals: Approvals; asked: number } | null>(null);
  const heard = useCallback((file: FateFacts) => {
    const was = read.current;
    const now = { file, approvals: was?.approvals ?? [], asked: was?.asked ?? 0 };
    read.current = now;
    const draw = ({ file, approvals }: typeof now) => setStands(file.trashed ? null : approvalStanding(approvals, file, (person) => person.me === true));
    // A save alone changes no approval but one under way, whose answers it takes back.
    if (was && was.file.headRevisionId !== file.headRevisionId && !was.approvals.some((one) => one.status === "IN_PROGRESS")) return draw(now);
    const asked = ++now.asked;
    void approvalsOf(fileId).then((approvals) => {
      // Asked again since, that answer is waited for.
      if (read.current?.asked !== asked) return;
      read.current.approvals = approvals;
      draw(read.current);
    }, () => undefined);
  }, [fileId]);
  const onApproval = useCallback((approval: string | null) => setBeside(approval), []);
  const pane = { at: open ? at : null, onApproval };
  const running = stands?.kind === "mine" || stands?.kind === "others";
  if (!stands || away) return { band: null, running, heard, pane };
  const show = (ask: ApprovalAt["ask"]) => {
    setAt({ approval: stands.approval, ask });
    onOpen();
  };
  // Over the approval open beside the file, which has its answers, the band only says how it stands.
  const bare = open && beside === stands.approval;
  const title = t(running ? "approvalBand.waiting" : stands.kind === "approved" ? "approvalBand.approved" : "approvalBand.earlier");
  const band = (
    <div className="approval-band" role="region" aria-label={title}>
      <StampIcon size={20} />
      <div className="approval-band-words">
        <b>{title}</b>
        {running ? !bare && <button className="approval-band-link" onClick={() => show(null)}>{t("approvalBand.details")}</button>
          : <span>{t(stands.kind === "approved" ? "approvalBand.approvedSaid" : "approvalBand.earlierSaid")}</span>}
      </div>
      {stands.kind === "mine" && !bare && (
        <div className="approval-band-acts">
          <button onClick={() => show("decline")}>{t("approvalBand.decline")}</button>
          <button onClick={() => show("approve")}>{t("approvalBand.approve")}</button>
        </div>
      )}
      {stands.kind === "approved" && !bare && (
        <div className="approval-band-acts"><button onClick={() => show(null)}>{t("approvalBand.details")}</button></div>
      )}
      {!open && (
        <button className="approval-band-close" aria-label={t("approvalBand.close")} title={t("approvalBand.close")} onClick={() => setAway(true)}><CloseIcon size={24} /></button>
      )}
    </div>
  );
  return { band, running, heard, pane };
}
