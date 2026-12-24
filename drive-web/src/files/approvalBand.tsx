// The band over a file previewed that tells of its approvals: one under way —
// waiting for the person, with their answer on it, or for the others asked —,
// the version approved last, or one approved before; the way to the approvals
// beside the file, and a way to put the band away until the file is opened
// again. Once the approvals have been beside the file, the band says only that
// they are its approvals.
import { approvalStanding } from "@leafen/shared-web/approvalStanding";
import { useEffect, useState, type ReactNode } from "react";
import { api, FOLDER, readAll, type Approval, type DriveFile, type DriveUser } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import "./approvals.css";

/** The answer a band's button asks first, as the approvals open beside the file, null for none; each press a new one. */
export type Asked = { kind: "approve" | "decline" | null };

export function useApprovalBand({ file, given, open, onOpen }: {
  file: DriveFile | null; /** The approval the preview was opened at, "" for none. */ given: string;
  /** Whether the approvals are beside the file. */ open: boolean; onOpen: () => void;
}): { band: ReactNode; at: string; ask: Asked | null } {
  const { tick, about } = useDrive();
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [at, setAt] = useState(given);
  const [ask, setAsk] = useState<Asked | null>(null);
  const [seen, setSeen] = useState(given !== "");
  const [away, setAway] = useState(false);
  const id = file && !file.trashed && file.mimeType !== FOLDER ? file.id : "";
  useEffect(() => {
    setAt(given);
    setAsk(null);
    setSeen(given !== "");
    setAway(false);
  }, [id, given]);
  useEffect(() => void (open && setSeen(true)), [open]);
  useEffect(() => {
    if (!id) return setApprovals([]);
    let live = true;
    const page = (token?: string) => api.approvals(id, token).then((answer) => ({ items: answer.items, next: answer.nextPageToken }));
    readAll(page, undefined, () => live).then((all) => live && setApprovals(all), () => live && setApprovals([]));
    return () => void (live = false);
  }, [id, tick]);
  if (!file || !id || away || !approvals.length) return { band: null, at, ask };
  const show = (approval: string, kind?: Asked["kind"]) => (setAt(approval), setAsk({ kind: kind ?? null }), setSeen(true), onOpen());
  const isMe = (person: DriveUser) => person.me || person.permissionId === about.user.permissionId;
  const stands = approvalStanding(approvals, file, isMe);
  const details = (approval: string) => <button onClick={() => show(approval)}>{t("sign.details")}</button>;
  if (seen) {
    // Newest first, as the drive lists them.
    const under = approvals.find((one) => one.status === "IN_PROGRESS");
    const back = (approvals.find((one) => one.approvalId === at) ?? under ?? approvals[0]).approvalId;
    return { at, ask, band: <Band title={t("details.tabApprovals")} acts={!open && details(back)} onAway={open ? undefined : () => setAway(true)} /> };
  }
  if (!stands) return { band: null, at, ask };
  const { approval, kind, waits } = stands;
  if (kind === "mine" || kind === "others") {
    const acts = kind === "mine" ? (
      <>
        <button onClick={() => show(approval, "approve")}>{t("approval.approve")}</button>
        <button onClick={() => show(approval, "decline")}>{t("approval.decline")}</button>
        {details(approval)}
      </>
    ) : details(approval);
    const said = kind === "mine" ? t("approval.band.mine") : t("approval.band.others", { count: waits });
    return { at, ask, band: <Band title={t("approval.status.IN_PROGRESS")} said={said} acts={acts} onAway={() => setAway(true)} /> };
  }
  const kept = kind === "approved";
  return {
    at, ask,
    band: <Band title={t(kept ? "approval.band.approved" : "approval.band.earlier")} said={t(kept ? "approval.band.approvedBody" : "approval.band.earlierBody")} acts={details(approval)} onAway={() => setAway(true)} />,
  };
}

function Band({ title, said, acts, onAway }: { title: string; said?: string; acts?: ReactNode; onAway?: () => void }) {
  return (
    <div className="sign-band approval-band" role="status" aria-label={said ? `${title} ${said}` : title}>
      <Icon name="initials" size={24} />
      <span className="approval-band-title">{title}</span>
      {said && <span className="approval-band-said">{said}</span>}
      {(acts || onAway) && (
        <span className="approval-band-end">
          {acts && <span className="approval-band-acts">{acts}</span>}
          {onAway && (
            <button className="approval-band-close" aria-label={t("approval.band.close")} data-tip={t("approval.band.close")} onClick={onAway}>
              <Icon name="close" size={20} />
            </button>
          )}
        </span>
      )}
    </div>
  );
}
