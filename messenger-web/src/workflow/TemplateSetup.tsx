// Setting up a workflow from a template: what it will do (its start and steps,
// "설정"); the channel it starts in first, where its start watches one and has
// none; then a window of its steps one by one — its own sentence over them, the
// part being set marked, a part left unset dashed —, published from there
// ("워크플로 게시", dim until all is set). Closed before, it asks first, and
// nothing is kept. Published, it says so with what it does.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { Fragment, useMemo, useState, type ReactNode } from "react";

import { acted } from "../act";
import { callMethod } from "../api";
import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import type { Words } from "../words";
import { KnownHere, useKnown } from "./context";
import { StepField } from "./fields";
import { called, filled, kindOf, missingIn, valuesAt, whole, type Definition, type Trigger, type Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import type { Part, Spec } from "./starters";
import { stepIcon } from "./StepDialog";
import { Asks, missingOf, ready, STARTS } from "./TriggerDialog";
import { Values } from "./Variables";

type Shared = {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
};

// A start that watches channels is asked them before the rest.
const WATCHES = new Set(["joined", "reaction", "keyword"]);

export function TemplateSetup(props: Shared & { spec: Spec; onClose: () => void; onOpen: (id: string) => void; onManage: () => void }) {
  const [definition, setDefinition] = useState<Definition>(() => props.spec.make(props.t));
  return (
    <KnownHere t={props.t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={definition}>
      <Setup {...props} definition={definition} onDefinition={setDefinition} />
    </KnownHere>
  );
}

function Setup(props: Shared & { spec: Spec; definition: Definition; onDefinition: (next: Definition) => void; onClose: () => void; onOpen: (id: string) => void; onManage: () => void }) {
  const { t, spec, definition } = props;
  const known = useKnown();
  const [phase, setPhase] = useState<"preview" | "channels" | "steps" | "done">("preview");
  const [at, setAt] = useState(0);
  const [asking, setAsking] = useState(false);
  const [going, setGoing] = useState(false);
  // The draft made as it was first published; again tried, the same one.
  const [made, setMade] = useState("");
  const [workflow, setWorkflow] = useState<Workflow | null>(null);
  const [sharing, setSharing] = useState(false);
  const { trigger } = definition;
  // Its steps as the window goes through them: the start's when it asks anything, then each step.
  const places: ("trigger" | number)[] = [...(trigger.type === "link" ? [] : ["trigger" as const]), ...definition.steps.map((_, index) => index)];
  const place = places[at] ?? "trigger";
  const values = useMemo(() => valuesAt(t, definition, known.columns), [definition, known.columns, t]);
  const setTrigger = (next: Partial<Trigger>) => props.onDefinition({ ...definition, trigger: { ...trigger, ...next } });
  const done = ready(trigger) && definition.steps.every(whole);
  const isSet = (part: Part) => {
    if (part.at === "trigger") return !missingOf(trigger).includes(part.field ?? "") && (part.field ? true : ready(trigger));
    const step = definition.steps[part.at];
    return Boolean(step) && (part.field ? filled(step!.inputs?.[part.field]) : missingIn(step!).length === 0);
  };
  const publish = async () => {
    if (!done || going) return;
    setGoing(true);
    const id = made || String((await acted("workflows.create", { title: t(spec.title), description: t(spec.about), definition: JSON.stringify(definition) })).workflow_id ?? "");
    if (id && !made) setMade(id);
    const kept = id && (!made || (await acted("workflows.update", { workflow_id: id, definition: JSON.stringify(definition) })).ok);
    const went = kept && (await acted("workflows.publish", { workflow_id: id })).ok;
    setGoing(false);
    if (!went) return;
    setPhase("done");
    const answer = await callMethod("workflows.info", { workflow_id: id });
    // quiet: what was set up is done; its card fills in once read.
    if (answer.ok) setWorkflow(answer.workflow as Workflow);
  };
  const close = () => (phase === "steps" ? setAsking(true) : props.onClose());
  const head = (under?: ReactNode) => (
    <div className="m-wf-setup-head">
      <span className="m-wf-setup-mark" aria-hidden="true"><I.Workflow size={22} /></span>
      <span>
        <h2>{t(spec.title)}</h2>
        {under}
      </span>
      <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
    </div>
  );
  let body: ReactNode;
  if (phase === "preview" || phase === "done") {
    const link = workflow?.link && `${window.location.origin}${workflow.link}`;
    body = (
      <>
        {head(phase === "done" && made ? <button type="button" className="m-link-button" onClick={() => props.onOpen(made)}>{t("wfTplEditDetails")}</button> : undefined)}
        <p className="m-wf-setup-lead">{phase === "done" ? <Published t={t} onManage={props.onManage} /> : t("wfTplHere")}</p>
        <Does definition={definition} />
        <div className="m-modal-buttons">
          {phase === "done" ? (
            <>
              {link && <button type="button" className="m-outline" onClick={() => setSharing(true)}><I.Forward size={14} /> {t("share")}</button>}
              <button type="button" className="m-green" onClick={props.onClose}>{t("doneWord")}</button>
            </>
          ) : (
            <button type="button" className="m-green" onClick={() => setPhase(WATCHES.has(trigger.type ?? "") && !trigger.channels?.length ? "channels" : "steps")}>{t("wfSetUp")}</button>
          )}
        </div>
        {sharing && workflow && link && <ShareDialog workflow={workflow} link={link} say={props.say} onClose={() => setSharing(false)} />}
      </>
    );
  } else if (phase === "channels") {
    const picked = trigger.channels ?? [];
    body = (
      <>
        {head()}
        <div className="m-wf-field">
          <span>{t("wfPickStartChannel")}</span>
          <PeoplePicker t={t} label={t("wfPickStartChannel")} placeholder={t("wfPickChannel")} choices={known.channels} picked={picked} onPick={(ids) => setTrigger({ channels: ids })} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-green" aria-disabled={!picked.length || undefined} onClick={() => picked.length && setPhase("steps")}>{t("next")}</button>
        </div>
      </>
    );
  } else {
    const step = place === "trigger" ? null : definition.steps[place];
    const kind = step && kindOf(step.type);
    body = (
      <>
        {head()}
        <p className="m-wf-setup-says"><Says spec={spec} place={place} isSet={isSet} /></p>
        <div className="m-wf-setup-body">
          {step && kind ? (
            <Values.Provider value={{ t, values: values.get(step.id) ?? [], nameOf: (from) => (from === "trigger" ? t(STARTS.find(([type]) => type === trigger.type)?.[1] ?? "wfWhenStarts") : "") }}>
              {kind.fields.map((field) => (
                <StepField key={`${step.id}.${field.name}`} field={field} inputs={step.inputs ?? {}}
                  onChange={(next) => props.onDefinition({ ...definition, steps: definition.steps.map((one) => (one.id === step.id ? { ...one, inputs: { ...one.inputs, ...next } } : one)) })} />
              ))}
            </Values.Provider>
          ) : (
            <Asks trigger={trigger} set={setTrigger} />
          )}
        </div>
        <div className="m-wf-setup-foot m-dialog-foot">
          <button type="button" className="m-icon-button m-wf-setup-go" aria-label={t("wfStepBefore")} title={t("wfStepBefore")} disabled={at === 0} onClick={() => setAt(at - 1)}><I.ArrowLeft size={16} /></button>
          <span>{t("wfStepOf", { at: at + 1, count: places.length })}</span>
          <button type="button" className="m-icon-button m-wf-setup-go" aria-label={t("wfStepAfter")} title={t("wfStepAfter")} disabled={at === places.length - 1} onClick={() => setAt(at + 1)}><I.ArrowRight size={16} /></button>
          <span className="m-viewer-gap" />
          <button type="button" className="m-green" aria-disabled={!done || going || undefined} onClick={() => void publish()}>{t("wfTplPublish")}</button>
        </div>
      </>
    );
  }
  return (
    <>
      <Over onClose={close}>
        <div className="m-modal m-wf-setup" role="dialog" aria-label={t(spec.title)} onClick={(event) => event.stopPropagation()}>{body}</div>
      </Over>
      {asking && (
        <Confirm t={t} title={t("wfTplLoseWork")} no={t("wfKeepEditing")} yes={t("wfCloseAndDiscard")} danger onClose={() => setAsking(false)} onYes={props.onClose} />
      )}
    </>
  );
}

/** A template's sentence: its parts marked — the one being set, those set, those left. */
function Says(props: { spec: Spec; place: "trigger" | number; isSet: (part: Part) => boolean }) {
  const { t } = useKnown();
  return (
    <>
      {t(props.spec.says).split(/(\{\w+\})/).map((piece, index) => {
        const part = /^\{(\w+)\}$/.exec(piece) && props.spec.parts[piece.slice(1, -1)];
        if (!part) return piece;
        const state = part.at === props.place ? "now" : props.isSet(part) ? "set" : "left";
        return <span key={index} className="m-wf-part" data-state={state}>{t(part.word)}</span>;
      })}
    </>
  );
}

/** What a workflow does, as its template shows it: its start, then each step. */
function Does(props: { definition: Definition }) {
  const known = useKnown();
  const { t } = known;
  const { trigger } = props.definition;
  const start = STARTS.find(([type]) => type === trigger.type);
  const where = (trigger.channels ?? []).flatMap((id) => known.channels.filter((one) => one.id === id));
  const Start = start?.[3] ?? I.Workflow;
  return (
    <div className="m-wf-does">
      <div className="m-wf-does-row"><span className="m-wf-mark"><Start size={18} /></span><strong>
        {t(start?.[1] ?? "wfPickEvent")}
        {where.length > 0 && <small> · {where.map((one, at) => <Fragment key={one.id}>{at > 0 && ", "}{one.icon} {one.name}</Fragment>)}</small>}
      </strong></div>
      <span className="m-wf-does-then" aria-hidden="true"><I.ArrowDown size={16} /></span>
      {props.definition.steps.map((step) => {
        const Mark = stepIcon(step.type);
        return <div key={step.id} className="m-wf-does-row"><span className="m-wf-mark"><Mark size={18} /></span><strong>{called(t, kindOf(step.type) ?? { word: "wfGoneStep" })}</strong></div>;
      })}
    </div>
  );
}

// "워크플로가 게시되었습니다! 자동화에서 관리할 수 있습니다." — its 자동화 going to the workflows one manages.
function Published(props: { t: Words; onManage: () => void }) {
  const { t, onManage } = props;
  return <>{sentencePlaces({ link: <button type="button" className="m-link-button" onClick={onManage}>{t("wfTplAutomations")}</button> }, (at) => t("wfTplPublished", at))}</>;
}
