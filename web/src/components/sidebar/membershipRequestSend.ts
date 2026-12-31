import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { WorkspaceMembershipRequestStatus } from "@/accessRequestWire.generated";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";

/**
 * A guest's request to become a member, as the window asks it on a computer
 * and the sheet on a phone (WorkspaceMembershipRequest): the reason written
 * with it, whether it is going, what went wrong, and the send, which keeps
 * the request state every place that asks reads.
 */
export function useMembershipRequestSend(session: Session, workspaceId: string, status: WorkspaceMembershipRequestStatus,
  onStatus: (status: WorkspaceMembershipRequestStatus) => void) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // Why the person asks ("이유(선택 사항)"); it goes with the request.
  const [message, setMessage] = useState("");
  const live = useRef(new AbortController());
  useEffect(() => {
    const request = new AbortController();
    live.current = request;
    return () => request.abort();
  }, []);

  async function send() {
    const request = live.current;
    if (busy || status.pending) return;
    setBusy(true);
    setError("");
    try {
      await api.requestWorkspaceMembership(session, workspaceId, request.signal, message);
      if (!request.signal.aborted) onStatus({ ...status, canRequest: true, pending: true });
    } catch (failure) {
      if (!request.signal.aborted) setError(settingsErrorMessage(failure, t("requestDecideFailed")));
    } finally {
      if (!request.signal.aborted) setBusy(false);
    }
  }

  return { busy, error, message, setMessage, send };
}
