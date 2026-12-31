import { useCallback, useEffect, useState } from "react";
import { LeafenApiError } from "@/api";
import { i18next } from "@/i18n";
import { newId } from "@/lib/ids";
import { userErrorText } from "@/lib/settingsErrors";
import { createTeamspaceApi } from "@/teamspaceApi";
import { teamspaceBounds, teamspaceErrorCodes, type TeamspaceJoinRequestState } from "@/teamspaceWire.generated";
import type { Session } from "@/types";

/**
 * The requests to join a teamspace that an owner's inbox rows are about, as
 * they stand: one waiting, which the row approves or denies, or answered, by
 * whom and when, there or in the teamspace's settings. One the reader doesn't
 * answer, or that went with its teamspace, has none.
 */
export function useTeamspaceJoinAnswers({ requestIds, session, workspaceId }: { requestIds: readonly string[]; session: Session; workspaceId: string }) {
  const [records, setRecords] = useState<Record<string, TeamspaceJoinRequestState>>({});
  const [failed, setFailed] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState("");
  const [loadFailed, setLoadFailed] = useState(false);
  const [turn, setTurn] = useState(0);
  const key = [...new Set(requestIds)].slice(0, teamspaceBounds.joinRequestStatesWindow).join(",");

  useEffect(() => {
    setLoadFailed(false);
    if (!key || !workspaceId) return;
    const controller = new AbortController();
    createTeamspaceApi().readTeamspaceJoinRequests(session, workspaceId, key.split(","), controller.signal).then(({ requests }) => {
      if (!controller.signal.aborted) setRecords(Object.fromEntries(requests.map((request) => [request.id, request])));
    }).catch(() => {
      // Without the requests the rows have no buttons; they say so.
      if (!controller.signal.aborted) setLoadFailed(true);
    });
    return () => controller.abort();
  }, [key, session, turn, workspaceId]);

  /**
   * Approves or denies one; whether the answer was taken. The teamspace may have changed since the row was read — by the
   * answer just given on the row over it, too: it is read again, and answered then if it still waits. One another owner
   * answered meanwhile says so in place of the buttons.
   */
  const answer = useCallback(async (requestId: string, approve: boolean) => {
    const request = records[requestId];
    if (busy || !request) return false;
    setBusy(requestId);
    setFailed(({ [requestId]: _earlier, ...others }) => others);
    const teamspaceApi = createTeamspaceApi();
    const send = (state: TeamspaceJoinRequestState) => teamspaceApi.mutateTeamspace(session, workspaceId, {
      requestId: newId(), action: "respond", teamspaceId: state.teamspaceId, expectedRevision: state.teamspaceRevision,
      joinRequestId: requestId, joinResponse: approve ? "approved" : "denied",
    });
    try {
      const { joinRequest } = await send(request).catch(async (error: unknown) => {
        if (!(error instanceof LeafenApiError && error.code === teamspaceErrorCodes.conflict)) throw error;
        const [now] = (await teamspaceApi.readTeamspaceJoinRequests(session, workspaceId, [requestId])).requests;
        if (!now) throw error;
        if (now.status === "pending") return send(now);
        setRecords((current) => ({ ...current, [requestId]: now }));
        return { joinRequest: null };
      });
      if (joinRequest === null) return true;
      setRecords((current) => ({ ...current, [requestId]: { ...request, status: joinRequest?.status ?? (approve ? "approved" : "denied"),
        decidedBy: session.user.id, decidedAt: joinRequest?.decidedAt ?? Date.now() } }));
      return true;
    } catch (error) {
      setFailed((current) => ({ ...current, [requestId]: userErrorText(error, i18next.t("updatesPanel:rows.request_failed")) }));
      return false;
    } finally {
      setBusy("");
    }
  }, [busy, records, session, workspaceId]);

  const retry = useCallback(() => setTurn((current) => current + 1), []);
  return { answer, busy, failed, loadFailed, records, retry };
}
