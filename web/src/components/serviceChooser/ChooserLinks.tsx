import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { agentConnectAsked } from "../../../../shared-web/src/agentConnect";
import { api } from "@/api";
import { DeviceSignInDialog } from "@/components/account/DeviceSignInDialog";
import { AgentConnectDialog } from "@/components/settings/AgentConnectDialog";
import { hearTabs } from "@/lib/followAcrossTabs";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { keepStartScreen, keptStartScreen } from "@/lib/startScreenKept";
import { onWindowReturn } from "@/lib/windowReturn";
import { useShownOnceKnown } from "@/components/startScreen/useShownOnceKnown";
import type { Session } from "@/types";
import type { StartLink } from "@/components/startScreen/startLinks";

/**
 * What is the account's on the whole server, not one service's, at the end of
 * the start screen's foot (components/startScreen/StartBar.tsx): "새 기기
 * 로그인", the account's QR and one-time code, and "AI 에이전트 연결", the one
 * text an agent connects with (it then reaches every service on its person's
 * behalf), with how many agents are connected now — each opening the same
 * window as the pages' workspace menu (WorkspaceMenuConnectRows.tsx). The
 * agent's window is made from the first of the account's workspaces, as the
 * first run's agent step is: the link stands from the first frame, pressed
 * only once that is read (`workspace` undefined until then), and goes where
 * the account has none (null). A service's own "AI 에이전트 연결" comes here
 * asking for it (shared-web agentConnect.ts, #connect-agent=<its place>):
 * the window opens as the account's workspaces are read, the address loses
 * the ask, and closing the window goes back to the service's place. The links
 * stand from the line's end, so one that comes or grows moves the others:
 * where this browser has none of it kept, there are none until all of it is
 * known (`known` for what the chooser adds), as with the places
 * (useShownOnceKnown.ts).
 */
export function useChooserLinks({ session, workspace, known }: {
  session: Session;
  workspace: { id: string; guest: boolean } | null | undefined;
  /** Whether the chooser knows which links it adds, now or from last time. */
  known: boolean;
}): { links: StartLink[] | null; dialog: ReactNode } {
  const { t } = useTranslation(["desktopLanding", "sidebar", "workspaceSettingsDialog"]);
  const [open, setOpen] = useState<"device" | "agent" | null>(null);
  const { count: agents, known: agentsKnown } = useAgentConnections(session);
  const shown = useShownOnceKnown(known && agentsKnown);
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
  const device: StartLink = { key: "device", label: t("workspaceSettingsDialog:addDevice"), run: () => setOpen("device"),
    attributes: { "data-desktop-landing-device": true } };
  const agent: StartLink = { key: "agent", label: t("sidebar:connectAgent"), count: agents > 0 ? t("desktopLanding:agentsConnected", { count: agents }) : undefined,
    disabled: workspace === undefined, run: () => setOpen("agent"), attributes: { "data-desktop-landing-agent": agents } };
  return {
    links: !shown ? null : workspace === null ? [device] : [device, agent],
    dialog: open === "device" ? <DeviceSignInDialog session={session} onClose={() => setOpen(null)} />
      : open === "agent" && workspace ? <AgentConnectDialog session={session} workspaceId={workspace.id} guest={workspace.guest} onClose={closeAgent} />
      : null,
  };
}

/**
 * How many agent connections the account has now, in all its workspaces:
 * read as the chooser opens, as the window comes back from the agent, once
 * the server answers again after a read it didn't, and as any screen of the
 * person's that follows their connections tells it (the connect window's
 * own reads, useConnectedAgents) — so a connection made from the window
 * counts at once. `known` says whether there is a count: read, or kept.
 */
function useAgentConnections(session: Session): { count: number; known: boolean } {
  // As last said here till it is read (lib/startScreenKept.ts).
  const [count, setCount] = useState(() => keptStartScreen(session.user.id).agents);
  useEffect(() => {
    const take = (agents: number) => {
      setCount(agents);
      keepStartScreen(session.user.id, { agents });
    };
    const controller = new AbortController();
    let stop = () => {};
    const read = () => void api.listMCPConnections(session, undefined, 1, controller.signal).then((page) => {
      stop();
      if (!controller.signal.aborted) take(page.activeConnections);
    }, () => undefined);
    stop = retryWhenServerMayAnswer(read);
    const stopHearing = hearTabs(`mcp-connections:${session.user.id}`, (value) => {
      if (!controller.signal.aborted && Array.isArray(value)) take(value.length);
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
  return { count: count ?? 0, known: count !== undefined };
}
