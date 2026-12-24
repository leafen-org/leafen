import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { AgentConnect } from "@/components/settings/AgentConnect";
import { afterNextPaint } from "@/lib/afterPress";
import { agentServerAddress } from "@/lib/agentConnection";
import { serverOrigin } from "@/lib/serverOrigin";
import { useConnectedAgents } from "@/lib/useConnectedAgents";
import type { Session } from "@/types";
import auth from "../AuthGate.module.css";
import { FirstRunScreen } from "../firstInstall/FirstRunScreen";
import { FirstRunLater } from "./FirstRunLater";
import css from "./FirstSetup.module.css";
import { listed } from "@/lib/sentenceGap";

/**
 * The first run's agents step:
 * Leafen runs no agents of its own, so it shows how an outside one connects
 * — one text to copy and paste into it, whichever it is, with a moving guide
 * of doing so — as
 * Settings' agents do. Once one has connected the step goes on; "나중에" is a
 * small one that says where it waits. An agent that connected itself before
 * the step came — one going through the first run from the terminal —
 * passes it.
 * The step stands from the press that ended the one before it, its words and
 * its "나중에", and what connects comes in its place after that frame, once
 * the workspace its text is made from is read (2026-12-22: on a slow server
 * the start screen showed under the step gone, for as long as that took).
 */
export function AgentConnectStep({ session, workspaceId, onDone }: {
  session: Session;
  /** Undefined while the account's workspaces are read. */
  workspaceId: string | undefined;
  /** The step is over: an agent connected, or it was left for later. */
  onDone(connected: boolean): void;
}) {
  const { t } = useTranslation("firstInstall");
  // An agent that connected before the step came passes it.
  const connected = (useConnectedAgents(session, workspaceId, (agents) => { if (agents.length > 0) onDone(true); }) ?? [])
    .map((agent) => agent.name);
  // On a short window the way on comes up below the text: it is what's next.
  const onward = useRef<HTMLButtonElement>(null);
  const anyConnected = connected.length > 0;
  const [answered, setAnswered] = useState(false);
  useEffect(() => afterNextPaint(() => setAnswered(true)), []);
  const connectsIn = answered ? workspaceId : undefined;
  useEffect(() => { if (anyConnected) onward.current?.scrollIntoView({ block: "nearest" }); }, [anyConnected]);
  return (
    // Once one connects the way on is a new view: the focus, left on the gone
    // connect text, enters it.
    // Escape goes on as the step's own way past it does: "나중에", or "계속" once one has connected.
    <FirstRunScreen step="agents" name={t("agentsTitle")} view={anyConnected ? "connected" : "connect"} onLater={() => onDone(anyConnected)}>
      <div className={auth.form} data-first-run-agents={connected.length > 0 ? "connected" : ""}>
        <div className={auth.notice}>
          <strong>{connected.length > 0 ? t("agentsConnected", { names: listed(connected) }) : t("agentsTitle")}</strong>
          <p role={connected.length > 0 ? "status" : undefined} data-first-run-agents-connected={connected.length > 0 || undefined}>
            {t(connected.length > 0 ? "agentsConnectedBody" : "agentsBody")}
          </p>
        </div>
        {connected.length > 0 ? (
          // Once it has connected the way to connect is done with: what is left is to go on.
          <div className={css.connectedActions}>
            <button ref={onward} className={auth.primary} type="button" onClick={() => onDone(true)} data-first-run-agents-done>
              {t("agentsContinue")}
            </button>
          </div>
        ) : (
          <>
            {connectsIn ? <AgentConnect session={session} workspaceId={connectsIn} firstRun /> 
              : <div className={css.connectPlace} aria-hidden="true" data-no-agents={agentServerAddress(serverOrigin()).limit === "https-required" || undefined} />}
            {/* On a short window the address step's "나중에" stood just where this one
                comes, at the window's foot: the second press of a double click meant
                for that one (its click count 2) goes by, not past this step too. */}
            <FirstRunLater>
              {/* The focus enters the step at what connects, not here while that is still to come. */}
              <button type="button" className={css.laterLink} tabIndex={connectsIn ? undefined : -1} onClick={(event) => { if (event.detail < 2) onDone(false); }} data-first-run-agents-later>
                {t("later")}
              </button>
              {/* Later is one press from the workspace menu (WorkspaceMenuConnectRows), not three in the settings. */}
              <p className={css.skipCost}>{t("agentsSkipCost", { connectAgent: t("sidebar:connectAgent") })}</p>
            </FirstRunLater>
          </>
        )}
      </div>
    </FirstRunScreen>
  );
}
