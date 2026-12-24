// A workflow's builder: its picture, name and what it says of itself at the top
// with publishing beside it; below, what starts it and its steps one under
// another, each opened by a press, branches and repeats with their own steps
// within. What is changed is kept at once as a draft; what runs stays as it was
// published.
import { useEffect, useMemo, useRef, useState } from "react";

import { acted, sayDone, sayWhy } from "../act";
import { callMethod } from "../api";
import { broadcast } from "../liveBus";
import { Confirm } from "../Confirm";
import { EmojiWords } from "../EmojiFace";
import { ReadFailed, refusalWords } from "../FailedLine";
import * as I from "../icons";
import { onLeaving } from "../leaving";
import { messengerLanguage, type Word, type Words } from "../words";
import { aboutWorkflow } from "./aboutWorkflow";
import { BRANCH_COLORS, conditionsSaid, withBranch } from "./Branches";
import { KnownHere, useKnown } from "./context";
import { called, copyStep, inBlock, kindOf, QUESTIONS, started, valuesAt, whole, type Branch, type Definition, type Problem, type Question, type Step, type Workflow } from "./model";
import { QuestionMark } from "./QuestionMark";
import { DetailsDialog, PermissionsDialog, publishedAt, PublishDialog, Republished } from "./PublishDialog";
import { messageSaid, StepDialog, stepIcon, StepMark, stepSays } from "./StepDialog";
import { startLine } from "./startWords";
import { ready, STARTS, TriggerDialog } from "./TriggerDialog";
import { appKind } from "./appSteps";
import { WorkflowMark } from "./WorkflowMark";
import { WorkflowMenu } from "./WorkflowMenu";

type Shared = {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
};

export function Builder(props: Shared & { id: string; onClose: () => void; onOpen: (id: string) => void; onLog: () => void }) {
  const { t, id } = props;
  const [workflow, setWorkflow] = useState<Workflow | null>(null);
  const [why, setWhy] = useState("");
  const load = async () => {
    setWhy("");
    const answer = await callMethod("workflows.info", { workflow_id: id });
    if (!answer.ok) return setWhy(answer.error);
    setWorkflow(answer.workflow as Workflow);
  };
  useEffect(() => {
    setWorkflow(null);
    void load();
  }, [id]);
  if (why) return <div className="m-page"><ReadFailed t={t} why={why} words={t("wfReadFailed")} onRetry={() => void load()} /></div>;
  if (!workflow) return <div className="m-page" aria-busy="true" />;
  // One who may use it but not change it sees it as its card does, to start it from.
  if (!workflow.definition) {
    const code = workflow.link?.split("/").at(-1);
    return (
      <div className="m-page m-wf-page">
        <div className="m-wf-none">
          <WorkflowMark workflow={workflow} size={72} />
          <p>{workflow.title}</p>
          {workflow.description && <span>{workflow.description}</span>}
          <span>{t("wfCannotEdit")}</span>
          {code && <button type="button" className="m-green" onClick={() => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })}>{t("wfStart")}</button>}
          <button type="button" className="m-plain" onClick={props.onClose}>{t("wfBackToList")}</button>
        </div>
      </div>
    );
  }
  return (
    <KnownHere t={t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={workflow.definition}>
      <Editor {...props} workflow={workflow} onWorkflow={setWorkflow} reload={load} />
    </KnownHere>
  );
}

type Dialog =
  | { kind: "trigger" } | { kind: "step"; step: Step } | { kind: "add"; block: string; at: number; begin?: string } | { kind: "publish" } | { kind: "permissions" }
  | { kind: "details" } | { kind: "remove"; step: Step } | { kind: "republished"; at: ReturnType<typeof publishedAt> } | null;

function Editor(props: Shared & { workflow: Workflow; onWorkflow: (workflow: Workflow) => void; reload: () => Promise<void>; onClose: () => void; onOpen: (id: string) => void; onLog: () => void }) {
  const { t, workflow } = props;
  const known = useKnown();
  const definition = workflow.definition!;
  const [dialog, setDialog] = useState<Dialog>(null);
  const [saving, setSaving] = useState<"" | "going" | "failed">("");
  // What keeps it from being published, as the server last said of what it keeps.
  const [problem, setProblem] = useState<Problem | null>(workflow.problem ?? null);
  // How many things wait to be published, as the server last counted.
  const [changes, setChanges] = useState(workflow.changes);
  // What was changed on its way out: its button rests from the press on.
  const [going, setGoing] = useState(false);
  useEffect(() => setProblem(workflow.problem ?? null), [workflow.problem]);
  // Changes go to the server one after another, the newest last.
  const waiting = useRef<Record<string, string> | null>(null);
  const busy = useRef<Promise<boolean> | null>(null);
  const send = async (): Promise<boolean> => {
    if (busy.current) await busy.current;
    const args = waiting.current;
    if (!args) return true;
    waiting.current = null;
    setSaving("going");
    const sent = callMethod("workflows.update", { workflow_id: workflow.id, ...args }).then((answer) => {
      busy.current = null;
      if (answer.ok) {
        if (!waiting.current) setSaving("");
        setProblem(("problem" in answer && answer.problem) || null);
        if ("changes" in answer) setChanges(answer.changes);
        return true;
      }
      // A start changed in a workflow published meanwhile: it is read again as the server keeps it, and why said.
      if (answer.error === "trigger_fixed") return (setSaving(""), sayWhy(answer.error), void props.reload(), false);
      // What wasn't kept waits for the next change, or for trying again.
      waiting.current = { ...args, ...waiting.current };
      setSaving("failed");
      return false;
    });
    busy.current = sent;
    return sent;
  };
  const keep = (next: Partial<Workflow>) => {
    props.onWorkflow({ ...workflow, ...next, is_changed: workflow.is_published && Boolean(next.definition) ? true : workflow.is_changed });
    waiting.current = {
      ...waiting.current,
      ...(next.definition ? { definition: JSON.stringify(next.definition) } : {}),
      ...(next.title !== undefined ? { title: next.title } : {}),
      ...(next.description !== undefined ? { description: next.description } : {}),
    };
    void send();
  };
  useEffect(() => onLeaving(async () => !waiting.current || (await send()), () => !waiting.current), []);
  const define = (next: Partial<Definition>) => keep({ definition: { ...definition, ...next } });
  const values = useMemo(() => valuesAt(t, definition, known.columns), [definition, known.columns, t]);
  const order = useMemo(() => numbered(definition.steps), [definition.steps]);
  const start = STARTS.find(([type]) => type === definition.trigger.type);
  // A place values come from, as the list of them names it: the start by its kind, a step by its number.
  const nameOf = (from: string) => {
    if (from === "trigger") return t(start?.[1] ?? "wfWhenStarts");
    const step = order.get(from);
    return step ? `${step.at}. ${called(t, kindOf(step.step.type) ?? { word: "wfGoneStep" })}` : "";
  };
  const labels = useMemo(() => new Map([...values.values()].flat().map((one) => [one.name, one.label])), [values]);
  const named = (value: string) => {
    known.wantFile(value);
    const place = props.names[value] ?? known.channels.find((one) => one.id === value)?.name ?? known.fileTitles[value];
    return place ?? value.replace(/\{\{([^}]+)\}\}/g, (_, name: string) => `{} ${labels.get(name) ?? t("wfGoneVariable")}`);
  };
  const change = (block: string, how: (steps: Step[]) => Step[]) => define({ steps: inBlock(definition.steps, block, how) });
  // The form nearest before a place, whose answers a message there starts with.
  const formBefore = (at: string) => {
    const from = [...(values.get(at) ?? [])].reverse().find((one) => order.get(one.from)?.step.type === "form")?.from;
    return from ? order.get(from)?.step : undefined;
  };
  // What is left to fill in, by the card it is on, as a workflow isn't published until it is whole: the start
  // (unset, or without what it asks), a step, or the workflow itself.
  const startLeft = !start || !ready(definition.trigger) || (problem?.step === "" && /^(no|invalid)_trigger$/.test(problem.code));
  const stepLeft = (step: Step) => {
    if (!whole(step)) return t("wfStepUnfinished");
    if (problem?.step !== step.id) return "";
    return (problem.code !== "missing_input" && refusalWords(t, problem.code)) || t("wfStepUnfinished");
  };
  const wholeLeft = problem && problem.step === "" && problem.code !== "no_steps" && !startLeft ? refusalWords(t, problem.code) : "";
  const unready = startLeft || definition.steps.length === 0 || [...order.values()].some(({ step }) => stepLeft(step) !== "") || Boolean(problem);
  // What was changed in a published one goes out as it is, who may start it staying as it was.
  const republish = async () => {
    setGoing(true);
    const answer = (await send()) ? await acted("workflows.publish", { workflow_id: workflow.id }) : null;
    setGoing(false);
    if (!answer?.ok) return;
    void props.reload();
    setDialog({ kind: "republished", at: publishedAt(answer) });
  };
  const block = (id: string, steps: Step[]) => (
    <div className="m-wf-block" role="list">
      {steps.map((step, at) => (
        <StepCard
          key={step.id}
          step={step}
          at={order.get(step.id)?.at ?? ""}
          says={stepSays(step, named)}
          message={messageSaid(step, labels)}
          workflow={workflow}
          left={stepLeft(step)}
          first={at === 0}
          last={at === steps.length - 1}
          onOpen={() => setDialog({ kind: "step", step })}
          onMove={(by) => change(id, (now) => moved(now, at, by))}
          onCopy={() => change(id, (now) => [...now.slice(0, at + 1), copyStep(step), ...now.slice(at + 1)])}
          onRemove={() => setDialog({ kind: "remove", step })}
          onSuggest={at === steps.length - 1 && step.type === "form" ? (begin) => setDialog({ kind: "add", block: id, at: steps.length, begin }) : undefined}
        >
          {step.branches?.map((branch, index) => (
            <section key={branch.id} className="m-wf-branch" data-color={branch.color ?? BRANCH_COLORS[index % BRANCH_COLORS.length]} aria-label={branchName(t, branch, index)}>
              <h4>{String.fromCharCode(65 + index)}. <EmojiWords text={branchName(t, branch, index)} /></h4>
              <p className="m-wf-branch-if">{conditionsSaid(t, branch, named)}</p>
              {block(branch.id, branch.steps ?? [])}
            </section>
          ))}
          {step.branches && (
            <button type="button" className="m-wf-add m-wf-add-branch" onClick={() => setDialog({ kind: "step", step: withBranch(step) })}><I.Plus size={16} /> {t("wfBranch")}</button>
          )}
          {step.type === "repeat" && <section className="m-wf-branch" aria-label={t("wfEachTime")}><h4>{t("wfEachTime")}</h4>{block(step.id, step.steps ?? [])}</section>}
        </StepCard>
      ))}
      {/* The first stands as a step's card would, its mark a plus; after others, it is a line of its own. Before the
          event that starts it: dimmed, its tip saying why, pressed doing nothing. */}
      <button type="button" className={steps.length === 0 ? "m-wf-add m-wf-add-first" : "m-wf-add"} aria-disabled={!start || undefined} title={start ? undefined : t("wfAddStepFirst")}
        onClick={() => start && setDialog({ kind: "add", block: id, at: steps.length })}>
        {steps.length === 0 ? <span className="m-wf-mark"><I.Plus size={20} /></span> : <I.Plus size={16} />} {t("wfAddStep")}
      </button>
    </div>
  );
  return (
    <div className="m-page m-wf-builder">
      <header className="m-page-head m-wf-head">
        <button type="button" className="m-icon-button" aria-label={t("wfBackToList")} title={t("wfBackToList")} onClick={props.onClose}><I.ArrowLeft size={16} /></button>
        <button type="button" className="m-wf-name" aria-label={t("wfEditDetails")} title={t("wfEditDetails")} onClick={() => setDialog({ kind: "details" })}>
          <WorkflowMark workflow={workflow} size={24} />
          <strong>{workflow.title}</strong>
          <span>{aboutWorkflow(t, workflow)}</span>
        </button>
        <span className="m-viewer-gap" />
        {saving === "failed" ? (
          <span className="m-wf-missing" role="alert">{t("wfNotKept")} <button type="button" className="m-plain m-small" onClick={() => void send()}>{t("tryAgain")}</button></span>
        ) : wholeLeft ? (
          <span className="m-wf-missing" role="status">{wholeLeft}</span>
        ) : (
          <span className="m-dim">{workflow.is_published && !workflow.is_changed ? publishedAgo(t, props.language, workflow.published) : t(workflow.is_published ? "wfChangedSince" : workflow.trigger_fixed ? "wfUnpublishedKind" : "wfNotPublished")}</span>
        )}
        <button
          type="button"
          className="m-green"
          disabled={unready || going || (workflow.is_published && !workflow.is_changed)}
          aria-busy={going || undefined}
          onClick={() => void (workflow.is_published ? republish() : send().then((went) => went && setDialog({ kind: "publish" })))}
        >{t(workflow.is_changed ? "wfPublishChanges" : "wfPublish")}{workflow.is_changed && Boolean(changes) && <span className="m-wf-changes">{changes}</span>}</button>
        <WorkflowMenu
          t={t}
          workflow={workflow}
          say={props.say}
          onPermissions={() => setDialog({ kind: "permissions" })}
          onLog={props.onLog}
          onOpen={props.onOpen}
          onGone={props.onClose}
          onChanged={() => void props.reload()}
        />
      </header>
      <div className="m-wf-canvas">
        {!start && <p className="m-wf-intro">{t("wfIntro")}</p>}
        <h3>{t("wfStartsWhen")}</h3>
        <button type="button" className="m-wf-card" onClick={() => setDialog({ kind: "trigger" })}>
          <span className="m-wf-mark">{start ? <StartIcon of={start[3]} /> : <I.Workflow size={18} />}</span>
          <span>
            <strong>{start && !startLeft ? startLine(t, props.language, definition.trigger, named) : t(start ? start[1] : "wfPickEvent")}</strong>
            {start && startLeft && <small>{startLeftSays(t, definition)}</small>}
          </span>
          <I.Edit size={16} />
        </button>
        <h3>{t("wfThenDo")}</h3>
        {block("", definition.steps)}
      </div>
      {dialog?.kind === "trigger" && (
        <TriggerDialog
          trigger={definition.trigger}
          fixed={workflow.trigger_fixed}
          webhook={workflow.webhook && `${window.location.origin}${workflow.webhook}`}
          webhookUnread={workflow.webhook_unread}
          onNewWebhook={async () => {
            const answer = await acted("workflows.update", { workflow_id: workflow.id, new_webhook: "true" });
            if (!answer.ok || !("webhook" in answer)) return;
            props.onWorkflow({ ...workflow, webhook: answer.webhook, webhook_unread: false });
            sayDone(t("wfAddressRenewed"));
          }}
          link={workflow.link && `${window.location.origin}${workflow.link}`}
          onClose={() => setDialog(null)}
          onSave={(trigger) => (setDialog(null), define({ trigger }))}
        />
      )}
      {dialog?.kind === "step" && (
        <StepDialog
          step={dialog.step}
          values={values.get(dialog.step.id) ?? started(t, definition.trigger, known.columns)}
          nameOf={nameOf}
          onClose={() => setDialog(null)}
          onSave={(step) => (setDialog(null), define({ steps: replaced(definition.steps, step) }))}
        />
      )}
      {dialog?.kind === "add" && (
        <StepDialog
          begin={dialog.begin}
          form={formBefore(`${dialog.block}/end`)}
          values={values.get(`${dialog.block}/end`) ?? []}
          nameOf={nameOf}
          onClose={() => setDialog(null)}
          onSave={(step, more = []) => {
            setDialog(null);
            change(dialog.block, (now) => [...now.slice(0, dialog.at), step, ...more, ...now.slice(dialog.at)]);
            sayDone(t("wfStepAdded", { step: called(t, kindOf(step.type) ?? { word: "wfGoneStep" }) }));
          }}
        />
      )}
      {dialog?.kind === "remove" && (
        <Confirm
          t={t}
          title={t("wfRemoveStep")}
          help={t("wfRemoveStepHelp")}
          yes={t("delete")}
          danger
          onClose={() => setDialog(null)}
          onYes={() => (setDialog(null), define({ steps: without(definition.steps, dialog.step.id) }))}
        />
      )}
      {dialog?.kind === "details" && <DetailsDialog workflow={workflow} say={props.say} onClose={() => setDialog(null)} onKeep={(next) => (setDialog(null), keep(next))} />}
      {dialog?.kind === "permissions" && <PermissionsDialog workflow={workflow} onClose={() => setDialog(null)} onSaved={() => (setDialog(null), void props.reload())} />}
      {dialog?.kind === "publish" && (
        <PublishDialog
          workflow={workflow}
          say={props.say}
          onClose={() => setDialog(null)}
          onPublished={() => void props.reload()}
          onPermissions={() => setDialog({ kind: "permissions" })}
        />
      )}
      {dialog?.kind === "republished" && <Republished workflow={workflow} {...dialog.at} say={props.say} onClose={() => setDialog(null)} />}
    </div>
  );
}

const StartIcon = ({ of: Icon }: { of: typeof I.Thread }) => <Icon size={18} />;
const branchName = (t: Words, branch: Branch, at: number) => branch.name || t("wfBranchNumber", { at: at + 1 });

/** What a start still asks, said on its card: the channel it watches, as a template asks for it first
 * ("워크플로를 시작할 채널 선택"), else that it is left to set up. */
function startLeftSays(t: Words, definition: Definition): string {
  const { trigger } = definition;
  const watches = trigger.type === "joined" || trigger.type === "reaction" || trigger.type === "keyword";
  return watches && !trigger.channels?.length ? t("wfPickStartChannel") : t("wfStartUnfinished");
}

/** Each step by its ID with its number: 1, 2, a branch's by its letter (A1, B1), a repeat's after its own (2.1) … */
function numbered(steps: Step[], before = ""): Map<string, { step: Step; at: string }> {
  const found = new Map<string, { step: Step; at: string }>();
  steps.forEach((step, index) => {
    const at = `${before}${index + 1}`;
    found.set(step.id, { step, at });
    step.branches?.forEach((branch, letter) => numbered(branch.steps ?? [], `${before.replace(/[\d.]+$/, "")}${String.fromCharCode(65 + letter)}`).forEach((value, key) => found.set(key, value)));
    if (step.type === "repeat") numbered(step.steps ?? [], `${at}.`).forEach((value, key) => found.set(key, value));
  });
  return found;
}

const moved = (steps: Step[], at: number, by: number): Step[] => {
  const next = [...steps];
  const [one] = next.splice(at, 1);
  next.splice(at + by, 0, one!);
  return next;
};
// Every step, those within others too, through a change.
const through = (steps: Step[], change: (steps: Step[]) => Step[]): Step[] =>
  change(steps).map((step) => ({
    ...step,
    ...(step.branches ? { branches: step.branches.map((branch) => ({ ...branch, steps: through(branch.steps ?? [], change) })) } : {}),
    ...(step.type === "repeat" ? { steps: through(step.steps ?? [], change) } : {}),
  }));
const replaced = (steps: Step[], step: Step) => through(steps, (now) => now.map((one) => (one.id === step.id ? step : one)));
const without = (steps: Step[], id: string) => through(steps, (now) => now.filter((one) => one.id !== id));

function StepCard(props: {
  step: Step;
  at: string;
  says: string;
  /** The words of the message it sends, "" for a step that sends none; and whose they go out as. */
  message: string;
  workflow: Workflow;
  // What is left to fill in on it, "" for none.
  left: string;
  first: boolean;
  last: boolean;
  onOpen: () => void;
  onMove: (by: number) => void;
  onCopy: () => void;
  onRemove: () => void;
  // A form last in its place: the steps offered after it ("제안된 단계"), by the kind each begins as.
  onSuggest?: (begin: string) => void;
  children?: React.ReactNode;
}) {
  const { t } = useKnown();
  const Icon = stepIcon(props.step.type);
  const kind = kindOf(props.step.type), app = appKind(props.step.type), ways = props.step.type === "branch";
  const done = props.left === "";
  const form = props.step.type === "form" && whole(props.step);
  return (
    <div role="listitem" className="m-wf-item">
      <div className="m-wf-card">
        <button type="button" className="m-wf-open" onClick={props.onOpen}>
          <StepMark type={props.step.type} Icon={Icon} />
          <span>
            <strong>{props.at}. {ways ? t("wfBranchCard") : called(t, kind ?? { word: "wfGoneStep" })}</strong>
            {app && <small>{app.app}</small>}
            {(!form || !done) && <small>{done ? (ways ? t("wfBranchCardSays") : props.step.type === "delay" ? waitSays(t, props.step) : props.says) : props.left}</small>}
          </span>
        </button>
        <span className="m-wf-tools">
          <button type="button" className="m-icon-button" disabled={props.first} aria-label={t("moveUp")} title={t("moveUp")} onClick={() => props.onMove(-1)}><I.CaretUp size={12} /></button>
          <button type="button" className="m-icon-button" disabled={props.last} aria-label={t("moveDown")} title={t("moveDown")} onClick={() => props.onMove(1)}><I.Caret size={12} /></button>
          <button type="button" className="m-icon-button" aria-label={t("duplicate")} title={t("duplicate")} onClick={props.onCopy}><I.Copy size={16} /></button>
          <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={props.onRemove}><I.Trash size={16} /></button>
          <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")} onClick={props.onOpen}><I.Edit size={16} /></button>
        </span>
        {form && <FormSays step={props.step} onOpen={props.onOpen} />}
        {props.message && done && (
          <button type="button" className="m-wf-form-says m-wf-message-says" onClick={props.onOpen}>
            <WorkflowMark workflow={props.workflow} size={36} />
            <span><strong>{props.workflow.title} <span className="m-bot-word">{t("wfWorkflowWord")}</span></strong><bdi>{props.message}</bdi></span>
          </button>
        )}
      </div>
      {props.children}
      {form && props.onSuggest && (
        <div className="m-wf-suggest">
          <I.Workflow size={34} />
          <span>
            <strong>{t("wfSuggested")}</strong>
            <small>{t("wfSuggestedAbout")}</small>
            <span className="m-wf-suggest-steps">
              {SUGGESTED.map(([type, word]) => {
                const Mark = stepIcon(type);
                return <button key={type} type="button" className="m-plain m-small" onClick={() => props.onSuggest!(type)}><Mark size={18} /> {t(word)}</button>;
              })}
            </span>
          </span>
        </div>
      )}
    </div>
  );
}

// What is offered after a form, where its answers may go.
const SUGGESTED: [string, Word][] = [["list_add", "lists"], ["sheet_add_row", "wfSheets"], ["send_channel", "wfChannelMessage"], ["branch", "wfBranch"]];

/** A saved form, as its card shows under the step: its title, then its questions each by its kind's mark. */
function FormSays(props: { step: Step; onOpen: () => void }) {
  const { t } = useKnown();
  const questions = (props.step.inputs?.questions as Question[] | undefined) ?? [];
  return (
    <button type="button" className="m-wf-form-says" onClick={props.onOpen}>
      <strong>{String(props.step.inputs?.title ?? "")}</strong>
      {questions.map((question) => {
        return <span key={question.id} title={t(QUESTIONS.flat().find(([type]) => type === question.type)?.[1] ?? "wfShort")}><QuestionMark type={question.type} /> <bdi>{question.label}</bdi></span>;
      })}
    </button>
  );
}

/** How long a delay waits, or until when. */
function waitSays(t: Words, step: Step): string {
  const until = String(step.inputs?.until ?? "");
  if (until) {
    const at = new Date(until);
    return Number.isNaN(at.getTime()) ? t("wfWaitUntil") : new Intl.DateTimeFormat(messengerLanguage(), { dateStyle: "medium", timeStyle: "short" }).format(at);
  }
  const seconds = Number(step.inputs?.seconds) || 0;
  const [word, size] = ([["wfDaysFor", 86400], ["wfHoursFor", 3600], ["wfMinutesFor", 60]] as const).find(([, one]) => seconds % one === 0) ?? ["wfMinutesFor", 60];
  return t(word, { count: Math.round(seconds / size) });
}

/** When a workflow was published, as its builder's head says it: "1분 미만 전에", "3일 전에". */
function publishedAgo(t: Words, language: string, at = 0): string {
  const seconds = Math.max(0, Date.now() / 1000 - at);
  if (seconds < 60) return t("wfPublishedJustNow");
  const [unit, size] = ([["day", 86400], ["hour", 3600], ["minute", 60]] as const).find(([, one]) => seconds >= one)!;
  return t("wfPublishedAgo", { ago: new Intl.RelativeTimeFormat(language, { numeric: "always" }).format(-Math.floor(seconds / size), unit) });
}

/** Makes a workflow — empty, or from a template — and answers its ID. */
export async function makeWorkflow(title: string, definition?: Definition, description = ""): Promise<string> {
  const answer = await acted("workflows.create", { title, description, ...(definition ? { definition: JSON.stringify(definition) } : {}) });
  return answer.ok ? String(answer.workflow_id) : "";
}
