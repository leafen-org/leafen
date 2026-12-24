// What stands beside an editor's file, one at a time: its comments, one of the drive's panes for it, a document's
// citations or a sheet's alternating colours. Opening one closes the one before; what the menus open there of their own
// (useChipWindows.tsx) shows where none of these does.
import { useCallback, useState, type ReactNode } from "react";
import { AlternatingPanel } from "./AlternatingPanel";
import { CitationsPanel } from "./CitationsPanel";
import { CommentsPanel } from "./CommentsPanel";
import type { useApprovalBand } from "./approvalBand";
import { DrivePane, type DrivePaneKind } from "./DrivePane";
import type { EngineControl } from "./engine";

type Beside = "comments" | "citations" | "alternating" | { pane: DrivePaneKind };

export function useBeside() {
  const [open, setOpen] = useState<Beside | null>(null);
  const close = useCallback(() => setOpen(null), []);
  const comment = useCallback(() => setOpen("comments"), []);
  const toggleComments = useCallback(() => setOpen((now) => (now === "comments" ? null : "comments")), []);
  const pane = useCallback((which: DrivePaneKind) => setOpen({ pane: which }), []);
  const citations = useCallback(() => setOpen("citations"), []);
  const alternating = useCallback(() => setOpen("alternating"), []);
  /** What shows; null for nothing. `reading`: the page is one to read, without comments beside it; `control`: the engine where the file is edited in it. */
  const shown = ({ fileId, mayComment, reading, control, approvals }: {
    fileId: string; mayComment: boolean; reading: boolean; control: EngineControl | null; /** What the approvals' pane is given (approvalBand.tsx). */ approvals: ReturnType<typeof useApprovalBand>["pane"];
  }): ReactNode => {
    if (open === null) return null;
    if (typeof open === "object") return <DrivePane key={open.pane} fileId={fileId} which={open.pane} {...(open.pane === "approvals" ? approvals : {})} onClose={close} />;
    if (open === "comments") return reading ? null : <CommentsPanel fileId={fileId} mayComment={mayComment} onClose={close} />;
    if (!control) return null;
    return open === "citations" ? <CitationsPanel control={control} onClose={close} /> : <AlternatingPanel control={control} onClose={close} />;
  };
  return { which: open !== null && typeof open === "object" ? open.pane : null, close, comment, toggleComments, pane, citations, alternating, shown };
}
