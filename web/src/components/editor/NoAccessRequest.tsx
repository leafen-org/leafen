import { useState } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { accessRequestKind, accessRequestWords, requestPageAccess, type AccessRequestOutcome } from "@/lib/accessRequests";
import type { Session } from "@/types";
import styles from "./NoAccessRequest.module.css";

/**
 * "사용 권한 요청" in a block's place the reader can't open — a synced copy
 * whose original they can't open (SyncedNoAccess), a linked view whose
 * source they can't (LinkedSourceNoAccess) — asking for read access to the
 * page `address` names through the page access request: a database's own
 * address asks for the page holding it (lib/accessRequests.ts). The button
 * says how it went in its own words, dimmed, with nothing under it and no
 * notice, as Notion's (seen 2026-11-28 for a synced copy, 2026-12-06 for a
 * linked view): "권한 요청 완료" once the request is kept — Leafen keeps one
 * asked again while it waits as the same request — and "나중에 다시
 * 시도하기" when the server asks to wait. It dims at the press, before the
 * server answers (asking for access is the server's to decide); read again,
 * it asks anew. A request refused for another reason says why under the
 * button, the button free to press again. `mark` names its block's marks
 * (data-<mark>-access-request, data-<mark>-access-request-outcome).
 */
export function NoAccessRequest({ session, address, mark }: { session: Session; address: string; mark: string }) {
  const { t } = useTranslation(["blockItem", "routeState"]);
  const [outcome, setOutcome] = useState<AccessRequestOutcome | "later" | "busy" | "">("");
  const done = outcome === "requested" || outcome === "later";
  const ask = () => {
    if (outcome === "busy" || done) return;
    setOutcome("busy");
    void requestPageAccess(session, address, "view", (error) => error instanceof LeafenApiError && error.status === 429 ? "later" : undefined)
      .then(setOutcome);
  };
  const label = outcome === "requested" ? t("blockItem:synced.accessRequested") : outcome === "later" ? t("blockItem:synced.accessRequestLater")
    : t("routeState:requestAccess");
  return <>
    <button type="button" className={styles.request} aria-disabled={outcome === "busy" || done ? true : undefined}
      {...{ [`data-${mark}-access-request`]: done ? outcome : "" }} onClick={ask}>{label}</button>
    {outcome === "not-allowed" || outcome === "not-found" || outcome === "failed" || typeof outcome === "object" ? (
      <div className={styles.outcome} role="status" {...{ [`data-${mark}-access-request-outcome`]: accessRequestKind(outcome) }}>
        {accessRequestWords(outcome, (kind) => t(`routeState:accessRequest_${kind}`))}
      </div>
    ) : null}
  </>;
}
