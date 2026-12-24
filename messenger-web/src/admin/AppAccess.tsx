// Who an installed app's settings and what it hears are open to, in a window
// from its row: the people who look after it, its app-level tokens and who made
// each, and where it is told things. Someone who may not change the app now, and
// a token by one, are marked: each may be as it should, and is ended here where
// it isn't. Once nobody looks after the app, it is taken over here.
import { useState } from "react";

import type { AppAccess as Access } from "../appsWire.generated";
import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import type { Words } from "../words";
import { act } from "./adminCalls";

type Ending = { method: string; args: Record<string, string>; title: string; help: string; yes: string };

export function AppAccess(props: { t: Words; language: string; app: { id: string; name: string }; access: Access; onClose: () => void; onDone: () => void }) {
  const { t, app, access } = props;
  const [ending, setEnding] = useState<Ending | null>(null);
  const day = new Intl.DateTimeFormat(props.language, { dateStyle: "medium" });
  const takeAway = (one: Access["collaborators"][number]): Ending => ({
    method: "admin.apps.collaborators.remove", args: { user_id: one.user_id }, title: t("removeOne", { name: one.name }), help: t("appAccessTakeAway", { name: one.name, app: app.name }), yes: t("remove"),
  });
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-app-access" role="dialog" aria-label={t("appAccessTitle", { app: app.name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("appAccessTitle", { app: app.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <h3>{t("appLookedAfter")}</h3>
        <p className="m-dim">{t("appAccessPeopleHelp")}</p>
        <ul>
          {access.collaborators.map((one) => (
            <li key={one.user_id}>
              <span><strong>{one.name}</strong>{one.is_outside && <small className="m-app-access-mark"><I.Info size={14} /> {t("appAccessOutside")}</small>}</span>
              <button type="button" className="m-plain m-small" aria-label={t("removeOne", { name: one.name })} onClick={() => setEnding(takeAway(one))}>{t("remove")}</button>
            </li>
          ))}
        </ul>
        {access.nobody_looks && (
          <div className="m-app-access-over">
            <p>{t("appAccessNobody")}</p>
            <button type="button" className="m-green m-small" onClick={() => setEnding({
              method: "admin.apps.takeOver", args: {}, title: t("appAccessOverTitle", { app: app.name }), help: t("appAccessOverHelp"), yes: t("appAccessOver"),
            })}>{t("appAccessOver")}</button>
          </div>
        )}
        <h3>{t("appLevelTokens")}</h3>
        <p className="m-dim">{t(access.app_level_tokens.length > 0 ? "appAccessTokensHelp" : "appAccessNoTokens")}</p>
        <ul>
          {access.app_level_tokens.map((one) => (
            <li key={one.id}>
              <span><strong>{one.name || one.id}</strong>
                <small>{[one.created_by_name, day.format(new Date(one.created * 1000))].filter(Boolean).join(" · ")}</small>
                {one.is_outside && <small className="m-app-access-mark"><I.Info size={14} /> {t("appAccessTokenOutside")}</small>}</span>
              <button type="button" className="m-plain m-small" aria-label={`${t("appTokenRevoke")} ${one.name || one.id}`} onClick={() => setEnding({
                method: "apps.tokens.revoke", args: { token_id: one.id }, title: t("appTokenRevokeTitle"), help: t("appTokenRevokeHelp"), yes: t("appTokenRevoke"),
              })}>{t("appTokenRevoke")}</button>
            </li>
          ))}
        </ul>
        <h3>{t("appAccessTold")}</h3>
        <ul>
          {access.socket_mode && <li>{t("appAccessSocket")}</li>}
          {access.addresses.map((address) => <li key={address}><code>{address}</code></li>)}
          {!access.socket_mode && access.addresses.length === 0 && <li className="m-dim">{t("appAccessNowhere")}</li>}
        </ul>
        <p>{t(access.may_change ? "appAccessAdvice" : "appAccessAdviceOrg")}</p>
        <div className="m-modal-buttons">
          {access.may_change && <button type="button" className="m-plain" onClick={() => (props.onClose(), broadcast({ type: "open_tools", open: app.id }))}>{t("appCardSettings")}</button>}
          <button type="button" className="m-green" onClick={props.onClose}>{t("done")}</button>
        </div>
      </div>
      {ending && (
        <Confirm t={t} danger={ending.method !== "admin.apps.takeOver"} title={ending.title} help={ending.help} yes={ending.yes} onClose={() => setEnding(null)}
          onYes={() => {
            setEnding(null);
            void act(ending.method, { app_id: app.id, ...ending.args }).then((went) => went && props.onDone());
          }} />
      )}
    </Over>
  );
}
