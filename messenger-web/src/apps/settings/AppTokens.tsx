// An app's app-level tokens, on its Basic Information: those it holds by name
// and scope, each opened to see who made it, when, and to revoke it; one
// generated of a name and scopes in a window that shows it once; and rotating
// them, opted in to for good.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { Confirm, Over } from "../../Confirm";
import * as I from "../../icons";
import { SelectField } from "../../SelectField";
import type { AppLevelToken, AppObject } from "../../appsWire.generated";
import type { Word, Words } from "../../words";
import type { OwnApp } from "../model";
import { Part, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";
import { listed } from "../../namesSaid";

/** A token as its line shows it: one just made is known by its name and scopes until the app is read again. */
export type TokenLine = Pick<AppLevelToken, "id" | "name" | "scopes" | "created"> & Partial<AppLevelToken>;
/** What an app's settings read of it beside its manifest. */
export type AppLevel = Pick<AppObject, "app_level_tokens" | "authed_users" | "delayed_events">;
export const levelOf = (app: OwnApp) => app as OwnApp & AppLevel;

/** The scopes an app-level token may be given, each with what it lets it do. */
const SCOPES: [string, Word][] = [
  ["connections:write", "appScopeConnectionsWrite"],
  ["authorizations:read", "appScopeAuthorizationsRead"],
  ["app_configurations:write", "appScopeConfigurationsWrite"],
];
const MOST = 10;

export type Made = { line: TokenLine; token: string; refresh?: string };

export function AppLevelTokens(props: PageProps) {
  const { t, app } = props;
  const tokens = levelOf(app).app_level_tokens ?? [];
  const rotating = Boolean(app.manifest.settings?.app_level_token_rotation_enabled);
  const [making, setMaking] = useState(false);
  const [open, setOpen] = useState<Made | TokenLine | null>(null);
  const [optingIn, setOptingIn] = useState(false);
  const { save, going } = useManifestSave(props);
  return (
    <Part title={t("appLevelTokens")} help={t("appLevelTokensHelp")}>
      <table className="m-app-table m-app-tokens">
        <thead>
          <tr className="m-app-tokens-head"><th colSpan={2}>{t("appLevelTokensCount")}</th></tr>
          {tokens.length > 0 && <tr><th>{t("appTokenName")}</th><th>{t("appTokenScope")}</th></tr>}
        </thead>
        <tbody>
          {tokens.map((line) => (
            <tr key={line.id}>
              <td><button type="button" className="m-link-button" onClick={() => setOpen(line)}>{line.name || line.id}</button></td>
              <td>{listed(line.scopes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="m-app-part-head m-app-token-rotation">
        <h3>{t("appTokenRotation")}</h3>
        <Switch label={t("appTokenRotation")} on={rotating} off={going || rotating} onChange={(next) => next && setOptingIn(true)} />
      </div>
      <p className="m-dim">{t(rotating ? "appTokenRotationOn" : "appTokenRotationHelp")}</p>
      <div className="m-app-buttons">
        <button type="button" className="m-plain" disabled={tokens.length >= MOST} onClick={() => setMaking(true)}>{t("appMakeToken")}</button>
      </div>
      {making && <Generate {...props} onClose={() => setMaking(false)} onMade={(made) => (setMaking(false), setOpen(made))} />}
      {open && <TokenWindow {...props} open={open} onClose={() => setOpen(null)} />}
      {optingIn && (
        <Confirm t={t} title={t("appTokenRotationTitle")} yes={t("appOptIn")} onClose={() => setOptingIn(false)}
          onYes={() => {
            setOptingIn(false);
            void save((manifest) => {
              manifest.settings = { ...manifest.settings, app_level_token_rotation_enabled: true };
            });
          }}>
          <p>{t("appTokenRotationAsk")}</p>
          <p>{t("appTokenRotationForGood")}</p>
        </Confirm>
      )}
    </Part>
  );
}

/** Generating a token: its name and the scopes it is given, asked in a window — Generate waits for
 * both. */
export function Generate(props: PageProps & { first?: string[]; onClose: () => void; onMade: (made: Made) => void }) {
  const { t } = props;
  const [name, setName] = useState("");
  const [scopes, setScopes] = useState<string[]>(props.first ?? []);
  const [picking, setPicking] = useState(false);
  const { run, going } = useAppCall(props);
  const left = SCOPES.filter(([scope]) => !scopes.includes(scope));
  const generate = async () => {
    const answer = await run("apps.tokens.create", { name: name.trim(), scopes: scopes.join(",") });
    if (!answer) return;
    props.onMade({ line: { id: "", name: name.trim(), scopes, created: Math.floor(Date.now() / 1000), is_rotating: Boolean(answer.refresh_token) },
      token: String(answer.app_token ?? ""), refresh: answer.refresh_token ? String(answer.refresh_token) : undefined });
  };
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-app-token-window" role="dialog" aria-label={t("appTokenGenerateTitle")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), void generate())}>
        <div className="m-dialog-head">
          <h2>{t("appTokenGenerateTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-app-field"><span>{t("appTokenName")}</span>
          <input autoFocus value={name} maxLength={255} placeholder={t("appTokenNameHint")} onChange={(event) => setName(event.target.value)} /></label>
        <strong>{t("appTokenScopes")}</strong>
        <ScopeTable t={t} scopes={scopes} onTakeOut={(scope) => setScopes(scopes.filter((one) => one !== scope))} />
        {picking ? (
          <div className="m-app-row m-app-token-pick">
            <div><SelectField label={t("appTokenAddScope")} value="" placeholder={t("appTokenPickScope")} search opened
              options={left.map(([scope, about]) => ({ value: scope, label: scope, about: t(about) }))}
              onChange={(scope) => (setScopes([...scopes, scope]), setPicking(false))} /></div>
            <button type="button" className="m-icon-button" aria-label={t("cancel")} onClick={() => setPicking(false)}><I.Close size={16} /></button>
          </div>
        ) : (
          <div className="m-app-buttons"><button type="button" className="m-plain m-small" disabled={left.length === 0} onClick={() => setPicking(true)}>{t("appTokenAddScope")}</button></div>
        )}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={going || !name.trim() || scopes.length === 0}>{t("appTokenGenerate")}</button>
        </div>
      </form>
    </Over>
  );
}

/** The scopes a token has or is to have, each with what it lets it do. */
function ScopeTable({ t, scopes, onTakeOut }: { t: Words; scopes: string[]; onTakeOut?: (scope: string) => void }) {
  return (
    <table className="m-app-table">
      <thead><tr><th>{t("appTokenScope")}</th><th>{t("appTokenScopeAbout")}</th>{onTakeOut && <th />}</tr></thead>
      <tbody>
        {scopes.map((scope) => {
          const about = SCOPES.find(([one]) => one === scope)?.[1];
          return (
            <tr key={scope}>
              <td><code>{scope}</code></td><td>{about ? t(about) : ""}</td>
              {onTakeOut && <td><button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => onTakeOut(scope)}><I.Trash size={14} /></button></td>}
            </tr>
          );
        })}
        {scopes.length === 0 && <tr><td colSpan={onTakeOut ? 3 : 2} className="m-dim">{t("appTokenNoScopes")}</td></tr>}
      </tbody>
    </table>
  );
}

/** A token's properties, in a window: who made it and when, the token itself just after it is made
 * (with its refresh token when it rotates), its scopes, and revoking it. */
export function TokenWindow(props: PageProps & { open: Made | TokenLine; onClose: () => void }) {
  const { t, language } = props;
  const made = "token" in props.open ? props.open : null;
  const line = made ? made.line : (props.open as TokenLine);
  const [asking, setAsking] = useState(false);
  const { run, going } = useAppCall(props);
  // The one just made is found among the app's by its name and time once read again.
  const standing = levelOf(props.app).app_level_tokens ?? [];
  const known = line.id ? line : standing.filter((one) => one.name === line.name).sort((a, b) => b.created - a.created)[0];
  const id = known?.id ?? "";
  const maker = props.people.find((one) => one.id === known?.created_by)?.name ?? "";
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-app-token-window" role="dialog" aria-label={line.name || line.id} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{line.name || line.id}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dim">{t("appTokenProperties")}</p>
        <dl className="m-app-token-facts">
          <dt>{t("appTokenMadeBy")}</dt><dd>{maker}</dd>
          <dt>{t("appTokenMadeOn")}</dt><dd>{new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date(line.created * 1000))}</dd>
        </dl>
        {made ? (
          <>
            <ShownToken t={t} label={t(made.refresh ? "appTokenAccess" : "appTokenToken")} value={made.token} />
            {made.refresh && <ShownToken t={t} label={t("appTokenRefresh")} value={made.refresh} />}
            <p className="m-app-once"><I.Info size={14} /> {t(made.refresh ? "appTokenCopyBoth" : "appShownOnce")}</p>
          </>
        ) : <p className="m-app-once"><I.Info size={14} /> {t("appTokenShownBefore")}</p>}
        <div className="m-app-buttons">
          <button type="button" className="m-plain m-small m-danger" disabled={going || !id} onClick={() => setAsking(true)}>{t("appTokenRevoke")}</button>
        </div>
        <ScopeTable t={t} scopes={line.scopes} />
        <div className="m-modal-buttons"><button type="button" className="m-green" onClick={props.onClose}>{t("done")}</button></div>
      </div>
      {asking && (
        <Confirm t={t} danger title={t("appTokenRevokeTitle")} help={t("appTokenRevokeHelp")} no={t("appTokenRevokeNo")} yes={t("appTokenRevokeYes")}
          onClose={() => setAsking(false)} onYes={() => {
            setAsking(false);
            void run("apps.tokens.revoke", { token_id: id }).then((answer) => answer && props.onClose());
          }} />
      )}
    </Over>
  );
}

/** A token shown this once, in full, with copying it. */
function ShownToken({ t, label, value }: { t: Words; label: string; value: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="m-app-secret">
      <span>{label}</span>
      <code>{value}</code>
      <button type="button" className="m-icon-button" aria-label={t("copy")} title={t("copy")} onClick={() => void copyText(value).then(setCopied)}>
        {copied ? <I.Check size={16} /> : <I.Copy size={16} />}
      </button>
    </div>
  );
}
