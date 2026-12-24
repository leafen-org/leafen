// The apps installed in the workspace or over the whole organization: each with
// where it is installed and what it was granted. One installed over the
// organization is added to more workspaces from its row ("Add to more
// workspaces": the workspaces, then what it may do there, then a last yes) or
// taken out of one.
import { useState } from "react";

import type { AppAccess as Access } from "../appsWire.generated";
import { AppMark } from "../apps/AppMark";
import { ChosenPlaces, placesRead, useOrgPlaces } from "../apps/OrgInstall";
import { PlacePicker } from "../PlacePicker";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import type { Place } from "../sidebar";
import { Under } from "../Under";
import { useRead, type Read } from "../useRead";
import type { Words } from "../words";
import { callMethod, list, nextCursor, sayWhy } from "./adminCalls";
import type { AdminShared } from "./AdminPage";
import { AppAccess } from "./AppAccess";
import "./appAccess.css";
import "./tableTools.css";

type Installed = {
  app: { id: string; name: string; image?: string };
  is_enterprise_install: boolean;
  team_ids: string[];
  scopes: string[];
  date_installed: number;
  resolution?: string;
  org_deploy_enabled?: boolean;
  // Added to each workspace made in the organization from now on ("Default for future workspaces").
  default_for_future_teams?: boolean;
  source?: "internal" | "distributed";
  manager_app?: { id: string; name: string };
  // Who it is open to, of one the reader may change.
  access?: Access;
};

export default function InstalledApps({ t, language }: AdminShared) {
  const places = useOrgPlaces();
  const [org, setOrg] = useState(false);
  const [menu, setMenu] = useState("");
  const [adding, setAdding] = useState<Installed | null>(null);
  const [taking, setTaking] = useState<Installed | null>(null);
  const [leaving, setLeaving] = useState<Installed | null>(null);
  const [enterprise, setEnterprise] = useState("");
  // The app whose access is looked at, read again as it changes.
  const [looking, setLooking] = useState("");
  const read = useRead<Installed>("apps-installed", async (cursor) => {
    const answer = await callMethod("admin.apps.installed.list", { every: "true", ...(cursor ? { cursor } : {}) });
    if (answer.ok) (setOrg(Boolean(answer.can_manage_org)), setEnterprise(String(answer.enterprise_id ?? "")));
    return answer.ok ? { items: list<Installed>(answer, "installed_apps") ?? [], next: nextCursor(answer) } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "apps_changed") read.reload();
  });
  const named = (id: string) => places.items.find((one) => one.id === id)?.name ?? id;
  // The workspace's name where it is in one, how many where more or none.
  const where = (one: Installed) => (one.team_ids.length === 1 ? named(one.team_ids[0]!) : t("orgPlacesCount", { n: one.team_ids.length, count: one.team_ids.length }));
  const looked = read.items.find((one) => one.access && one.app.id === looking);
  const strange = new Set(read.items.filter((one) => one.access?.needs_look).map((one) => one.app.id)).size;
  return (
    <div className="m-admin-table m-admin-rows">
      {strange > 0 && <p role="status">{t("appAccessSome", { count: strange })}</p>}
      {/* Where each is installed is said by the workspaces' names: why not, where they weren't read. */}
      {places.why && <ReadEnd t={t} read={places} words={t("workspacesFailed")} />}
      {read.items.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>{t("orgAppName")}</th><th /><th>{t("orgInstalledOn")}</th><th>{t("orgManagerApp")}</th><th>{t("orgSource")}</th>
              <th>{t("orgAccessLevel")}</th><th>{t("orgScopes")}</th><th>{t("appAccessHead")}</th><th>{t("orgResolution")}</th>
            </tr>
          </thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={`${one.app.id}:${one.is_enterprise_install ? "org" : one.team_ids.join()}`}>
                <td><span className="m-admin-app"><AppMark app={one.app} size={28} /><strong>{one.app.name}</strong></span></td>
                <td>
                  {one.is_enterprise_install && org && (
                    <span className="m-menu-holder">
                      <button type="button" className="m-icon-button" aria-label={t("orgActionsFor", { name: one.app.name })} aria-haspopup="menu"
                        aria-expanded={menu === one.app.id} onClick={() => setMenu(one.app.id)}><I.Dots size={16} /></button>
                      {menu === one.app.id && (
                        <Under label={t("orgActionsFor", { name: one.app.name })} onClose={() => setMenu("")}>
                          <button type="button" role="menuitem" onClick={() => (setMenu(""), setAdding(one))}>{t("orgAddMore")}</button>
                          {one.team_ids.length > 0 && <button type="button" role="menuitem" onClick={() => (setMenu(""), setTaking(one))}>{t("orgTakeOut")}</button>}
                          <button type="button" role="menuitem" className="m-danger" onClick={() => (setMenu(""), setLeaving(one))}>{t("orgUninstall")}</button>
                        </Under>
                      )}
                    </span>
                  )}
                </td>
                <td>{where(one)}</td>
                <td>{one.manager_app?.name ?? "—"}</td>
                <td>{t(one.source === "distributed" ? "orgSourceDistributed" : "orgSourceInternal")}</td>
                <td>{t(one.is_enterprise_install ? "orgInstalledOver" : "orgAccessWorkspace")}</td>
                <td><Scopes t={t} scopes={one.scopes} /></td>
                <td>
                  {one.access
                    ? <button type="button" className="m-link-button" onClick={() => setLooking(one.app.id)}>{t(one.access.needs_look ? "appAccessLook" : "appAccessOpen")}</button>
                    : "—"}
                </td>
                <td>{t(one.resolution === "approved" ? "orgApproved" : one.resolution === "restricted" ? "orgRestricted" : "orgByWorkspace")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <ReadEnd t={t} read={read} words={t("appsFailed")} />
      {read.known && read.items.length === 0 && <p className="m-empty">{t("orgNoInstalled")}</p>}
      {looked && <AppAccess t={t} language={language} app={looked.app} access={looked.access!} onClose={() => setLooking("")} onDone={read.reload} />}
      {adding && <AddMore t={t} one={adding} places={places} onClose={() => setAdding(null)} onDone={read.reload} />}
      {taking && <TakeOut t={t} one={taking} places={places} onClose={() => setTaking(null)} onDone={read.reload} />}
      {leaving && <Uninstall t={t} one={leaving} enterprise={enterprise} onClose={() => setLeaving(null)} onDone={read.reload} />}
    </div>
  );
}

/** How many scopes one was granted, and which once it is pressed. */
function Scopes({ t, scopes }: { t: Words; scopes: string[] }) {
  const [open, setOpen] = useState(false);
  if (scopes.length === 0) return <>—</>;
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-link-button" aria-expanded={open} onClick={() => setOpen(true)}>{t("orgScopesCount", { count: scopes.length })}</button>
      {open && <Under plain label={t("orgScopes")} onClose={() => setOpen(false)}><ul className="m-app-scopes m-app-scopes-all">{scopes.map((scope) => <li key={scope}><code>{scope}</code></li>)}</ul></Under>}
    </span>
  );
}

/** Adding one to more workspaces, three steps: the workspaces, what it may do there, and a last
 * yes. */
function AddMore({ t, one, places, onClose, onDone }: { t: Words; one: Installed; places: Read<Place>; onClose: () => void; onDone: () => void }) {
  const [step, setStep] = useState(0);
  const [chosen, setChosen] = useState<string[]>([]);
  const [future, setFuture] = useState(Boolean(one.default_for_future_teams));
  const [ready, setReady] = useState(false);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const left = places.items.filter((place) => !one.team_ids.includes(place.id) && !chosen.includes(place.id));
  const futureChanged = future !== Boolean(one.default_for_future_teams);
  const add = async () => {
    setGoing(true);
    const answer = await callMethod("admin.apps.teams.add", { app_id: one.app.id, team_ids: chosen.join(","), ...(futureChanged ? { default_for_future_teams: String(future) } : {}) });
    setGoing(false);
    if (answer.ok) (onClose(), onDone());
    else setWhy(answer.error);
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-org-install" role="dialog" aria-label={t("orgAddMoreTitle", { app: one.app.name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("orgAddMoreTitle", { app: one.app.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {step === 0 && (
          <>
            <p className="m-dim">{t("orgAddMoreHelp")}</p>
            {placesRead(places) ? (
              <>
                {left.length > 0 ? <PlacePicker t={t} places={left} place="" onPick={(id) => setChosen((now) => [...now, id])} /> : chosen.length === 0 && <p>{t("orgAddedEverywhere")}</p>}
                <ChosenPlaces t={t} places={places.items} chosen={chosen} onChange={setChosen} />
                {/* Each workspace made in the organization from now on gets it too. */}
                <label className="m-org-ready"><input type="checkbox" checked={future} onChange={(event) => setFuture(event.target.checked)} /> {t("orgFutureDefault")}</label>
              </>
            ) : <ReadEnd t={t} read={places} words={t("workspacesFailed")} />}
          </>
        )}
        {step === 1 && (
          <>
            <p className="m-dim">{t("orgAddMorePermissions", { app: one.app.name })}</p>
            <ul className="m-app-scopes">{one.scopes.map((scope) => <li key={scope}><code>{scope}</code></li>)}</ul>
          </>
        )}
        {step === 2 && <label className="m-org-ready"><input type="checkbox" checked={ready} onChange={(event) => setReady(event.target.checked)} /> {t("orgReadyToAdd")}</label>}
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={step === 0 ? onClose : () => setStep(step - 1)}>{t(step === 0 ? "cancel" : "kitBack")}</button>
          {step < 2
            ? <button type="button" className="m-green" disabled={chosen.length === 0 && !futureChanged} onClick={() => setStep(step + 1)}>{t("next")}</button>
            : <button type="button" className="m-green" disabled={!ready || going} onClick={() => void add()}>{t("orgAddApp")}</button>}
        </div>
      </div>
    </Over>
  );
}

/** Taking one out of workspaces it is added to, two steps: the workspaces, then a last yes; it
 * stays in the others. */
function TakeOut({ t, one, places, onClose, onDone }: { t: Words; one: Installed; places: Read<Place>; onClose: () => void; onDone: () => void }) {
  const [chosen, setChosen] = useState<string[]>([]);
  const [step, setStep] = useState(0);
  const [ready, setReady] = useState(false);
  const [going, setGoing] = useState(false);
  const theirs = places.items.filter((place) => one.team_ids.includes(place.id) && !chosen.includes(place.id));
  const take = async () => {
    setGoing(true);
    const answer = await callMethod("admin.apps.teams.remove", { app_id: one.app.id, team_ids: chosen.join(",") });
    setGoing(false);
    if (answer.ok) (onClose(), onDone());
    else sayWhy(answer.error);
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-org-install" role="dialog" aria-label={t("orgTakeOutTitle", { app: one.app.name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("orgTakeOutTitle", { app: one.app.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {step === 0 ? (
          <>
            <p className="m-dim">{t("orgTakeOutHelp", { app: one.app.name })}</p>
            {placesRead(places) ? (
              <>
                {theirs.length > 0 && <PlacePicker t={t} places={theirs} place="" placeholder={t("orgFindPlaces")} onPick={(id) => setChosen((now) => [...now, id])} />}
                <ChosenPlaces t={t} places={places.items} chosen={chosen} onChange={setChosen} />
              </>
            ) : <ReadEnd t={t} read={places} words={t("workspacesFailed")} />}
          </>
        ) : <label className="m-org-ready"><input type="checkbox" checked={ready} onChange={(event) => setReady(event.target.checked)} /> {t("orgReadyToRemove")}</label>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={step === 0 ? onClose : () => setStep(0)}>{t(step === 0 ? "cancel" : "kitBack")}</button>
          {step === 0
            ? <button type="button" className="m-green" disabled={chosen.length === 0} onClick={() => setStep(1)}>{t("next")}</button>
            : <button type="button" className="m-red" disabled={!ready || going} onClick={() => void take()}>{t("orgRemoveApp")}</button>}
        </div>
      </div>
    </Over>
  );
}

/** Uninstalling one from the whole organization: every workspace it is in
 * loses it, after a last yes. */
function Uninstall({ t, one, enterprise, onClose, onDone }: { t: Words; one: Installed; enterprise: string; onClose: () => void; onDone: () => void }) {
  const [sure, setSure] = useState(false);
  const [going, setGoing] = useState(false);
  const leave = async () => {
    setGoing(true);
    const answer = await callMethod("admin.apps.uninstall", { app_id: one.app.id, enterprise_id: enterprise });
    setGoing(false);
    if (answer.ok) (onClose(), onDone());
    else sayWhy(answer.error);
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog m-org-install" role="dialog" aria-label={t("orgUninstallTitle", { app: one.app.name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("orgUninstallTitle", { app: one.app.name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dim">{t("orgUninstallHelp", { app: one.app.name })}</p>
        <label className="m-org-ready"><input type="checkbox" checked={sure} onChange={(event) => setSure(event.target.checked)} /> {t("orgUninstallSure")}</label>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-red" disabled={!sure || going} onClick={() => void leave()}>{t("orgUninstallYes")}</button>
        </div>
      </div>
    </Over>
  );
}
