// An app's Interactivity & Shortcuts page: where its presses go (none needed
// over Socket Mode), its shortcuts — made in a window of two steps, where the
// shortcut appears and then its name, description and callback ID beside a
// preview on each platform (ShortcutPreview.tsx) — and where its select menus
// load options.
import { useState } from "react";

import { Over } from "../../Confirm";
import * as I from "../../icons";
import type { Words } from "../../words";
import type { Manifest } from "../model";
import { Part, Switch, useManifestSave, type PageProps } from "./parts";
import { ShortcutPreview } from "./ShortcutPreview";

type Shortcut = NonNullable<NonNullable<Manifest["features"]>["shortcuts"]>[number];

/** An address a page sets, saved by itself. */
function AddressField({ label, value, off, t, onSave }: { label: string; value: string; off: boolean; t: Words; onSave: (address: string) => void }) {
  const [typed, setTyped] = useState(value);
  return (
    <div className="m-app-row">
      <label className="m-app-field"><span>{label}</span><input type="url" value={typed} placeholder="https://" onChange={(event) => setTyped(event.target.value)} /></label>
      <button type="button" className="m-green" disabled={off || typed === value} onClick={() => onSave(typed.trim())}>{t("appSaveChanges")}</button>
    </div>
  );
}

export function InteractivityPage(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const [making, setMaking] = useState(false);
  const asked = app.manifest.settings?.interactivity ?? {};
  const socket = Boolean(app.manifest.settings?.socket_mode_enabled);
  const shortcuts = app.manifest.features?.shortcuts ?? [];
  const setAsked = (change: Partial<typeof asked>) => void save((manifest) => {
    manifest.settings = { ...manifest.settings, interactivity: { ...manifest.settings?.interactivity, ...change } };
  });
  const setShortcuts = (change: (now: Shortcut[]) => Shortcut[]) => save((manifest) => {
    manifest.features = { ...manifest.features, shortcuts: change(manifest.features?.shortcuts ?? []) };
  });
  return (
    <div className="m-app-parts">
      <Part title={t("appInteractivity")} help={t("appInteractivityHelp")}
        aside={<Switch label={t("appInteractivity")} on={Boolean(asked.is_enabled)} off={going} onChange={(next) => setAsked({ is_enabled: next })} />}>
        {asked.is_enabled && (socket ? <p className="m-dim">{t("appSocketNoUrl")}</p>
          : <AddressField t={t} label={t("appRequestUrl")} value={asked.request_url ?? ""} off={going} onSave={(address) => setAsked({ request_url: address || undefined })} />)}
      </Part>
      <Part title={t("appShortcuts")} help={t("appShortcutsHelp")}>
        {shortcuts.length > 0 ? (
          <table className="m-app-table">
            <thead><tr><th>{t("appShortcutName")}</th><th>{t("appShortcutWhere")}</th><th>{t("appCallbackId")}</th><th /></tr></thead>
            <tbody>
              {shortcuts.map((one) => (
                <tr key={one.callback_id}>
                  <td>{one.name}</td><td>{t(one.type === "message" ? "appShortcutMessages" : "appShortcutGlobal")}</td><td><code>{one.callback_id}</code></td>
                  <td><button type="button" className="m-icon-button" aria-label={t("delete")} disabled={going}
                    onClick={() => void setShortcuts((now) => now.filter((other) => other.callback_id !== one.callback_id))}><I.Trash size={16} /></button></td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : <p className="m-dim">{t("appNoShortcuts")}</p>}
        <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going} onClick={() => setMaking(true)}>{t("appShortcutNew")}</button></div>
      </Part>
      <Part title={t("appSelectMenus")} help={t("appSelectMenusHelp")}>
        {socket ? <p className="m-dim">{t("appSocketNoOptionsUrl")}</p>
          : <AddressField t={t} label={t("appOptionsUrl")} value={asked.message_menu_options_url ?? ""} off={going} onSave={(address) => setAsked({ message_menu_options_url: address || undefined })} />}
      </Part>
      {making && <NewShortcut {...props} taken={shortcuts.map((one) => one.callback_id)} onClose={() => setMaking(false)}
        onMake={(one) => void setShortcuts((now) => [...now, one]).then((went) => went && setMaking(false))} />}
    </div>
  );
}

/** The window for a new shortcut: first where it appears, then what it is called and does beside
 * how it will look. */
function NewShortcut(props: PageProps & { taken: string[]; onClose: () => void; onMake: (one: Shortcut) => void }) {
  const { t, app } = props;
  const [step, setStep] = useState<1 | 2>(1);
  const [type, setType] = useState<"global" | "message">("global");
  const [name, setName] = useState("");
  const [about, setAbout] = useState("");
  const [callback, setCallback] = useState("");
  const ready = name.trim() && about.trim() && callback.trim() && !props.taken.includes(callback.trim());
  return (
    <Over onClose={props.onClose}>
      <form className="m-app-shortcut-window" role="dialog" aria-label={t("appShortcutCreate")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (step === 1) return setStep(2);
          if (ready) props.onMake({ name: name.trim(), type, callback_id: callback.trim(), description: about.trim() });
        }}>
        <div className="m-app-shortcut-head">
          <h2>{t("appShortcutCreate")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        {step === 1 ? (
          <div className="m-app-shortcut-where">
            <h3>{t("appShortcutWhereAsk")}</h3>
            <div className="m-app-shortcut-kinds" role="radiogroup" aria-label={t("appShortcutWhereAsk")}>
              {(["global", "message"] as const).map((kind) => (
                <label key={kind} className="m-app-shortcut-kind" aria-checked={type === kind}>
                  <span><input type="radio" name="shortcut-kind" checked={type === kind} onChange={() => setType(kind)} />
                    <strong>{t(kind === "global" ? "appShortcutGlobal" : "appShortcutOnMessages")}</strong></span>
                  <small>{t(kind === "global" ? "appShortcutGlobalAbout" : "appShortcutMessagesAbout")}</small>
                  <Preview t={t} kind={kind} app={app.name} name={app.name} />
                </label>
              ))}
            </div>
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
              <button type="submit" className="m-green">{t("next")}</button>
            </div>
          </div>
        ) : (
          <div className="m-app-shortcut-details">
            <div className="m-app-shortcut-preview">
              <h3>{t("appShortcutPreview")}</h3>
              <ShortcutPreview t={t} kind={type} app={app.name} name={name.trim()} tabs />
            </div>
            <div className="m-app-shortcut-fields">
              <h3>{t("appShortcutDetails")}</h3>
              <label className="m-app-field"><span>{t("appShortcutName")}</span>
                <input autoFocus value={name} maxLength={25} placeholder={t("appShortcutNameHint")} onChange={(event) => setName(event.target.value)} />
                <small className="m-dim">{t("appShortcutNameHelp")}</small></label>
              <label className="m-app-field"><span>{t("appShortcutAbout")}</span>
                <input value={about} maxLength={50} placeholder={t("appShortcutAboutHint")} onChange={(event) => setAbout(event.target.value)} /></label>
              <label className="m-app-field"><span>{t("appCallbackId")}</span>
                <input value={callback} maxLength={255} placeholder={t("appShortcutCallbackHint")} onChange={(event) => setCallback(event.target.value)} />
                <small className="m-dim">{t("appShortcutCallbackHelp")}</small></label>
              <div className="m-modal-buttons">
                <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
                <button type="submit" className="m-green" disabled={!ready}>{t("create")}</button>
              </div>
            </div>
          </div>
        )}
      </form>
    </Over>
  );
}

/** How a shortcut shows: found in search and in the shortcuts menu (global),
 * or in a message's shortcuts (on messages). */
function Preview({ t, kind, app, name }: { t: Words; kind: "global" | "message"; app: string; name: string }) {
  return (
    <div className="m-app-shortcut-shows" aria-hidden="true">
      {kind === "global" ? (
        <>
          <small>{t("appShortcutInSearch")}</small>
          <div className="m-app-shortcut-list m-app-shortcut-search"><span><I.Search size={12} /></span><span><i /> <b>{name}</b> {app}</span></div>
          <small>{t("appShortcutInMenu")}</small>
          <div className="m-app-shortcut-list"><span><i /> <b>{name}</b> {app}</span><span><I.Workflow size={12} /></span></div>
        </>
      ) : (
        <>
          <small>{t("appShortcutOnMessage")}</small>
          <div className="m-app-shortcut-list"><span><i /> <b>{name}</b> {app}</span><span><I.Dots size={12} /></span></div>
        </>
      )}
    </div>
  );
}
