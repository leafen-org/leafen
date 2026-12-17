// "모든 에이전트", as Slack's: the agents installed here — apps one talks
// with — each opened to talk with it; with none, what they are and where to
// find one (the apps). Slack's other tab, its own marketplace of agents, has
// no counterpart here.
import * as I from "../icons";
import { AppMark } from "../apps/AppPage";
import type { Offers } from "../kit/useOffers";
import type { Words } from "../words";

export default function AgentsPage(props: { t: Words; offers: Offers; onFind: () => void; onTalk: (bot: string, name: string) => void }) {
  const { t, offers } = props;
  const agents = offers.apps.filter((app) => app.is_installed && app.bot_user && (app.agent || app.assistant));
  return (
    <div className="m-page m-wf-page">
      <div className="m-page-head"><h1>{t("wfAllAgents")}</h1></div>
      <div className="m-tabs" role="tablist"><button type="button" role="tab" aria-selected="true">{t("wfInstalledAgents")}</button></div>
      <div className="m-wf-list">
        {agents.map((app) => (
          <div key={app.id} className="m-wf-line">
            <AppMark app={app} size={36} />
            <button type="button" onClick={() => props.onTalk(app.bot_user!, app.name)}><strong>{app.name}</strong><small>{app.description}</small></button>
          </div>
        ))}
        {offers.known && agents.length === 0 && (
          <div className="m-wf-none">
            <I.Robot size={36} />
            <p>{t("wfNoAgents")}</p>
            <small>{t("wfNoAgentsAbout")}</small>
            <button type="button" className="m-green" onClick={props.onFind}>{t("wfFindAgents")}</button>
          </div>
        )}
      </div>
    </div>
  );
}
