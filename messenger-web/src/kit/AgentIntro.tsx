// An agent's Messages tab, as Slack's agent_view: what it says of itself,
// what to ask it — a press sends it — and what it does; opening it tells
// the agent the conversation its person came from.
import { useEffect } from "react";

import { callMethod } from "../api";
import { cameFrom } from "../placeTrail";
import type { Words } from "../words";
import type { AppInfo } from "./AppHome";
import { SCREEN } from "./screen";

export function AgentIntro({ t, info, onAsk }: { t: Words; info: AppInfo; onAsk: (words: string) => void }) {
  const agent = info.agent;
  useEffect(() => {
    if (!agent) return;
    const from = cameFrom();
    void callMethod("apps.home.open", { app_id: info.id, tab: "messages", screen: SCREEN, ...(from ? { context_channel_id: from } : {}) }).then(() => undefined);
  }, [info.id]);
  if (!agent) return null;
  return (
    <div className="m-agent-intro">
      {agent.description && <p>{agent.description}</p>}
      {agent.suggested_prompts.length > 0 && (
        <div className="m-talk-offers" role="group" aria-label={t("agentPrompts")}>
          {agent.suggested_prompts.map((one) => (
            <button key={one.title} type="button" onClick={() => onAsk(one.message)}>{one.title}</button>
          ))}
        </div>
      )}
      {agent.actions.length > 0 && (
        <ul className="m-agent-actions" aria-label={t("agentActions")}>
          {agent.actions.map((one) => <li key={one.name}><strong>{one.name}</strong>{one.description && <span> — {one.description}</span>}</li>)}
        </ul>
      )}
    </div>
  );
}
