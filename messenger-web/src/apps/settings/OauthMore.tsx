// The parts of an app's OAuth & Permissions and Event Subscriptions pages
// that ask before what can't be undone, as Slack's: opting in to PKCE for
// good, revoking every OAuth token the app was given, and whether the events
// it missed are tried again for a day.
import { useState } from "react";

import { Confirm } from "../../Confirm";
import { levelOf } from "./AppTokens";
import { Part, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";

/** Proof Key for Code Exchange: once opted in, the app may trade a code
 * with its verifier alone, and must where it sends people back to an
 * address of its own scheme. */
export function Pkce(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const [asking, setAsking] = useState(false);
  const on = Boolean(app.manifest.oauth_config?.pkce_enabled);
  return (
    <Part title={t("appPkce")} help={t(on ? "appPkceOn" : "appPkceHelp")}>
      {!on && <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going} onClick={() => setAsking(true)}>{t("appOptIn")}</button></div>}
      {asking && (
        <Confirm t={t} title={t("appPkceTitle")} yes={t("appOptIn")} onClose={() => setAsking(false)}
          onYes={() => {
            setAsking(false);
            void save((manifest) => {
              manifest.oauth_config = { ...manifest.oauth_config, pkce_enabled: true };
            });
          }}>
          <p>{t("appPkceAsk")}</p>
          <p>{t("appPkceForGood")}</p>
        </Confirm>
      )}
    </Part>
  );
}

/** Revoking every OAuth token the app was given, wherever it is installed:
 * the people who use it grant it again. */
export function RevokeAll(props: PageProps) {
  const { t } = props;
  const { run, going } = useAppCall(props);
  const [asking, setAsking] = useState(false);
  return (
    <Part title={t("appRevokeAll")} help={t("appRevokeAllHelp")}>
      <div className="m-app-buttons"><button type="button" className="m-red" disabled={going} onClick={() => setAsking(true)}>{t("appRevokeAllButton")}</button></div>
      {asking && (
        <Confirm t={t} danger title={t("appRevokeAllTitle")} no={t("appTokenRevokeNo")} yes={t("appRevokeAllYes")} onClose={() => setAsking(false)}
          onYes={() => {
            setAsking(false);
            void run("apps.tokens.revokeAll").then((answer) => answer && props.say(t("appRevokedAll")));
          }}>
          <p>{t("appRevokeAllAsk")}</p>
          <p>{t("appRevokeAllAfter")}</p>
        </Confirm>
      )}
    </Part>
  );
}

/** Delayed Events: what the app missed is tried again hourly for a day
 * after its first tries. */
export function DelayedEvents(props: PageProps) {
  const { t, app } = props;
  const { run, going } = useAppCall(props);
  const on = Boolean(levelOf(app).delayed_events);
  return (
    <Part title={t("appDelayedEvents")} help={t("appDelayedEventsHelp")}
      aside={<Switch label={t("appDelayedEvents")} on={on} off={going} onChange={(next) => void run("apps.settings.update", { delayed_events: String(next) })} />} />
  );
}
