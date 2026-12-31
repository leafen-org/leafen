import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { readEveryWindow } from "@/lib/listWindows";
import { onNoticeArrival } from "@/lib/noticeArrivals";
import { labelled, listed } from "@/lib/sentenceGap";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import type { Session } from "@/types";
import { styles } from "./workspaceSettingsOverviewStyles";

/**
 * Whom a member asked the workspace's owners to add, or to let in as a guest,
 * and still waits for: the request went with the notice that it was sent, and
 * nothing said later whether it waits. It is read again as people come and
 * go, as another is sent (`again`), as the window is looked at again and as a
 * notice comes, which the answer is told by.
 */
export function WaitingRequestsLine({ kind, session, workspaceId, again }: {
  kind: "member" | "guest";
  session: Session;
  workspaceId: string;
  again: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const accessRevision = useAccessRevision();
  const [seen, setSeen] = useState(0);
  const [waiting, setWaiting] = useState<string[]>([]);
  useEffect(() => {
    const look = () => { if (document.visibilityState === "visible") setSeen((value) => value + 1); };
    document.addEventListener("visibilitychange", look);
    const stopNotices = onNoticeArrival((arrivedIn) => { if (arrivedIn === workspaceId) look(); });
    return () => {
      document.removeEventListener("visibilitychange", look);
      stopNotices();
    };
  }, [workspaceId]);
  useEffect(() => {
    const controller = new AbortController();
    readEveryWindow(async (cursor) => {
      const page = await api.listAccessRequests(session, workspaceId, controller.signal, cursor);
      return { items: page.requests, nextCursor: page.nextCursor };
    }, controller.signal).then((requests) => {
      if (controller.signal.aborted) return;
      setWaiting([...new Set(requests.filter((request) => request.mine && request.kind === kind && request.status === "pending")
        .map((request) => request.principalLabel ?? "").filter(Boolean))]);
      // Left as it was: the line says what was last read, and the inbox tells the answer.
    }, () => undefined);
    return () => controller.abort();
  }, [accessRevision, again, kind, seen, session, workspaceId]);
  if (!waiting.length) return null;
  return <p className={styles.organizationMeta} data-waiting-requests={kind}>{labelled(t("requestsWaiting"), listed(waiting))}</p>;
}
