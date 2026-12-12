"use client";

import { Suspense, useEffect, useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { replaceRoute, useSearchParams } from "@/lib/router";
import type { Session } from "@/types";

/** The address's mark an export's inbox notice opens its window by (job_end_notices.go). */
const EXPORT_PARAM = "export";

// Its code is fetched ahead as a window's a press opens is (an inbox
// notice's): fetched at the press, the window came with it, 500 ms after.
// Opened by an address as the page loads, it is fetched as the address asks.
const FinishedExportDialog = lazyScreen(() => import("./FinishedExportDialog").then(({ FinishedExportDialog }) => ({
  default: FinishedExportDialog,
})));

/**
 * Opens the window of the export an address names (an inbox notice's, a
 * push's or a mail's link), once the app shows the workspace the address
 * names; the address then lets go of it.
 */
export function FinishedExportDialogHost({ session, workspace }: {
  session: Session;
  workspace?: { id: string; name?: string } | null;
}) {
  const params = useSearchParams();
  const asked = params.get(EXPORT_PARAM);
  // The workspace the address names is opened first (workspaceAddress.ts).
  const settled = !params.has("workspace");
  const [shown, setShown] = useState<{ jobId: string; workspaceId: string } | null>(null);
  // The window draws in the pass the address names it, at the notice's press,
  // not a pass later as the address lets go of it.
  const naming = asked && settled && workspace ? { jobId: asked, workspaceId: workspace.id } : null;
  useEffect(() => {
    if (!asked || !settled || !workspace) return;
    setShown({ jobId: asked, workspaceId: workspace.id });
    const url = new URL(window.location.href);
    url.searchParams.delete(EXPORT_PARAM);
    replaceRoute(`${url.pathname}${url.search}${url.hash}`);
  }, [asked, settled, workspace]);
  const open = naming ?? shown;
  if (!open || !workspace || workspace.id !== open.workspaceId) return null;
  return <Suspense fallback={null}>
    <FinishedExportDialog key={open.jobId} session={session} workspaceId={open.workspaceId} workspaceName={workspace.name}
      jobId={open.jobId} onClose={() => setShown(null)} />
  </Suspense>;
}
