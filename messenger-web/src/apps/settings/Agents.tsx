// An app's Agents and Work Object Previews pages, as Slack's: whether it is
// an agent people talk with — what it says of itself and the prompts it
// offers, fixed or set by its code — and whether the people who authorize it
// reach the messenger's MCP server with its tokens; and the kinds of things
// of its own system its links preview.
import { useState } from "react";

import * as I from "../../icons";
import type { Word } from "../../words";
import type { Manifest } from "../model";
import { Part, Switch, useManifestSave, type PageProps } from "./parts";

type Prompt = { title: string; message: string };
type Agent = { agent_description?: string; suggested_prompts?: Prompt[] };

/** How many fixed prompts an agent offers at most, each with a place of its own on the page, as Slack's. */
const PROMPTS = 4;
/** How long what an agent says of itself may be. */
const ABOUT_MOST = 300;
const fourOf = (given?: Prompt[]): Prompt[] => Array.from({ length: PROMPTS }, (_, at) => given?.[at] ?? { title: "", message: "" });

/** The person's scopes Slack's switch asks for its MCP server, and those of them one may leave out. */
const MCP_SCOPES = ["canvases:read", "canvases:write", "channels:history", "channels:read", "channels:write", "chat:write", "emoji:read", "files:read",
  "files:write", "groups:history", "groups:read", "groups:write", "im:history", "im:read", "im:write", "lists:read", "lists:write", "mpim:history",
  "mpim:read", "mpim:write", "pins:read", "pins:write", "reactions:read", "reactions:write", "search:read.files", "search:read.im", "search:read.mpim",
  "search:read.private", "search:read.public", "search:read.users", "todos:read", "todos:write", "users:read", "users:read.email"];
const MCP_OPTIONAL = ["canvases:read", "canvases:write", "chat:write", "files:read", "files:write", "groups:history", "im:history", "lists:read", "lists:write",
  "mpim:history", "pins:read", "pins:write", "search:read.files", "search:read.im", "search:read.mpim", "search:read.private", "todos:read", "todos:write"];

/** A list with what it lacks of more, each once, in order. */
const joined = (now: string[] | undefined, more: string[]) => [...(now ?? []), ...more.filter((one) => !(now ?? []).includes(one))];

export function Agents(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const agent = (app.manifest.features?.agent_view ?? null) as Agent | null;
  // Switched off, what it said of itself as one is kept and comes back as it is switched on again.
  const said = agent ?? app.kept_agent_view ?? null;
  const [on, setOn] = useState(agent !== null);
  const [about, setAbout] = useState(said?.agent_description ?? "");
  const [fixed, setFixed] = useState(Boolean(said?.suggested_prompts?.length));
  const [prompts, setPrompts] = useState(fourOf(said?.suggested_prompts));
  const offered = () => (fixed ? prompts.filter((one) => one.title.trim() && one.message.trim()) : []);
  const left = ABOUT_MOST - [...about].length;
  const mcp = Boolean(app.manifest.settings?.is_mcp_enabled);
  // An agent as Slack saves one: its view, its bot always online and the
  // scope it answers with; what it says of itself only once it says it.
  const asAgent = (manifest: Manifest, view: Agent) => {
    manifest.features = { ...manifest.features, agent_view: view, bot_user: { ...manifest.features?.bot_user, always_online: true } };
    manifest.oauth_config = { ...manifest.oauth_config, scopes: { ...manifest.oauth_config?.scopes, bot: joined(manifest.oauth_config?.scopes?.bot, ["assistant:write"]) } };
  };
  // Saved the moment it is switched, as Slack's, and switched back if that is
  // refused: on, it is an agent before it says what it is — or with what it
  // said and offered before it was switched off; off, it is none any more and
  // keeps no agent's scope.
  const turn = (next: boolean) => {
    setOn(next);
    if (next === (agent !== null)) return;
    void save((manifest) => {
      if (next) return asAgent(manifest, { ...(about.trim() ? { agent_description: about.trim() } : {}), suggested_prompts: offered() });
      const features = { ...manifest.features };
      delete features.agent_view;
      manifest.features = features;
      const scopes = manifest.oauth_config?.scopes;
      if (scopes?.bot) manifest.oauth_config = { ...manifest.oauth_config, scopes: { ...scopes, bot: scopes.bot.filter((one) => one !== "assistant:write") } };
    }).then((saved) => saved || setOn(!next));
  };
  const keep = () => void save((manifest: Manifest) => asAgent(manifest, { agent_description: about.trim(), suggested_prompts: offered() }));
  const prompt = (at: number, change: Partial<Prompt>) => setPrompts(prompts.map((was, i) => (i === at ? { ...was, ...change } : was)));
  return (
    <div className="m-app-parts">
      <Part title={t("appAgentsLead")} help={t("appAgentsLeadHelp")} />
      <Part title={t("appAgentExperience")} aside={<Switch label={t("appAgentExperience")} on={on} off={going} onChange={turn} />}>
        <p className="m-dim">{t("appAgentExperienceHelp")}</p>
        <ul className="m-app-points">
          <li>{t("appAgentPointThreads")}</li>
          <li>{t("appAgentPointNames")}</li>
          <li>{t("appAgentPointTop")}</li>
        </ul>
        {on && (
          <>
            {/* How much more it may say shows over the box's corner while it is typed in, as Slack's; past
                its most, the box and the count turn red, a line below says so and it can't be saved. */}
            <label className="m-app-field m-app-agent"><span>{t("appAgentAbout")}</span>
              <span className="m-app-counted">
                <textarea rows={4} value={about} aria-invalid={left < 0 || undefined} placeholder={t("appAgentAboutHint")} onChange={(event) => setAbout(event.target.value)} />
                <span className="m-app-count" aria-hidden="true">{left}</span>
                <span className="m-said-aloud" role="status">{t("appAgentAboutLeft", { n: left })}</span>
              </span>
              {left < 0 && <span className="m-app-over" role="alert"><I.Warning size={16} /> {t("appAgentAboutTooLong", { n: ABOUT_MOST })}</span>}
            </label>
            <h3>{t("appAgentPrompts")}</h3>
            <p className="m-dim">{t("appAgentPromptsHelp")}</p>
            <label className="m-org-where"><input type="radio" name="prompts" checked={!fixed} onChange={() => setFixed(false)} /> {t("appAgentDynamic")}</label>
            <p className="m-dim m-app-indent">{t("appAgentDynamicHelp")}</p>
            <label className="m-org-where"><input type="radio" name="prompts" checked={fixed} onChange={() => setFixed(true)} /> {t("appAgentFixed")}</label>
            <p className="m-dim m-app-indent">{t("appAgentFixedHelp")}</p>
            {/* Fixed, its four prompts at once, each a title and what it sends, as Slack's. */}
            {fixed && prompts.map((one, at) => (
              <div key={at} className="m-app-field m-app-agent">
                <label className="m-app-field"><span>{t("appAgentPromptN", { n: at + 1 })}</span>
                  <input placeholder={t("appAgentPromptTitle")} value={one.title} onChange={(event) => prompt(at, { title: event.target.value })} /></label>
                <textarea rows={4} aria-label={t("appAgentPromptMessage")} placeholder={t("appAgentPromptMessage")} value={one.message}
                  onChange={(event) => prompt(at, { message: event.target.value })} />
              </div>
            ))}
            <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going || !about.trim() || left < 0} onClick={keep}>{t("save")}</button></div>
          </>
        )}
      </Part>
      <Part title={t("appMcpServer")} help={t("appMcpServerHelp")}
        aside={<Switch label={t("appMcpServerOn")} on={mcp} off={going} onChange={(next) => void save((manifest) => {
          manifest.settings = { ...manifest.settings, is_mcp_enabled: next || undefined };
          if (next) {
            const scopes = manifest.oauth_config?.scopes ?? {};
            manifest.oauth_config = { ...manifest.oauth_config, scopes: { ...scopes, user: joined(scopes.user, MCP_SCOPES), user_optional: joined(scopes.user_optional, MCP_OPTIONAL) } };
          }
        })} />} />
    </div>
  );
}

/** The kinds of things of an app's own system its links preview as Work Objects, each with what it is. */
const ENTITY_TYPES: [string, Word][] = [["slack#/entities/file", "appEntityFile"], ["slack#/entities/task", "appEntityTask"],
  ["slack#/entities/incident", "appEntityIncident"], ["slack#/entities/content_item", "appEntityContentItem"],
  ["slack#/entities/calendar_event", "appEntityCalendarEvent"], ["slack#/entities/item", "appEntityItem"]];
const entityWord = (kind: string): Word => ENTITY_TYPES.find(([one]) => one === kind)?.[1] ?? "appEntityItem";

export function WorkObjects(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const shown = app.manifest.features?.rich_previews;
  const [on, setOn] = useState(Boolean(shown?.is_active));
  const [types, setTypes] = useState<string[]>(shown?.entity_types ?? []);
  const left = ENTITY_TYPES.map(([one]) => one).filter((one) => !types.includes(one));
  const keep = (active: boolean, kinds: string[]) => void save((manifest) => {
    manifest.features = { ...manifest.features, rich_previews: { ...manifest.features?.rich_previews, is_active: active, entity_types: kinds } };
  });
  return (
    <div className="m-app-parts">
      <Part title={t("appWorkObjects")} help={t("appWorkObjectsHelp")}
        aside={<Switch label={t("appWorkObjectsOn")} on={on} off={going} onChange={(next) => (setOn(next), shown && !next && keep(false, types))} />}>
        {on && (
          <>
            <h3>{t("appWorkObjectTypes")}</h3>
            <p className="m-dim">{t("appWorkObjectTypesHelp")}</p>
            <table className="m-app-table">
              <thead><tr><th>{t("appWorkObjectType")}</th><th>{t("appWorkObjectAbout")}</th><th /></tr></thead>
              <tbody>
                {types.map((one) => (
                  <tr key={one}>
                    <td><code>{one}</code></td><td>{t(entityWord(one))}</td>
                    <td><button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => setTypes(types.filter((was) => was !== one))}><I.Trash size={14} /></button></td>
                  </tr>
                ))}
              </tbody>
            </table>
            {left.length > 0 && (
              <select aria-label={t("appWorkObjectAdd")} value="" onChange={(event) => event.target.value && setTypes([...types, event.target.value])}>
                <option value="">{t("appWorkObjectAdd")}</option>
                {left.map((one) => <option key={one} value={one}>{one}</option>)}
              </select>
            )}
            <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going || types.length === 0} onClick={() => keep(true, types)}>{t("save")}</button></div>
          </>
        )}
      </Part>
    </div>
  );
}
