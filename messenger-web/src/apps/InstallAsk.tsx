// Installing an app one looks after: what it asks for is read and allowed first
// (AllowPage.tsx), as anyone else's is, whether it was just made or is
// installed again. What the yes gave — its tokens and its webhook's address,
// shown this once — goes to the app's page (app_installed_here).
import { useEffect, useState } from "react";

import { sayWhy } from "../act";
import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import type { Words } from "../words";
import { AllowPage, yesArgs, type Asked, type Channel, type Yes } from "./AllowPage";
import type { OwnApp } from "./model";

/** Asks to install an app: in the workspace named, or the one one is in; org has it over the organization at first. */
export const askInstall = (app: string, more: { org?: boolean; team?: string } = {}) => broadcast({ type: "install_app", app, ...more });

export type InstallAsked = { app: string; org?: boolean; team?: string };

export function InstallAsk({ t, of, channels, onClose }: { t: Words; of: InstallAsked; channels: Channel[]; onClose: () => void }) {
  const [asked, setAsked] = useState<Asked | null>(null);
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const placed: Record<string, string> = of.team ? { team_id: of.team } : {};
  useEffect(() => {
    void Promise.all([callMethod("apps.info", { app_id: of.app, ...placed }), callMethod("team.info", of.team ? { team: of.team } : {})]).then(([info, place]) => {
      if (!info.ok) return setWhy(info.error);
      if (!place.ok) return setWhy(place.error);
      const app = info.app as OwnApp;
      const { bot = [], user = [] } = app.manifest.oauth_config?.scopes ?? {};
      setAsked({
        app, bot_scopes: bot, user_scopes: user, team: String(place.team.name), team_id: String(place.team.id), asks_channel: bot.includes("incoming-webhook"),
        bot_name: app.manifest.features?.bot_user?.display_name, unfurl_domains: app.manifest.features?.unfurl_domains, can_install_org: app.can_install_org, org_name: app.org_name,
      });
    });
  }, [of.app, of.team]);
  const allow = async (yes: Yes) => {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("apps.install", { app_id: of.app, ...placed, ...yesArgs(yes) });
    if (!answer.ok) return (setGoing(false), setWhy(answer.error));
    // A server before the channel was asked for here makes the webhook by itself, apart.
    const hook = yes.channel && !answer.incoming_webhook ? await callMethod("apps.webhooks.create", { app_id: of.app, ...placed, channel: yes.channel }) : null;
    setGoing(false);
    if (hook && !hook.ok) sayWhy(hook.error);
    broadcast({ type: "app_installed_here", app: of.app, answer: hook?.ok ? { ...answer, incoming_webhook: hook.webhook } : answer });
    onClose();
  };
  return <AllowPage t={t} asked={asked} why={why} going={going} channels={channels} orgFirst={Boolean(of.org)} onAllow={(yes) => void allow(yes)} onCancel={onClose} onClose={onClose} />;
}
