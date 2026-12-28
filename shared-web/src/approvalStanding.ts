// How a file's approvals stand, as the band over it tells wherever the file is
// open — the drive's preview, the office's editors: one under way, waiting for
// the person or for the others asked; the version approved last, still as it
// was approved; or one approved before, and changed since, maybe. One rule for
// both, which each says in its own words and look.

/** What it goes by of an approval (leafen-drive/contracts/drive-approvals-wire.json), the newest first as the drive lists them. */
export type ApprovalStood<Person> = {
  approvalId: string;
  status: "IN_PROGRESS" | "APPROVED" | "CANCELLED" | "DECLINED";
  approvedRevisionId?: string;
  reviewerResponses: { reviewer: Person; response: "NO_RESPONSE" | "APPROVED" | "DECLINED" }[];
};
/** And of the file. */
export type FileApproved = { headRevisionId?: string; contentRestrictions?: { readOnly?: boolean }[] };

export type ApprovalStanding = {
  /** The approval it tells of. */
  approval: string;
  kind: "mine" | "others" | "approved" | "earlier";
  /** How many have still to answer one under way. */
  waits: number;
};

/** Whether a file is locked: no one changes it till the lock is let go. */
export const isFileLocked = (file: FileApproved): boolean => file.contentRestrictions?.some((restriction) => restriction.readOnly) === true;

/** How they stand, null where there is nothing to tell: none was asked for, or none under way and none approved. */
export function approvalStanding<Person>(approvals: readonly ApprovalStood<Person>[], file: FileApproved, isMe: (person: Person) => boolean): ApprovalStanding | null {
  const running = approvals.find((one) => one.status === "IN_PROGRESS");
  if (running) {
    const waits = running.reviewerResponses.filter(({ response }) => response === "NO_RESPONSE");
    return { approval: running.approvalId, kind: waits.some(({ reviewer }) => isMe(reviewer)) ? "mine" : "others", waits: waits.length };
  }
  const approved = approvals.find((one) => one.status === "APPROVED");
  if (!approved) return null;
  const kept = approvals[0] === approved && isFileLocked(file) && Boolean(approved.approvedRevisionId) && approved.approvedRevisionId === file.headRevisionId;
  return { approval: approved.approvalId, kind: kept ? "approved" : "earlier", waits: 0 };
}
