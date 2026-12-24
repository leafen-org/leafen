// What an app being made may do and hears, the "What it can do" and "What it
// can respond to" windows: found by searching and taken out by their own
// buttons, its bot's apart from a person's. An event picked brings the scope it
// needs. They are steps of making one from scratch, and what "Edit permissions"
// opens from a review, which they go back to.
import { useRef, useState } from "react";

import { GuideLink } from "../../guide";
import * as I from "../../icons";
import type { Words } from "../../words";
import { EVENT_SCOPES } from "../eventScopes";
import { BOT_GROUPS, YOU_GROUPS } from "../scopeGroups";
import { eventSaid, scopeSaid } from "../scopeWords";
import { StepWindow } from "./NameStep";
import type { Picked } from "./templates";

type Side = "bot" | "user";

/** A search that adds what it finds, its findings by side; one picked
 * already is marked and taken out by picking it again. */
function Finder({ t, label, find, has, onPick, field }: {
  t: Words; label: string; find: Record<Side, string[]>; has: (side: Side, word: string) => boolean; onPick: (side: Side, word: string) => void; field: React.RefObject<HTMLInputElement | null>;
}) {
  const [typed, setTyped] = useState("");
  const wanted = typed.trim().toLowerCase();
  const found = (side: Side) => (wanted ? find[side].filter((word) => word.toLowerCase().includes(wanted)) : []);
  const sides = (["bot", "user"] as Side[]).filter((side) => found(side).length > 0);
  return (
    <div className="m-app-finder">
      <label className="m-app-finder-box"><I.Search size={16} />
        <input ref={field} autoFocus value={typed} placeholder={label} aria-label={label} onChange={(event) => setTyped(event.target.value)}
          onKeyDown={(event) => event.key === "Escape" && typed && (event.stopPropagation(), setTyped(""))} />
        {typed && <button type="button" className="m-icon-button" aria-label={t("appClearText")} onClick={() => setTyped("")}><I.Close size={14} /></button>}
      </label>
      {sides.length > 0 && (
        <div className="m-app-found" role="listbox" aria-label={label}>
          {sides.map((side) => (
            <div key={side}>
              <p>{t(side === "bot" ? "appBotSide" : "appUserSide")}</p>
              {found(side).map((word) => (
                <button key={word} type="button" role="option" aria-selected={has(side, word)} onMouseDown={(event) => event.preventDefault()} onClick={() => onPick(side, word)}>
                  {has(side, word) && <I.Check size={14} />}<span>{word}</span>
                </button>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

/** The two sides' tabs, each with how many it has. */
function Sides({ side, labels, onSide }: { side: Side; labels: [string, string]; onSide: (side: Side) => void }) {
  return (
    <div className="m-tabs m-app-sides" role="tablist">
      {(["bot", "user"] as Side[]).map((one, at) => (
        <button key={one} type="button" role="tab" aria-selected={side === one} onClick={() => onSide(one)}>{labels[at]}</button>
      ))}
    </div>
  );
}

type StepProps = {
  t: Words;
  scratch: boolean;
  chosen: Picked;
  fromReview: boolean;
  onChange: (chosen: Picked) => void;
  onClose: () => void;
  onBack: () => void;
  onNext: () => void;
  onCancel: () => void;
};

export function ScopesStep(props: StepProps & { name: string }) {
  const { t, chosen } = props;
  const [side, setSide] = useState<Side>("bot");
  const field = useRef<HTMLInputElement>(null);
  const list = side === "bot" ? chosen.bot : chosen.user;
  const has = (on: Side, scope: string) => (on === "bot" ? chosen.bot : chosen.user).includes(scope);
  const toggle = (on: Side, scope: string) => {
    const now = on === "bot" ? chosen.bot : chosen.user;
    const next = now.includes(scope) ? now.filter((one) => one !== scope) : [...now, scope];
    props.onChange(on === "bot" ? { ...chosen, bot: next } : { ...chosen, user: next });
    setSide(on);
  };
  const about = (scope: string) => scopeSaid(t, side, scope, props.name);
  const usedBy = (scope: string) => (side === "bot" ? chosen.events : chosen.workspace).filter((event) => EVENT_SCOPES[event] === scope);
  const foot = (
    <>
      <button type="button" className="m-plain" onClick={props.fromReview ? props.onCancel : props.onBack}>{t(props.fromReview ? "cancel" : "stepBack")}</button>
      <button type="submit" className="m-green">{t("appContinue")}</button>
    </>
  );
  return (
    <StepWindow t={t} title={t("appCanDoAsk")} step={props.fromReview ? "" : t("appStepOf", { at: "2", all: "4" })} onClose={props.onClose} onSubmit={props.onNext} foot={foot}>
      <p className="m-app-step-say">{t("appScopesAbout")} <GuideLink to="apps-and-bots">{t("appScopesAll")}</GuideLink></p>
      <Finder t={t} label={t("appScopeFind")} field={field} find={{ bot: Object.keys(BOT_GROUPS), user: Object.keys(YOU_GROUPS) }} has={has} onPick={toggle} />
      <Sides side={side} onSide={setSide} labels={[t("appBotScopesCount", { count: String(chosen.bot.length) }), t("appUserScopesCount", { count: String(chosen.user.length) })]} />
      <Rows t={t} words={list} about={about} under={(scope) => usedBy(scope).map((event) => t("appUsedBy", { event })).join(" · ")}
        none={t(side === "bot" ? "appNoBotScopes" : "appNoUserScopes")} add={t(side === "bot" ? "appAddBotScopes" : "appAddUserScopes")}
        onAdd={() => field.current?.focus()} onTake={(scope) => toggle(side, scope)} />
    </StepWindow>
  );
}

/** What is picked, each with what it is and a button to take it out; none,
 * with a way to find some. */
function Rows({ t, words, about, under, none, add, onAdd, onTake }: {
  t: Words; words: string[]; about: (word: string) => string; under: (word: string) => string; none: string; add: string; onAdd: () => void; onTake: (word: string) => void;
}) {
  if (words.length === 0) {
    return <div className="m-app-picked-none"><p>{none}</p><button type="button" className="m-plain m-small" onClick={onAdd}>{add}</button></div>;
  }
  return (
    <ul className="m-app-picked">
      {words.map((word) => (
        <li key={word}>
          <code>{word}</code>
          <span>{about(word)}{under(word) && <small>{under(word)}</small>}</span>
          <button type="button" className="m-icon-button" aria-label={t("appTakeOut", { name: word })} onClick={() => onTake(word)}><I.Trash size={16} /></button>
        </li>
      ))}
    </ul>
  );
}

export function EventsStep(props: StepProps) {
  const { t, chosen } = props;
  const [side, setSide] = useState<Side>("bot");
  const [before] = useState(chosen);
  const field = useRef<HTMLInputElement>(null);
  const list = side === "bot" ? chosen.events : chosen.workspace;
  const has = (on: Side, event: string) => (on === "bot" ? chosen.events : chosen.workspace).includes(event);
  const toggle = (on: Side, event: string) => {
    const now = on === "bot" ? chosen.events : chosen.workspace;
    const adding = !now.includes(event);
    const next = adding ? [...now, event] : now.filter((one) => one !== event);
    // An event picked brings the scope it needs, as the window says.
    const scope = EVENT_SCOPES[event];
    const scopes = on === "bot" ? chosen.bot : chosen.user;
    const more = adding && scope && !scopes.includes(scope) ? [...scopes, scope] : scopes;
    props.onChange(on === "bot" ? { ...chosen, events: next, bot: more } : { ...chosen, workspace: next, user: more });
    setSide(on);
  };
  const changed = JSON.stringify(before) !== JSON.stringify(chosen);
  const foot = props.fromReview ? (
    <>
      <button type="button" className="m-plain" onClick={props.onCancel}>{t("cancel")}</button>
      <button type="submit" className="m-green" disabled={!changed}>{t("save")}</button>
    </>
  ) : (
    <>
      <button type="button" className="m-plain" onClick={props.onBack}>{t("stepBack")}</button>
      <button type="submit" className="m-green">{t("appContinue")}</button>
    </>
  );
  const back = <button type="button" className="m-link-button" onClick={props.onBack}><I.ArrowLeft size={14} /> {t("appBackToScopes")}</button>;
  return (
    <StepWindow t={t} title={t("appCanAnswerAsk")} step={props.fromReview ? undefined : t("appStepOf", { at: "3", all: "4" })} onClose={props.onClose} onSubmit={props.onNext}
      foot={foot} lead={props.fromReview ? back : undefined}>
      <p className="m-app-step-say">{t("appEventsAbout")} <GuideLink to="apps-and-bots">{t("appEventsAll")}</GuideLink></p>
      <Finder t={t} label={t("appEventFind")} field={field} find={{ bot: Object.keys(EVENT_SCOPES), user: Object.keys(EVENT_SCOPES) }} has={has} onPick={toggle} />
      <Sides side={side} onSide={setSide} labels={[t("appBotEventsCount", { count: String(chosen.events.length) }), t("appWorkspaceEventsCount", { count: String(chosen.workspace.length) })]} />
      <Rows t={t} words={list} about={(event) => eventSaid(t, event)} under={() => ""}
        none={t(side === "bot" ? "appNoBotEvents" : "appNoWorkspaceEvents")} add={t(side === "bot" ? "appAddBotEvents" : "appAddWorkspaceEvents")}
        onAdd={() => field.current?.focus()} onTake={(event) => toggle(side, event)} />
    </StepWindow>
  );
}
