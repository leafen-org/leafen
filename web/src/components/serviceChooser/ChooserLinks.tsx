import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { agentConnectAsked } from "../../../../shared-web/src/agentConnect";
import { api } from "@/api";
import { DeviceSignInDialog } from "@/components/account/DeviceSignInDialog";
import { AgentConnectDialog } from "@/components/settings/AgentConnectDialog";
import { hearTabs } from "@/lib/followAcrossTabs";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import css from "./ServiceChooser.module.css";

/**
 * The chooser's line under its cards: what is the account's on the whole
 * server, not one service's — "새 기기 로그인", the account's QR and one-time
 * code, and "AI 에이전트 연결", the one text an agent connects with (it then
 * reaches every service on its person's behalf), with how many agents are
 * connected now — each opening the same window as the pages' workspace menu
 * (WorkspaceMenuConnectRows.tsx); then whatever the chooser adds after them
 * (its server management link, for the server's administrators). The agent's
 * window is made from the first of the account's workspaces, as the first
 * run's agent step is: the link stands from the first frame, pressed only
 * once that is read (`workspace` undefined until then), and goes where the
 * account has none (null). A service's own "AI 에이전트 연결" comes here
 * asking for it (shared-web agentConnect.ts, #connect-agent=<its place>):
 * the window opens as the account's workspaces are read, the address loses
 * the ask, and closing the window goes back to the service's place.
 */
export function ChooserLinks({ session, workspace, children }: {
  session: Session;
  workspace: { id: string; guest: boolean } | null | undefined;
  children?: ReactNode;
}) {
  const { t } = useTranslation(["desktopLanding", "sidebar", "workspaceSettingsDialog"]);
  const [open, setOpen] = useState<"device" | "agent" | null>(null);
  const agents = useAgentConnections(session);
  // A service's ask, read once from the address: where to go back to.
  const asked = useRef(typeof window === "undefined" ? null : agentConnectAsked(window.location.hash));
  useEffect(() => {
    if (!asked.current || workspace === undefined) return;
    window.history.replaceState(window.history.state, "", `${window.location.pathname}${window.location.search}`);
    if (workspace) setOpen("agent");
    else if (asked.current.from) window.location.assign(asked.current.from);
  }, [workspace]);
  const closeAgent = () => {
    const back = asked.current?.from;
    asked.current = null;
    setOpen(null);
    if (back) window.location.assign(back);
  };
  return (
    <div className={css.links} data-desktop-landing-links>
      <button type="button" className={css.serverLink} onClick={() => setOpen("device")} data-desktop-landing-device>
        {t("workspaceSettingsDialog:addDevice")}
      </button>
      {workspace !== null ? (
        <button type="button" className={`${css.serverLink} ${css.counted}`} disabled={workspace === undefined} onClick={() => setOpen("agent")}
          data-desktop-landing-agent={agents}>
          <span className={css.linkWords}>{t("sidebar:connectAgent")}</span>
          {agents > 0 ? <span className={css.linkCount}>{t("desktopLanding:agentsConnected", { count: agents })}</span> : null}
        </button>
      ) : null}
      {children}
      {open === "device" ? <DeviceSignInDialog session={session} onClose={() => setOpen(null)} />
        : open === "agent" && workspace ? <AgentConnectDialog session={session} workspaceId={workspace.id} guest={workspace.guest}
          onClose={closeAgent} />
        : null}
    </div>
  );
}

/**
 * How many agent connections the account has now, in all its workspaces:
 * read as the chooser opens, as the window comes back from the agent, once
 * the server answers again after a read it didn't, and as any screen of the
 * person's that follows their connections tells it (the connect window's
 * own reads, useConnectedAgents) — so a connection made from the window
 * counts at once.
 */
function useAgentConnections(session: Session): number {
  const [count, setCount] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let stop = () => {};
    const read = () => void api.listMCPConnections(session, undefined, 1, controller.signal).then((page) => {
      stop();
      if (!controller.signal.aborted) setCount(page.activeConnections);
    }, () => undefined);
    stop = retryWhenServerMayAnswer(read);
    const stopHearing = hearTabs(`mcp-connections:${session.user.id}`, (value) => {
      if (!controller.signal.aborted && Array.isArray(value)) setCount(value.length);
    });
    const stopReturn = onWindowReturn(read);
    read();
    return () => {
      controller.abort();
      stop();
      stopHearing();
      stopReturn();
    };
  }, [session]);
  return count;
}
