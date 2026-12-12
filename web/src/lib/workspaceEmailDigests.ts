import { useEffect, useState } from "react";
import { request } from "@/apiTransport";
import type { Session } from "@/types";

/**
 * A workspace's two digest email allowances, Settings › General › Email:
 * off, its members get no workspace digest, or no page update
 * digest of its pages (the server's workspace_email_digests.go). A member's
 * own digest switches in Settings › Notifications stay theirs; while the open
 * workspace's owner has one off, that switch shows off and can't be pressed.
 */
export type WorkspaceEmailDigests = { workspaceDigest: boolean; pageUpdates: boolean };

const ALLOWED: WorkspaceEmailDigests = { workspaceDigest: true, pageUpdates: true };

function path(workspaceId: string) {
  return `/workspaces/${encodeURIComponent(workspaceId)}/email-digests`;
}

export function readWorkspaceEmailDigests(session: Session, workspaceId: string, signal?: AbortSignal) {
  return request<WorkspaceEmailDigests>(path(workspaceId), { signal }, session);
}

export function updateWorkspaceEmailDigests(session: Session, workspaceId: string, change: Partial<WorkspaceEmailDigests>) {
  return request<WorkspaceEmailDigests>(path(workspaceId), { method: "PATCH", body: JSON.stringify(change) }, session);
}

/**
 * The open workspace's allowances, or null until read: ones that can't be read
 * (a guest's, an older server's) count as allowed, as before.
 */
export function useWorkspaceEmailDigests(session: Session, workspaceId: string | null) {
  const [digests, setDigests] = useState<{ workspaceId: string; value: WorkspaceEmailDigests } | null>(null);
  useEffect(() => {
    if (!workspaceId) return;
    const controller = new AbortController();
    void readWorkspaceEmailDigests(session, workspaceId, controller.signal).then(
      (value) => { if (!controller.signal.aborted) setDigests({ workspaceId, value }); },
      () => { if (!controller.signal.aborted) setDigests({ workspaceId, value: ALLOWED }); },
    );
    return () => controller.abort();
  }, [session.sessionId, session.token, session.user.id, workspaceId]);
  const value = digests?.workspaceId === workspaceId ? digests.value : null;
  return { digests: value, set: (next: WorkspaceEmailDigests) => workspaceId && setDigests({ workspaceId, value: next }) };
}
