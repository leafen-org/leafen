import { Trans, useTranslation } from "react-i18next";
import { GuidePlayer } from "@/components/guide/GuidePlayer";
import { agentPasteGuideScreens } from "./agentPasteGuideScreens";
import s from "./AgentPasteGuide.module.css";

// How long each scene plays: the agent's two take the longer, as more
// happens in them.
const SCENE_MS = [3000, 4600, 5400, 3000];

/**
 * The moving guide under "Copy text": copy the text in Leafen, paste it into
 * the chat with the agent one uses and send it, allow it what it asks, and
 * Leafen says it connected. The agent in it is nobody's product in
 * particular; the line under it names the apps the text was pasted into and
 * connected from, and says where an app that only chats, which a pasted text
 * can't connect, connects instead. `place` draws Leafen's screens as the place
 * the guide stands in.
 */
export function AgentPasteGuide({ place, chatAppsWay, onChatAppsWay }: {
  place: "firstRun" | "settings";
  /** What the line sends a chat app's person to: the folded other ways, or the public address it needs first. */
  chatAppsWay: "otherWays" | "publicAddress";
  /** Shows it. */
  onChatAppsWay: () => void;
}) {
  const { t } = useTranslation(["agentPasteGuide", "firstInstall", "workspaceSettingsDialog", "common"]);
  const scenes = t("agentPasteGuide:steps", { returnObjects: true }) as { title: string; caption: string }[];
  const agentName = t("agentPasteGuide:mock.agentName");
  const screens = agentPasteGuideScreens({
    place,
    leafenWindow: t("agentPasteGuide:mock.leafenWindow"),
    stepTitle: t("firstInstall:agentsTitle"),
    stepBody: t("firstInstall:agentsBody"),
    copy: t("workspaceSettingsDialog:agents.copyText"),
    more: t("workspaceSettingsDialog:agents.more"),
    later: t("firstInstall:later"),
    copied: t("common:copiedToClipboard"),
    connected: t("firstInstall:agentsConnected", { names: agentName }),
    connectedBody: t("firstInstall:agentsConnectedBody"),
    continueLabel: t("firstInstall:agentsContinue"),
    navAgents: t("workspaceSettingsDialog:navAiConnections"),
    settingsLead: t("workspaceSettingsDialog:agents.meta"),
    pasteHint: t("workspaceSettingsDialog:agents.pasteHint"),
    connectedListTitle: t("workspaceSettingsDialog:agents.connectedTitle"),
    agentName,
    agentGreeting: t("agentPasteGuide:mock.agentGreeting"),
    writeHint: t("agentPasteGuide:mock.writeHint"),
    paste: t("agentPasteGuide:mock.paste"),
    pasted: t("agentPasteGuide:mock.pasted"),
    agentStart: t("agentPasteGuide:mock.agentBegins"),
    agentAsks: t("agentPasteGuide:mock.agentAsks"),
    allow: t("agentPasteGuide:mock.allow"),
    allowed: t("agentPasteGuide:mock.allowed"),
    agentDone: t("agentPasteGuide:mock.agentConnected"),
  });
  return (
    <div>
      <GuidePlayer
        label={t("agentPasteGuide:region")}
        shows={t("agentPasteGuide:shows")}
        scenes={scenes.map((scene, index) => ({ ...scene, picture: screens[index], durationMs: SCENE_MS[index] }))}
      />
      <p className={s.tried} data-agent-tried-apps>
        {t("agentPasteGuide:tried")}
        <br />
        <Trans t={t} i18nKey={`agentPasteGuide:chatOnly.${chatAppsWay}`} values={{ ways: t("workspaceSettingsDialog:agents.more") }}
          components={{ way: <button type="button" className={s.way} onClick={onChatAppsWay} data-agent-chat-apps-way={chatAppsWay} /> }} />
      </p>
    </div>
  );
}
