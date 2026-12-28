import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { followAcrossTabs, tellTabs } from "@/lib/followAcrossTabs";
import { isPackagedClient } from "@/lib/packagedClient";
import { activeProfileId, LOCAL_PROFILE_ID } from "@/lib/profileRegistry";
import { useAfterTyping } from "@/lib/typingHold";
import { followAgentsLater, tellAgentLater, tellAgentShown, underTabs } from "@/lib/windowTab";
import { useWindowBesideProduct } from "@/lib/windowsBesideProduct";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import type { Session } from "@/types";

type AgentRequest = { request: string; client: string; created: number; here?: boolean };

// How often the window asks after web agents waiting at the tunnel's address.
const ASK_EVERY_MS = 3000;

/**
 * A packaged app's own server takes web agents through the tunnel but has no
 * sign-in outside: their requests to connect wait for the
 * owner here, and opening one shows the usual consent screen. So do those of
 * agents on this computer, whose browser has no sign-in here.
 * One of the window's tabs in sight asks for all of them, which hear its
 * answer; a tab behind asks nothing (followAcrossTabs). Over a tab that shows
 * a service's page the app asks the same itself (desktop/agent_asks_desktop.go).
 * Put off, over any of them, a request is asked about in none, but on the
 * start screen as the person next comes to it: the agent's page in the browser
 * sends them back here for it still. Nor is one asked about over the consent
 * screen of another, till that is answered.
 */
export function LocalAgentRequests({ session }: { session: Session }) {
  const { t } = useTranslation("authGate");
  const [requests, setRequests] = useState<AgentRequest[]>([]);
  const [later, setLater] = useState<string[]>([]);
  // Those of them the start screen asks about again.
  const [again, setAgain] = useState<string[]>([]);
  // The window on the app's own server.
  const local = isPackagedClient() && activeProfileId() === LOCAL_PROFILE_ID;

  useEffect(() => {
    if (!local) return undefined;
    const topic = `local-agent-requests:${session.user.id}`;
    return followAcrossTabs(topic, ASK_EVERY_MS,
      () => request<{ requests: AgentRequest[] }>("/local-owner/agent-requests", { method: "GET" }, session)
        .then((answer) => tellTabs(topic, answer.requests)),
      (value) => { if (Array.isArray(value)) setRequests(value as AgentRequest[]); },
      { now: true });
  }, [local, session]);
  useEffect(() => (local ? followAgentsLater(setLater) : undefined), [local]);
  useEffect(() => {
    if (!local || !underTabs()) return undefined;
    const back = () => { if (document.visibilityState === "visible") setAgain(later); };
    document.addEventListener("visibilitychange", back);
    return () => document.removeEventListener("visibilitychange", back);
  }, [later, local]);
  const waiting = requests.find(({ request: one }) => !later.includes(one) || again.includes(one)) ?? null;
  const answering = new URLSearchParams(window.location.search).get("mcpAuthorization");

  const clear = useAfterTyping(waiting !== null);
  const asking = waiting !== null && clear && !requests.some((item) => item.request === answering);
  // What the product opens by itself meanwhile waits for the answer (windowsBesideProduct.ts).
  useWindowBesideProduct(asking);
  const shown = asking ? waiting.request : "";
  useEffect(() => { if (shown) tellAgentShown(shown); }, [shown]);
  if (!asking) return null;
  // Only an answer closes it, "나중에" among them.
  return createPortal((
    <ConfirmCard required message={t(waiting.here ? "localAgent.titleHere" : "localAgent.title", { client: waiting.client })}
      detail={t(waiting.here ? "localAgent.bodyHere" : "localAgent.body")}
      confirmLabel={t("localAgent.open")} cancelLabel={t("localAgent.later")}
      markers={{ dialog: { "data-local-agent-request": "" }, confirm: { "data-local-agent-request-open": "" } }}
      onAnswer={(choice) => {
        if (choice === null) {
          setLater((current) => [...current, waiting.request]);
          setAgain((current) => current.filter((one) => one !== waiting.request));
          tellAgentLater(waiting.request);
        } else window.location.assign(`/?mcpAuthorization=${encodeURIComponent(waiting.request)}`);
      }} />
  ), document.body);
}
