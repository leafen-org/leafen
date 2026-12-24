// The last step of making an app, its review: how it works, what
// it may do and hear — each folded, with how many —, a way back to edit them,
// and making it, going on to install it where it asks for scopes.
import { useState, type ReactNode } from "react";

import * as I from "../../icons";
import type { Words } from "../../words";
import { NameAlike } from "../NameAlike";
import type { Manifest } from "../model";
import { eventSaid, scopeSaid } from "../scopeWords";
import { StepWindow } from "./NameStep";
import { howOf, type Begin, type Picked } from "./templates";

/** What the app may do, or hears: how many, and opened each in the reader's words with its own name. */
function Folded({ title, rows }: { title: string; rows: [string, string][] }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="m-app-folded">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span><strong>{title}</strong> ({rows.length})</span>{open ? <I.CaretUp size={16} /> : <I.Caret size={16} />}
      </button>
      {open && rows.length > 0 && <ul className="m-app-folded-rows">{rows.map(([word, said]) => <li key={word}>{said && <span>{said}</span>}<code>{word}</code></li>)}</ul>}
    </div>
  );
}

export function Review(props: {
  t: Words;
  scratch: boolean;
  begin: Begin;
  manifest: Manifest | null;
  chosen: Picked;
  going: boolean;
  /** The app's name, where only what was pasted says it: whether another app has it. */
  name?: string;
  elsewhere?: string;
  said: ReactNode;
  onEdit?: () => void;
  onClose: () => void;
  onBack: () => void;
  onMake: () => void;
}) {
  const { t, begin, chosen } = props;
  const scopes = [...new Set([...chosen.bot, ...chosen.user])];
  const events = [...new Set([...chosen.events, ...chosen.workspace])];
  const how = begin === "scratch" ? null : howOf(t, begin, props.manifest);
  const app = props.manifest?.display_information?.name ?? "";
  const title = t(begin === "agent" ? "appReviewAgentTitle" : begin === "starter" ? "appReviewStarterTitle" : "appReviewTitle");
  const foot = (
    <>
      <button type="button" className="m-plain" onClick={props.onBack}>{t("stepBack")}</button>
      <button type="submit" className="m-green" disabled={props.going}>{t(scopes.length && begin !== "manifest" ? "appCreateInstall" : "create")}</button>
    </>
  );
  const marks = [<I.Play key="starts" size={18} />, <I.Refresh key="does" size={18} />, <I.Bubbles key="shows" size={18} />];
  return (
    <StepWindow t={t} title={title} step={t("appStepOf", props.scratch ? { at: "4", all: "4" } : { at: "2", all: "2" })} onClose={props.onClose}
      onSubmit={() => !props.going && props.onMake()} foot={foot}>
      {how && (
        <div className="m-app-how">
          <p className="m-app-field-label">{t("appHowItWorks")}</p>
          <ol>
            {(["appHowStarts", "appHowDoes", "appHowShows"] as const).map((head, at) => (
              <li key={head}><span className={`m-app-how-mark m-app-how-${at}`}>{marks[at]}</span><span><strong>{t(head)}</strong>{how[at]}</span></li>
            ))}
          </ol>
        </div>
      )}
      <div className="m-app-review-head">
        <p className="m-app-field-label">{t("appConfigurations")}</p>
        {props.onEdit && <button type="button" className="m-link-button" onClick={props.onEdit}>{t("appEditPermissions")}</button>}
      </div>
      <div className="m-app-folds">
        <Folded title={t("appCanDo")} rows={scopes.map((scope) => [scope, scopeSaid(t, chosen.bot.includes(scope) ? "bot" : "user", scope, app)])} />
        <Folded title={t("appCanAnswer")} rows={events.map((event) => [event, eventSaid(t, event)])} />
      </div>
      <p className="m-app-step-say">{t("appEditLater")}</p>
      {props.name && <NameAlike t={t} name={props.name} team={props.elsewhere} />}
      {props.said}
    </StepWindow>
  );
}
