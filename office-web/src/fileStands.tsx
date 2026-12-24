// How an editor's file stands, over what is in it: its approvals
// (approvalBand.tsx) and its lock (fileLock.tsx), both told by the same word of
// the drive's, once as the file is shown and at each change of it
// (fileFate.tsx). One for every editor.
import { useCallback, type ReactNode } from "react";
import { useApprovalBand } from "./approvalBand";
import { useFileLock } from "./fileLock";
import type { FateFacts } from "./fileFate";

type Lock = Parameters<typeof useFileLock>[0];

export function useFileStands({ open, onOpen, ...of }: Omit<Lock, "approving"> & { /** The approvals are beside the file. */ open: boolean; onOpen: () => void }): {
  /** Under the tools: the approvals' band, and what the lock tells or asks over the page. */
  band: ReactNode; heard: (file: FateFacts) => void;
} & Pick<ReturnType<typeof useApprovalBand>, "pane"> & Pick<ReturnType<typeof useFileLock>, "banner" | "lock"> {
  const approvals = useApprovalBand({ fileId: of.fileId, open, onOpen });
  const { banner, lock, over, heard: lockHeard } = useFileLock({ ...of, approving: approvals.running });
  const { heard: approvalsHeard } = approvals;
  const heard = useCallback((file: FateFacts) => (approvalsHeard(file), lockHeard(file)), [approvalsHeard, lockHeard]);
  return { band: <>{approvals.band}{over}</>, heard, pane: approvals.pane, banner, lock };
}
