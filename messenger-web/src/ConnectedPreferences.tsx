// 환경설정 › 연결된 계정: what connecting one's account to other apps brings;
// signing in with Leafen, found on the apps' page; the apps one connected to
// see what their links hold (standardized sign-in), with whether apps may ask
// to connect at all; and the accounts workflows set up with — none, as Leafen's
// workflows keep no one else's account.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import type { ConnectedApp as Connected } from "./appConnectionsWire.generated";
import { broadcast } from "./liveBus";
import { ReadFailed } from "./FailedLine";
import { PrefTick } from "./prefParts";
import { useEvery } from "./useEvery";
import { Avatar } from "./ui";
import type { Words } from "./words";

export function ConnectedPreferences({ t, onClose }: { t: Words; onClose: () => void }) {
  const apps = useEvery<Connected>("apps.userConnection.list", "apps");
  return (
    <section>
      <h3 className="m-pref-title">{t("connectedTitle")}</h3>
      <p className="m-pref-about">{t("connectedHint")}</p>
      <h4>{t("connectedSignIn")}</h4>
      <p className="m-pref-about">
        {sentencePlaces({
          page: <button type="button" className="m-link-button" onClick={() => (onClose(), broadcast({ type: "open_tools", open: "apps" }))}>{t("connectedAppsPage")}</button>,
        }, (at) => t("connectedSignInHint", at))}
      </p>
      <h4>{t("connectedLinks")}</h4>
      <p className="m-pref-about">{t("connectedLinksHint")}</p>
      <PrefTick name="app_connections" byDefault words={t("connectedAllow")} />
      {apps.why ? (
        <ReadFailed t={t} why={apps.why} words={t("connectedFailed")} onRetry={apps.again} />
      ) : apps.items.length === 0 ? (
        apps.known && <p className="m-pref-about">{t("connectedNone")}</p>
      ) : apps.items.map((one) => (
        <div key={one.app_id} className="m-vip-row">
          <Avatar name={one.name} size={36} id={one.bot_id} />
          <strong>{one.name}</strong>
        </div>
      ))}
      <h4>{t("connectedWorkflows")}</h4>
      <p className="m-pref-about">{t("connectedWorkflowsHint")}</p>
      <p className="m-pref-about">{t("connectedWorkflowsNone")}</p>
    </section>
  );
}
