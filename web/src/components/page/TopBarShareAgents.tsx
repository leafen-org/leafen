import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ConnectionsIcon } from "@/icons/leafen";
import { joinSentences } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { PublicMutationPageAgent, PublicMutationPageAgents } from "@/publicMutationWire.generated";
import { sharePermissionLabel } from "./TopBarSharePermissionPicker";
import advanced from "./TopBarShareAdvanced.module.css";
import { styles } from "./topBarStyles";

/**
 * The agents that reach the page, under who may give them access: its apps
 * and connections, and the reader's own, each with whether it reaches
 * everything or chosen pages. The line under them says what no name does: an
 * agent of anyone who reads the page reads it as they do, and whose it is
 * stays theirs (page_agents.go). While they are unread, or couldn't be read,
 * the page isn't said to have none.
 */
export function TopBarShareAgents({ load, revision, database, noteClassName }: {
  load(signal: AbortSignal): Promise<PublicMutationPageAgents>;
  /** The sharing's revision: a share made or taken away here may be an app's. */
  revision: number;
  database: boolean; noteClassName: string;
}) {
  const { t } = useTranslation("topBar");
  const [read, setRead] = useState<PublicMutationPageAgents | "failed" | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal).then(setRead, () => { if (!controller.signal.aborted) setRead("failed"); });
    return () => controller.abort();
  }, [load, revision]);
  if (!read) return null;
  const others = t(database ? "othersAgentsInDatabase" : "othersAgentsInPage");
  if (read === "failed") return <p className={noteClassName} data-share-agents-unread>{joinSentences([t("agentsUnread"), others])}</p>;
  const { agents, connectedHidden } = read;
  const none = connectedHidden ? t(database ? "noOwnAgentInDatabase" : "noOwnAgentInPage")
    : t(database ? "noAgentNamedInDatabase" : "noAgentNamedInPage");
  return <>
    {agents.map(agent => <div key={`${agent.kind}:${agent.id}`} className={styles.shareRow} data-share-agent={agent.id}
      data-share-agent-kind={agent.kind} data-share-agent-reaches={agent.reaches}>
      {agent.userId ? <PersonAvatar className={styles.shareAvatar} userId={agent.userId} name={agent.name} size={32} />
        : <span className={advanced.advancedTile}><ConnectionsIcon size="regular" aria-hidden="true" /></span>}
      <span className={styles.shareText}><span {...ownWords()}>{agent.name}</span><span><AgentLine agent={agent} /></span></span>
      {agent.role ? <span className={styles.sharePermission}>{sharePermissionLabel(agent.role, t)}</span> : null}
    </div>)}
    <p className={noteClassName} data-share-agents-note data-share-no-agents={agents.length ? undefined : ""}>
      {joinSentences([...(agents.length ? [] : [none, t("agentScopeNote")]), ...(connectedHidden ? [t("connectedAgentsHidden")] : []), others])}
    </p>
  </>;
}

/** Whose it is, and how far it reaches. */
function AgentLine({ agent }: { agent: PublicMutationPageAgent }) {
  const { t } = useTranslation("topBar");
  const whose = agent.kind === "mine" ? t("agentMine") : agent.creatorName ? t("agentMadeBy", { name: agent.creatorName }) : t("agentAccount");
  const reach = agent.reaches === "all" ? t(agent.kind === "mine" ? "agentReachesMine" : "agentReachesWorkspace")
    : t(agent.fromAbove ? "agentFromAbove" : "agentReachesChosen");
  return <>{whose} · {reach}</>;
}
