// The first step after what to begin from: what an agent does, what the app is
// called — with how many letters are left while it is typed — and the workspace
// it is made in, for good.
import { useState, type ReactNode } from "react";

import { PlacePicker } from "../../PlacePicker";
import * as I from "../../icons";
import type { Place } from "../../sidebar";
import type { Words } from "../../words";
import { NameAlike } from "../NameAlike";
import { MOST_NAME, nameAllowed, type AgentKind, type Begin } from "./templates";

/** A step's window: its title and close, what it asks, and at its foot
 * which step it is beside its buttons. */
export function StepWindow(props: { t: Words; title: string; step?: string; onClose: () => void; onSubmit: () => void; foot: ReactNode; children: ReactNode; wide?: boolean; lead?: ReactNode }) {
  const { t } = props;
  return (
    <form className={props.wide ? "m-modal m-app-new m-app-step" : "m-modal m-app-step"} role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}
      onSubmit={(event) => (event.preventDefault(), props.onSubmit())}>
      <div className="m-dialog-head">
        <h2>{props.title}</h2>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
      </div>
      <div className="m-app-step-body">{props.children}</div>
      <div className="m-app-step-foot">
        <span>{props.lead ?? props.step}</span>
        <span className="m-modal-buttons">{props.foot}</span>
      </div>
    </form>
  );
}

/** Where the app is made: one of the reader's workspaces, for good. */
export function PlaceField({ t, place, places, onPlace }: { t: Words; place: string; places: Place[]; onPlace: (place: string) => void }) {
  return (
    <div className="m-app-field">
      <span className="m-app-field-label">{t("appWorkspace")}</span>
      <PlacePicker t={t} places={places} place={place} onPick={onPlace} placeholder={t("selectAWorkspace")} up />
      <small className="m-dim">{t("appWorkspaceForGood")}</small>
    </div>
  );
}

export function NameStep(props: {
  t: Words;
  scratch: boolean;
  begin: Begin;
  kind: AgentKind;
  name: string;
  place: string;
  /** That workspace, where it isn't the one shown. */
  elsewhere?: string;
  places: Place[];
  onKind: (kind: AgentKind) => void;
  onName: (name: string) => void;
  onPlace: (place: string) => void;
  onClose: () => void;
  onBack: () => void;
  onNext: () => void;
}) {
  const { t, begin, name } = props;
  const [typing, setTyping] = useState(false);
  const agent = begin === "agent";
  const allowed = nameAllowed(name);
  const ready = name.trim() !== "" && allowed && name.length <= MOST_NAME && props.place !== "";
  const title = t(agent ? "appCreateAgent" : props.scratch ? "appCreateScratch" : "appCreateApp");
  const kinds: [AgentKind, "appAgentHelpDesk" | "appAgentBasic", "appAgentHelpDeskAbout" | "appAgentBasicAbout"][] = [
    ["help", "appAgentHelpDesk", "appAgentHelpDeskAbout"],
    ["basic", "appAgentBasic", "appAgentBasicAbout"],
  ];
  const foot = (
    <>
      <button type="button" className="m-plain" onClick={props.scratch ? props.onClose : props.onBack}>{t(props.scratch ? "cancel" : "stepBack")}</button>
      <button type="submit" className="m-green" disabled={!ready}>{t(agent ? "appReviewAgent" : props.scratch ? "appContinue" : "appReviewApp")}</button>
    </>
  );
  return (
    <StepWindow t={t} title={title} step={t("appStepOf", { at: "1", all: props.scratch ? "4" : "2" })} onClose={props.onClose} onSubmit={() => ready && props.onNext()} foot={foot}>
      {agent && (
        <div className="m-app-field">
          <span className="m-app-field-label">{t("appAgentDoWhat")}</span>
          <div className="m-app-agent-kinds" role="radiogroup" aria-label={t("appAgentDoWhat")}>
            {kinds.map(([kind, title_, about]) => (
              <div key={kind} className="m-app-begin" role="radio" aria-checked={props.kind === kind} tabIndex={0} onClick={() => props.onKind(kind)}
                onKeyDown={(event) => (event.key === " " || event.key === "Enter") && (event.preventDefault(), props.onKind(kind))}>
                <span className="m-app-begin-mark m-app-begin-kind">{kind === "help" ? <I.Help size={18} /> : <I.Apps size={18} />}</span>
                <span><strong>{t(title_)}</strong><small>{t(about)}</small></span>
              </div>
            ))}
          </div>
        </div>
      )}
      <label className="m-app-field">
        <span className="m-app-field-label">{t(agent ? "appAgentName" : "appNameWord")}</span>
        <span className="m-app-counted">
          <input autoFocus={!agent} value={name} aria-invalid={!allowed} placeholder={agent ? undefined : t("appNamePlaceholder")}
            aria-describedby="m-app-name-rule" onFocus={() => setTyping(true)} onBlur={() => setTyping(false)} onChange={(event) => props.onName(event.target.value)} />
          {typing && name !== "" && <span className="m-app-left" aria-live="polite" aria-label={t("appCharactersLeft", { count: MOST_NAME - name.length })}>{MOST_NAME - name.length}</span>}
        </span>
        {allowed ? <small id="m-app-name-rule" className="m-dim">{t("appNameRule")}</small>
          : <small id="m-app-name-rule" className="m-app-wrong" role="alert"><I.Warning size={14} /> {t("appNameRuleBroken")}</small>}
        <NameAlike t={t} name={name} team={props.elsewhere} />
      </label>
      <PlaceField t={t} place={props.place} places={props.places} onPlace={props.onPlace} />
    </StepWindow>
  );
}
