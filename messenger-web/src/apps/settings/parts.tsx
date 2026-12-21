// What the pages of an app's settings share: a part of a page, a secret shown
// on asking, a switch, and saving a change to the app's manifest — every page
// changes the app through its manifest, as Slack's settings write it.
import { useState, type ReactNode } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import "./pages.css";
import { sayWhy } from "../../act";
import { callMethod } from "../../api";
import * as I from "../../icons";
import type { Choice } from "../../PeoplePicker";
import type { Words } from "../../words";
import type { Manifest, OwnApp } from "../model";

export type PageProps = {
  t: Words;
  language: string;
  people: Choice[];
  channels: Choice[];
  say: (text: string) => void;
  app: OwnApp;
  reload: () => Promise<void>;
  // The tokens and addresses made here, shown this once, kept while the app's settings are open.
  made: Record<string, string>;
  keep: (answer: Record<string, unknown> | null, names: string[]) => void;
  onClose: () => void;
};

export function Part({ title, help, children, aside }: { title: string; help?: ReactNode; children?: ReactNode; aside?: ReactNode }) {
  return (
    <section className="m-app-part">
      <div className="m-app-part-head"><h2>{title}</h2>{aside}</div>
      {help && <p className="m-dim">{help}</p>}
      {children}
    </section>
  );
}

/** A secret, hidden until it is asked to be seen, with copying it. */
export function Secret({ t, label, value, unread = false, onRenew }: { t: Words; label: string; value: string; unread?: boolean; onRenew?: () => void }) {
  const [seen, setSeen] = useState(false);
  const [copied, setCopied] = useState(false);
  if (unread) return (
    <div className="m-app-secret">
      <span>{label}</span>
      <span role="alert">{t("appSecretUnread")}</span>
      {onRenew && <button type="button" className="m-plain m-small" onClick={onRenew}>{t("appRenew")}</button>}
    </div>
  );
  return (
    <div className="m-app-secret">
      <span>{label}</span>
      <code>{seen ? value : "•".repeat(24)}</code>
      <button type="button" className="m-icon-button" aria-label={t(seen ? "appHide" : "appShow")} title={t(seen ? "appHide" : "appShow")} aria-pressed={seen} onClick={() => setSeen(!seen)}><I.Eye size={16} /></button>
      <button type="button" className="m-icon-button" aria-label={t("copy")} title={t("copy")} onClick={() => void copyText(value).then(setCopied)}>{copied ? <I.Check size={16} /> : <I.Copy size={16} />}</button>
      {onRenew && <button type="button" className="m-plain m-small" onClick={onRenew}>{t("appRenew")}</button>}
    </div>
  );
}

/** A value shown plainly, as Slack's settings show an app's ID. */
export function Shown({ label, value }: { label: string; value: string }) {
  return <div className="m-app-secret"><span>{label}</span><code>{value}</code></div>;
}

/** A switch at a part's head that turns a setting on or off. */
export function Switch({ label, on, off, onChange }: { label: string; on: boolean; off?: boolean; onChange: (on: boolean) => void }) {
  return (
    <label className="m-big-switch">
      <input type="checkbox" role="switch" aria-label={label} checked={on} disabled={off} onChange={(event) => onChange(event.target.checked)} />
    </label>
  );
}

/** A deep copy of a manifest to change. */
export function copyOf(manifest: Manifest): Manifest {
  return JSON.parse(JSON.stringify(manifest)) as Manifest;
}

/** Saves a change to the app's manifest, as each page's changes are made:
 * what the change makes of a copy of it; whether it went. */
export function useManifestSave(props: Pick<PageProps, "t" | "app" | "reload" | "say">) {
  const [going, setGoing] = useState(false);
  const save = async (change: (manifest: Manifest) => void): Promise<boolean> => {
    const manifest = copyOf(props.app.manifest);
    change(manifest);
    setGoing(true);
    const answer = await callMethod("apps.manifest.update", { app_id: props.app.id, manifest: JSON.stringify(manifest) });
    setGoing(false);
    if (!answer.ok) {
      sayWhy(answer.error);
      return false;
    }
    props.say(props.t(savedWord(props.app, answer)));
    await props.reload();
    return true;
  };
  return { save, going };
}

/** What saving a change says: that the app is to be installed again where it
 * asks more than it was given — an app installed nowhere only saved, as
 * Slack's settings say nothing more of one. */
export const savedWord = (app: OwnApp, answer: Record<string, unknown>) => (answer.permissions_updated && app.installation ? "appSavedBehind" : "appSaved");

/** Calls a method on the app, reading it again after; its answer, null when refused. */
export function useAppCall(props: Pick<PageProps, "app" | "reload">) {
  const [going, setGoing] = useState(false);
  const run = async (method: string, args: Record<string, string> = {}) => {
    setGoing(true);
    const answer = await callMethod(method, { app_id: props.app.id, ...args });
    setGoing(false);
    if (!answer.ok) sayWhy(answer.error);
    else void props.reload();
    return answer.ok ? (answer as Record<string, unknown>) : null;
  };
  return { run, going };
}

/** What was made here and is shown this once. */
export function ShownOnce({ t, made, name, label }: { t: Words; made: Record<string, string>; name: string; label: string }) {
  if (!made[name]) return null;
  return <><Secret t={t} label={label} value={made[name]!} /><p className="m-app-once"><I.Info size={14} /> {t("appShownOnce")}</p></>;
}
